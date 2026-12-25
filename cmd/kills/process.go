// The engines and the router as processes of this machine: how one is started,
// asked for its state, killed and ended. Nothing else here knows that they are
// processes, so that another way to run engines has one place to stand beside.
// If it were wrong, another process could die than the record says, the state
// could be read too early or too late, or an engine could live on.
//
// Each process gets a group of its own. A kill is aimed at the one process, so
// that the record says what happened to it. stop ends the whole group, so that
// nothing it started is left.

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

// deadWithin is how long a killed engine may take to refuse a connection. A dead one
// does so at once.
const deadWithin = 5 * time.Second

// pause is between two looks at something that says nothing on its own.
const pause = 20 * time.Millisecond

// process is one engine or the router.
type process struct {
	address string // where it listens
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
	p.command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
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

// kill sends signal 9, waits until the process is gone and says by which signal
// it ended, 0 when by none.
func (p *process) kill(ctx context.Context) (int, error) {
	// An error means that it is gone already, and its end says how.
	_ = p.command.Process.Kill()
	select {
	case <-p.exited:
	case <-ctx.Done():
		return 0, fmt.Errorf("waiting for the killed process %d to be gone: %w", p.command.Process.Pid, ctx.Err())
	}
	status, ok := p.command.ProcessState.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() {
		return 0, nil
	}
	return int(status.Signal()), nil
}

// silent asks a killed engine for its state once. An answer means that the
// process that was killed is not the one that serves, and then no record may say
// that the engine was killed.
func silent(ctx context.Context, address string) error {
	short, cancel := context.WithTimeout(ctx, deadWithin)
	defer cancel()
	_, _, err := get(short, "http://"+address+"/state")
	switch {
	case ctx.Err() != nil:
		return fmt.Errorf("asking the killed engine at %s: %w", address, ctx.Err())
	case err == nil || errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("the engine at %s is still there after its process was killed: "+
			"something other than the killed process is the engine", address)
	}
	return nil
}

// stop ends the process, if there is one, and all of its group, and waits until
// the process is gone.
func (p *process) stop() {
	if p == nil {
		return
	}
	// An error means that nothing of the group is left.
	_ = syscall.Kill(-p.command.Process.Pid, syscall.SIGKILL)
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
		if p.address, found = strings.CutPrefix(line, "engine: listening on "); !found {
			err = errors.New("it did not say where it listens")
		}
	}
	var state wire.State
	if err == nil {
		state, err = readState(ctx, p.address)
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

func get(ctx context.Context, url string) (status int, body []byte, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, err
	}
	response, err := ours.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	body, err = io.ReadAll(io.LimitReader(response.Body, wire.Limit+1))
	return response.StatusCode, body, err
}

// readState asks the engine at address for its state.
func readState(ctx context.Context, address string) (wire.State, error) {
	status, body, err := get(ctx, "http://"+address+"/state")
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
// it answers. It is asked for a path it does not have, so no engine is asked
// and its turns do not move.
func startRouter(ctx context.Context, file string, engines [2]string) (*process, error) {
	address, err := freePort()
	if err != nil {
		return nil, err
	}
	p, err := startProcess(file, "-listen", address, "-engines", engines[0]+","+engines[1])
	if err != nil {
		return nil, err
	}
	p.address = address
	for {
		status, body, err := get(ctx, "http://"+address+"/state")
		if err == nil && status == http.StatusNotFound && bytes.HasPrefix(body, []byte("router: ")) {
			return p, nil
		}
		select {
		case <-p.exited:
			p.stop() // what it started may live on
			return nil, fmt.Errorf("waiting for the router to listen on %s: it ended, %v, and said %q",
				address, p.command.ProcessState, p.said)
		case <-ctx.Done():
			p.stop()
			return nil, fmt.Errorf("waiting for the router to listen on %s: %w, it said %q", address, ctx.Err(), p.said)
		case <-time.After(pause):
		}
	}
}
