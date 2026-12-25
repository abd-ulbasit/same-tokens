// Asking one engine, and passing its lines on.
package rescue

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/listen"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// longestLine is above what a token line can be: two numbers, 16 digits and a
// start mark of 16 letters.
const longestLine = 1024

// outcome is how asking one engine ended.
type outcome int

const (
	finished outcome = iota // the reader has all it gets
	notTaken                // nothing was calculated: ask the next one after a pause
	brokeOff                // leave this engine
	hopeless                // no engine can help
)

// engineDialer is how the router reaches an engine. When a whole machine is
// gone nobody closes its connections, so after 15 s without a byte the kernel
// asks the other kernel, and ends the connection when 3 questions 5 s apart
// get no answer.
func engineDialer() net.Dialer {
	return net.Dialer{
		Timeout: 5 * time.Second,
		KeepAliveConfig: net.KeepAliveConfig{
			Enable: true, Idle: 15 * time.Second, Interval: 5 * time.Second, Count: 3,
		},
	}
}

func (r *Router) dialEngine(ctx context.Context, network, address string) (net.Conn, error) {
	if r.dial != nil {
		return r.dial(ctx, network, address)
	}
	dialer := engineDialer()
	return dialer.DialContext(ctx, network, address)
}

// transport is the HTTP client. It follows no redirect and takes no proxy from
// the environment. No connection is kept: Go can send a request a second time
// on a kept one.
func (r *Router) transport() *http.Transport {
	status := time.Minute
	if r.status != 0 {
		status = r.status
	}
	return &http.Transport{
		DialContext:           r.dialEngine,
		ResponseHeaderTimeout: status, // the status comes when the question is in the line
		DisableKeepAlives:     true,
		DisableCompression:    true,
	}
}

// ask asks engine for the rest of the answer. When it returns, its connection
// is closed, so the router never reads from two engines.
func (a *answer) ask(ctx context.Context, engine string) (outcome, error) {
	var conn net.Conn
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) { conn = info.Conn },
	})
	body, err := json.Marshal(a.next)
	if err != nil {
		return hopeless, fmt.Errorf("writing the question for %s: %w", engine, err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+engine+"/answer", bytes.NewReader(body))
	if err != nil {
		return hopeless, fmt.Errorf("asking %s: %w", engine, err)
	}
	response, err := a.engines.RoundTrip(request)
	switch {
	case err != nil && conn == nil:
		return notTaken, fmt.Errorf("connecting: %w", err)
	case err != nil:
		_ = conn.Close() // the client may close it only a moment later
		return brokeOff, fmt.Errorf("waiting for the status: %w", err)
	}
	defer func() {
		// Closing the body alone leaves the connection to be closed a moment later.
		_ = conn.Close() // it is left either way
		_ = response.Body.Close()
	}()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest:
		return a.refuse(response)
	default:
		return notTaken, fmt.Errorf("status %d", response.StatusCode)
	}
	if err := a.take(response.Header); err != nil {
		return notTaken, err
	}
	// The reader learns that the question was taken before there is a token.
	if err := http.NewResponseController(a.w).Flush(); err != nil {
		return hopeless, fmt.Errorf("writing the status to the reader: %w", err)
	}
	return a.pass(response.Body)
}

// refuse passes on an engine's "the question is wrong". It is not asked twice.
func (a *answer) refuse(response *http.Response) (outcome, error) {
	text, err := io.ReadAll(io.LimitReader(response.Body, wire.Limit))
	if err != nil {
		a.router.Log.Printf("reading why the question was refused: %v", err)
	}
	if a.conditions != "" {
		return hopeless, fmt.Errorf("an engine refused the rest of the question: %.200q", text)
	}
	a.w.Header().Set("Content-Type", response.Header.Get("Content-Type"))
	a.w.WriteHeader(http.StatusBadRequest)
	if _, err := a.w.Write(text); err != nil {
		a.router.Log.Printf("passing on a refusal: %v", err)
	}
	return finished, nil
}

// take looks at the conditions of an engine that says yes, and sends status and
// header to the reader if this is the first one.
func (a *answer) take(header http.Header) error {
	marks := header.Values(wire.Conditions)
	switch {
	case len(marks) != 1 || marks[0] == "":
		return fmt.Errorf("%d headers %s, want one that says something", len(marks), wire.Conditions)
	case a.conditions != "" && marks[0] != a.conditions:
		return fmt.Errorf("other conditions: %.200q, the answer began under %.200q", marks[0], a.conditions)
	}
	a.refused = time.Time{}
	if a.conditions == "" {
		a.conditions = marks[0]
		a.w.Header().Set(wire.Conditions, a.conditions)
		a.w.Header().Set("Content-Type", header.Get("Content-Type"))
		a.w.WriteHeader(http.StatusOK)
	}
	return nil
}

// pass hands each line to the reader and then remembers its token. A line that
// is not whole, or not the next one, is thrown away.
func (a *answer) pass(body io.Reader) (outcome, error) {
	lines := bufio.NewReaderSize(body, longestLine)
	for a.next.Length > 0 {
		line, readErr := lines.ReadSlice('\n')
		if readErr != nil {
			return brokeOff, fmt.Errorf("the answer broke off: %w", readErr)
		}
		token, err := listen.ReadToken(line)
		switch {
		case err != nil:
			return brokeOff, err
		case token.Position != len(a.next.Tokens):
			return brokeOff, fmt.Errorf("a line for position %d, want %d", token.Position, len(a.next.Tokens))
		}
		if err := a.send(line); err != nil {
			return hopeless, fmt.Errorf("writing to the reader: %w", err)
		}
		a.next.Tokens = append(a.next.Tokens, token.Token)
		a.next.Length--
	}
	return finished, nil
}

func (a *answer) send(line []byte) error {
	_, err := a.w.Write(line)
	return errors.Join(err, http.NewResponseController(a.w).Flush())
}
