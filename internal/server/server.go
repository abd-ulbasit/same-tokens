// Package server starts the server that the tool is testing, lists the files it
// is made of, and kills it and everything it started.
//
// It exists because the tool has to kill a server half way through an answer,
// and because a result has to say what exactly was running. If it were wrong, a
// server left behind could answer in place of the one that was "killed", an
// answer could look as if it survived a kill that never happened, or two results
// could look like the same build and model when they are not.
//
// No server is left when the tool stops, whether that is Ctrl-C, SIGTERM, a
// panic, an error path or even signal 9. Each server has guards for this, see
// startGuards. What the guards cannot cover: somebody kills the sweeper as well
// as the tool, or a process of the server leaves its process group (setpgid or
// setsid) and the tool is gone before it can do anything about it.
package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// Process is a server that was started.
type Process struct {
	Port int

	claim           io.Closer // keeps others off Port until Kill
	program         *exec.Cmd
	group           int // the process group of the server
	anchor, sweeper guard
	done            chan struct{} // closed when the program has been waited for

	once    sync.Once // for stop, which writes the two below
	stopped error     // what went wrong while stopping
	sent    bool      // we sent signal 9 before the program was seen to end
}

// Start runs command as a server on a free port of 127.0.0.1, with {port},
// {memory} and {limit} filled in. Everything it prints goes to the file log,
// which is replaced. Start does not wait until the server answers. The server is
// killed when ctx ends. Call Kill in every case, also after Done is closed: the
// program may have left processes behind, and the port stays claimed until then.
// Several calls may run at once.
func Start(ctx context.Context, command []string, memory, limit int, log string) (*Process, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("start server %q: %w", command, err)
	}
	port, claim, err := claimPort()
	if err != nil {
		return nil, fmt.Errorf("start server %q: %w", command, err)
	}
	p, err := run(ctx, command, port, memory, limit, log)
	if err != nil {
		claim.Close() // no server, so nobody needs the port
		return nil, err
	}
	p.claim = claim
	return p, nil
}

// run is Start on a port that is already claimed.
func run(ctx context.Context, command []string, port, memory, limit int, log string) (*Process, error) {
	args, err := fill(command, port, memory, limit)
	if err != nil {
		return nil, fmt.Errorf("start server %q: %w", command, err)
	}
	output, err := os.Create(log)
	if err != nil {
		return nil, fmt.Errorf("start server %q: log file: %w", command, err)
	}
	defer output.Close() // the server has its own copy

	p := &Process{Port: port, done: make(chan struct{})}
	if err := p.startGuards(); err != nil {
		return nil, fmt.Errorf("start server %q: guard: %w", command, err)
	}
	p.program = exec.Command(args[0], args[1:]...)
	// A file, not a pipe: waiting for the program then never waits for its children.
	p.program.Stdout, p.program.Stderr = output, output
	p.program.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: p.group}
	if err := p.program.Start(); err != nil {
		return nil, fmt.Errorf("start server %q: %w", args, errors.Join(err, p.endGuards()))
	}
	go p.wait()
	// An error here is not lost: Kill gets the same one from stop.
	context.AfterFunc(ctx, func() { _ = p.stop() })
	return p, nil
}

func fill(command []string, port, memory, limit int) ([]string, error) {
	if len(command) == 0 {
		return nil, errors.New("the command is empty")
	}
	if !strings.Contains(strings.Join(command, "\x00"), "{port}") {
		return nil, errors.New("the command has no {port}, so the tool cannot say where to listen")
	}
	values := strings.NewReplacer(
		"{port}", strconv.Itoa(port), "{memory}", strconv.Itoa(memory), "{limit}", strconv.Itoa(limit))
	args := make([]string, len(command))
	for i, arg := range command {
		args[i] = values.Replace(arg)
	}
	return args, nil
}
