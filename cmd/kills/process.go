// The engines and the router as processes of this machine: how one is started,
// asked for its state, killed and ended. Pods, the other kind of engine, are in
// pods.go.
// If it were wrong, another process could die than the record says, the state
// could be read too early or too late, or an engine could live on.
//
// The processes get no group of their own, on purpose: whoever ends the group of
// this program or of its tests (Ctrl-C, a time limit) ends the engines too, also
// with signal 9, after which nothing here could stop them.

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/listen"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// Each engine serves at most four requests here, two of its own and two that
// were handed over. The blocks hold 64 times 16 positions, far more than they
// need, so that no request is ever pushed out for lack of room.
const (
	together = "8"
	blocks   = "64"
)

// deadWithin is how long the address of a killed engine is waited on. A dead one
// refuses a connection at once.
const deadWithin = 5 * time.Second

// pause is between two looks at something that says nothing on its own.
const pause = 20 * time.Millisecond

// process is one engine or the router.
type process struct {
	listens string // where it listens
	mark    string // of an engine: its start mark
	command *exec.Cmd
	said    *output
	exited  chan struct{} // closed when it is gone and waited for
}

// output keeps the end of what a process said, and gives its first line.
type output struct {
	mu    sync.Mutex
	text  []byte
	first chan string // gets the first line, once
	sent  bool
}

func (o *output) Write(data []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.text = append(o.text, data...)
	if line, _, found := bytes.Cut(o.text, []byte("\n")); found && !o.sent {
		o.first <- string(line)
		o.sent = true
	}
	// The router says a line for each engine it leaves: only the end is kept.
	if o.sent && len(o.text) > 4096 {
		o.text = append(o.text[:0], o.text[len(o.text)-2048:]...)
	}
	return len(data), nil
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return strings.TrimSpace(string(o.text))
}

func startProcess(file string, args ...string) (*process, error) {
	p := &process{command: exec.Command(file, args...), said: &output{first: make(chan string, 1)},
		exited: make(chan struct{})}
	p.command.Stderr = p.said
	// What it leaves running behind it must not keep this waiting.
	p.command.WaitDelay = time.Second
	if err := p.command.Start(); err != nil {
		return nil, fmt.Errorf("starting %s: %w", file, err)
	}
	go func() {
		_ = p.command.Wait() // how it ended is read from ProcessState
		close(p.exited)
	}()
	return p, nil
}

func (p *process) address() string { return p.listens }

func (p *process) state(ctx context.Context) (wire.State, error) {
	return readState(ctx, ours, p.listens)
}

// kill sends signal 9.
func (p *process) kill(context.Context) error {
	// An error means that it is gone already, and its end says how.
	_ = p.command.Process.Kill()
	return nil
}

// ended waits until the process is gone and writes down by which signal it
// ended, 0 when by none. Then it makes sure that the engine is gone with it.
func (p *process) ended(ctx context.Context, k *kills.Kill) error {
	select {
	case <-p.exited:
	case <-ctx.Done():
		return fmt.Errorf("waiting for the killed process %d to be gone: %w", p.command.Process.Pid, ctx.Err())
	}
	status, ok := p.command.ProcessState.Sys().(syscall.WaitStatus)
	if ok && status.Signaled() {
		k.Signal = int(status.Signal())
	}
	return silent(ctx, p.listens, p.mark)
}

func (p *process) remove(context.Context) error {
	p.stop()
	return nil
}

// silent asks at the address of a killed engine for a state, once. The mark of
// that engine means that it lives: the process that was killed is not the one
// that serves, and no record may say that the engine was killed. Another mark is
// another program on the port. A dead engine gives no connection. One that takes
// the question and does not answer in time could be alive and busy.
func silent(ctx context.Context, address, mark string) error {
	short, cancel := context.WithTimeout(ctx, deadWithin)
	defer cancel()
	state, err := readState(short, ours, address)
	switch {
	case ctx.Err() != nil:
		return fmt.Errorf("asking the killed engine at %s: %w", address, ctx.Err())
	case short.Err() != nil:
		return fmt.Errorf("%s neither refused a connection nor answered in %v, after the engine there was killed: "+
			"it cannot be told that the engine is gone", address, deadWithin)
	case err == nil && state.Engine == mark:
		return fmt.Errorf("the engine at %s still answers after its process was killed: something other than "+
			"that process is the engine; it is still running and has to be ended by hand", address)
	}
	return nil
}

// stop ends the process, if there is one, and waits until it is gone.
func (p *process) stop() {
	if p == nil {
		return
	}
	_ = p.command.Process.Kill() // it may be gone already
	<-p.exited
}

// startEngine starts an engine and waits until it says where it listens and
// answers /state, which gives its mark.
func startEngine(ctx context.Context, c config) (*process, error) {
	args := []string{"-serve", "127.0.0.1:0", "-model", c.model, "-sizes", c.sizes,
		"-together", together, "-blocks", blocks}
	p, err := startProcess(c.engine, append(args, c.switches...)...)
	if err != nil {
		return nil, err
	}
	var line string
	select {
	case line = <-p.said.first:
	case <-p.exited:
		err = fmt.Errorf("it ended, %v", p.command.ProcessState)
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err == nil {
		var found bool
		if p.listens, found = strings.CutPrefix(line, "engine: listening on "); !found {
			err = errors.New("it did not say where it listens")
		}
	}
	var state wire.State
	if err == nil {
		state, err = p.state(ctx)
	}
	if err != nil {
		p.stop()
		return nil, fmt.Errorf("waiting for a new engine %s to listen: %w, it said %q", c.engine, err, p.said)
	}
	p.mark = state.Engine
	return p, nil
}

// ours is the client for what is not an answer: no proxy and no kept connection.
var ours = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

func get(ctx context.Context, client *http.Client, url string) (status int, body []byte, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	body, err = io.ReadAll(io.LimitReader(response.Body, wire.Limit+1))
	return response.StatusCode, body, err
}

// readState asks the engine at address for its state.
func readState(ctx context.Context, client *http.Client, address string) (wire.State, error) {
	status, body, err := get(ctx, client, "http://"+address+"/state")
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("status %d", status)
	}
	var state wire.State
	if err == nil {
		state, err = listen.ReadState(bytes.NewReader(body))
	}
	if err != nil {
		return wire.State{}, fmt.Errorf("asking the engine at %s for its state: %w", address, err)
	}
	return state, nil
}

// freePort asks the system for an address that nobody listens on.
func freePort() (string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("looking for a free port: %w", err)
	}
	address := listener.Addr().String()
	return address, listener.Close()
}

// startRouter starts the router in front of the two addresses and waits until
// it answers.
func startRouter(ctx context.Context, file string, engines [2]string) (*process, error) {
	address, err := freePort()
	if err != nil {
		return nil, err
	}
	p, err := startProcess(file, "-listen", address, "-engines", engines[0]+","+engines[1])
	if err != nil {
		return nil, err
	}
	p.listens = address
	for {
		err := routerThere(ctx, address)
		if err == nil {
			return p, nil
		}
		select {
		case <-p.exited:
			return nil, fmt.Errorf("waiting for the router to listen on %s: it ended, %v, and said %q",
				address, p.command.ProcessState, p.said)
		case <-ctx.Done():
			p.stop()
			return nil, fmt.Errorf("waiting for the router to listen on %s: %w, it said %q", address, ctx.Err(), p.said)
		case <-time.After(pause):
		}
	}
}

// routerThere asks for a path that the router does not have, so no engine is
// asked and its turns do not move. Its own words tell it from anything else.
func routerThere(ctx context.Context, address string) error {
	status, body, err := get(ctx, ours, "http://"+address+"/state")
	switch {
	case err != nil:
		return fmt.Errorf("asking the router at %s: %w", address, err)
	case status != http.StatusNotFound || !bytes.HasPrefix(body, []byte("router: ")):
		return fmt.Errorf("asking the router at %s: status %d, %.100q: that is no router", address, status, body)
	}
	return nil
}
