// One question, asked over HTTP, and what came back for it, written down as it
// came. Nothing is asked twice. If it were wrong, a line could be lost or an
// answer that broke off could look whole.

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/listen"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// longestLine is far above what a token line can be.
const longestLine = 1024

// asking is an answer on its way. answer must not be read before done is closed.
type asking struct {
	answer kills.Answer
	at     after
	done   chan struct{}
}

// after says where to tell that an answer has its first lines lines. Zero lines
// tells nothing.
type after struct {
	lines   int
	reached chan<- struct{} // with room for every answer that tells it
}

// begin asks url with q and returns when the status is there, so that the next
// question comes after this one. The lines are read on, until ctx ends.
func begin(ctx context.Context, url string, q wire.Question, number int, at after) *asking {
	a := &asking{at: at, done: make(chan struct{}), answer: kills.Answer{
		Question: number, Temperature: q.Temperature, Seed: q.Seed, Lines: []wire.Token{},
	}}
	response, err := post(ctx, url, q)
	if err != nil {
		a.answer.Problem = err.Error()
		close(a.done)
		return a
	}
	go func() {
		defer close(a.done)
		defer response.Body.Close()
		a.read(response.Body, q.Length)
	}()
	return a
}

func post(ctx context.Context, url string, q wire.Question) (*http.Response, error) {
	body, err := json.Marshal(q)
	if err != nil {
		return nil, fmt.Errorf("writing the question: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/answer", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("asking %s: %w", url, err)
	}
	response, err := ours.Do(request)
	if err != nil {
		return nil, fmt.Errorf("waiting for the status: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		defer response.Body.Close()
		text, _ := io.ReadAll(io.LimitReader(response.Body, longestLine)) // the status says enough without it
		return nil, fmt.Errorf("status %d: %q", response.StatusCode, strings.TrimSpace(string(text)))
	}
	return response, nil
}

// read takes lines until the answer ends. One that ends in another way than in
// order with length lines or more gets a Problem.
func (a *asking) read(body io.Reader, length int) {
	lines := bufio.NewReaderSize(body, longestLine)
	var last time.Time
	for {
		line, err := lines.ReadSlice('\n')
		if errors.Is(err, io.EOF) && len(line) == 0 {
			if n := len(a.answer.Lines); n < length {
				a.answer.Problem = fmt.Sprintf("it ended in order after %d lines of %d", n, length)
			}
			return
		}
		var token wire.Token
		if err == nil {
			token, err = listen.ReadToken(line)
		}
		if err != nil {
			a.answer.Problem = fmt.Sprintf("after %d lines: %v", len(a.answer.Lines), err)
			return
		}
		now := time.Now()
		if n := len(a.answer.Lines); n > 0 && a.answer.Lines[n-1].Engine != token.Engine {
			a.answer.Wait = int(now.Sub(last).Milliseconds())
		}
		last = now
		a.answer.Lines = append(a.answer.Lines, token)
		if len(a.answer.Lines) == a.at.lines {
			a.at.reached <- struct{}{}
		}
	}
}

// whole waits for the end of the answer and gives it.
func (a *asking) whole() kills.Answer {
	<-a.done
	return a.answer
}
