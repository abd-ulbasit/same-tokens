package situations

// Starting a server, waiting until it is ready and stopping it.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/server"
)

var errEnded = errors.New("the server ended")

// running is one started server.
type running struct {
	process *server.Process // nil when it could not be started
	client  client.Client
	done    <-chan struct{} // closed when the server has ended
	info    record.Server   // what goes into the head
	kind    client.Kind     // of the plan
	log     string          // the path of the server's log
	logLate *bool           // of the session, nil in some tests; see lateWait
	// failed says why the server never became ready, or nil. Nothing is asked
	// of such a server.
	failed error
	// doubt is why the settings in info cannot be trusted, or nil. It goes into
	// every run of this server.
	doubt error
}

// start starts a server with {memory} and {limit} filled in and waits until it
// is ready. It never returns nil: what went wrong is in failed and doubt. Call
// stop in every case.
func (p Plan) start(ctx context.Context, memory, limit int, log string) *running {
	path := filepath.Join(p.Logs, log)
	r := &running{info: record.Server{Memory: memory, Limit: limit}, kind: p.Kind, log: path}
	process, err := server.Start(ctx, p.Command, memory, limit, path)
	if err != nil {
		r.failed = err
		return r
	}
	r.process, r.done, r.client = process, process.Done(), p.Kind.New(process.Port)
	// One limit for all of starting: until ready, and until the log is complete.
	starting, cancel := r.within(ctx, p.StartLimit)
	defer cancel()
	if r.failed = r.ready(starting); r.failed != nil {
		return r
	}
	r.doubt = r.describe(ctx, starting, path, p.AnswerLimit)
	return r
}

// gone says that there is no server process and never was a ready one.
func (r *running) gone() bool {
	return r.process == nil || errors.Is(r.failed, errEnded)
}

// killServer is a variable so that a test can make the look after a kill fail.
var killServer = (*server.Process).Kill

// askReady is a variable so that a test can make a look fail.
var askReady = client.Client.Ready

// ready asks until the server answers that it is ready. There is nothing else
// to wait on than its answer.
func (r *running) ready(ctx context.Context) error {
	again := time.NewTicker(20 * time.Millisecond)
	defer again.Stop()
	var noPorts error // of the last look, when that is why it failed
	for {
		err := askReady(r.client, ctx)
		if err == nil {
			return nil
		}
		// A look that the end of the time cut off says nothing new.
		if errors.Is(err, syscall.EADDRNOTAVAIL) {
			noPorts = server.NoLocalPorts(err)
		} else if ctx.Err() == nil {
			noPorts = nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for the server to be ready: %w", errors.Join(context.Cause(ctx), noPorts))
		case <-again.C:
		}
	}
}

// describe fills info from the log and the start mark. starting ends when the
// server has taken too long to start or has ended.
func (r *running) describe(ctx, starting context.Context, log string, limit time.Duration) error {
	counters, err := r.counters(ctx, limit)
	info, logErr := r.settings(starting, log)
	info.Start, info.Memory, info.Limit = counters.Start, r.info.Memory, r.info.Limit
	r.info = info
	return errors.Join(err, logErr)
}

// settings asks the client for the server's settings, again and again until it
// says that they are complete: there is nothing else to wait on. When they never
// are, nothing that was read is kept: it could be a part of them. llama.cpp's
// client answers "not complete" while its log lacks the line that comes after
// the settings, so the error names that line. vLLM's does the same with a line of
// its own.
func (r *running) settings(starting context.Context, log string) (record.Server, error) {
	again := time.NewTicker(20 * time.Millisecond)
	defer again.Stop()
	for {
		// Asked before the log is read: a server that has ended writes no more, so
		// a reading that began after that is the last one worth making.
		over := starting.Err() != nil
		info, complete, err := r.readSettings(starting, log)
		if err != nil || complete {
			return info, err
		}
		if over {
			lacks := "the server's log has no line \"model loaded\", so its settings may not all be there"
			if r.kind.Name != "" {
				lacks = "the server's log has no line that ends its start, so its settings may not all be there"
			}
			return record.Server{}, fmt.Errorf("%s: %w", lacks, context.Cause(starting))
		}
		select {
		case <-starting.Done():
		case <-again.C:
		}
	}
}

func (r *running) readSettings(ctx context.Context, path string) (record.Server, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return record.Server{}, false, err
	}
	defer file.Close()
	return r.client.Settings(ctx, file)
}

// within gives a context that ends after limit, or as soon as the server has
// ended. Its cause says which.
func (r *running) within(ctx context.Context, limit time.Duration) (context.Context, func()) {
	ctx, ended := context.WithCancelCause(ctx)
	ctx, cancel := context.WithTimeoutCause(ctx, limit, fmt.Errorf("not done within %v", limit))
	go func() {
		select {
		case <-r.done:
			ended(errEnded)
		case <-ctx.Done():
		}
	}()
	return ctx, func() { cancel(); ended(nil) }
}

// why puts the reason a context ended ahead of the error that it caused.
func (r *running) why(ctx context.Context, err error) error {
	err = server.NoLocalPorts(err)
	select {
	case <-r.done:
		return fmt.Errorf("%w: %w", errEnded, err)
	default:
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %w", context.Cause(ctx), err)
	}
	return err
}

func (r *running) counters(ctx context.Context, limit time.Duration) (record.Counters, error) {
	ctx, cancel := r.within(ctx, limit)
	defer cancel()
	counters, err := r.client.Counters(ctx)
	if err != nil {
		return record.Counters{}, r.why(ctx, err)
	}
	if r.kind.Steps != nil {
		counters.Steps, err = r.stepsFor(ctx, counters.Calls)
		if counters.Steps == nil {
			return record.Counters{}, err
		}
	}
	// With an error, when the log stayed behind: what was read goes into the file.
	return counters, err
}

// stop kills the server and everything it started. A port that is not closed
// afterwards is an error: something outside the server's process group is
// there, and the next server must not be mistaken for it.
func (r *running) stop() error {
	if r.process == nil {
		return nil
	}
	end, err := killServer(r.process)
	if err == nil && !end.PortClosed {
		err = notClosed(r.process.Port, end.Open)
	}
	return err
}

// notClosed says "still answers" only when something did answer.
func notClosed(port int, open error) error {
	if errors.Is(open, server.ErrStillAnswers) {
		return fmt.Errorf("port %d still answers after the server on it was killed", port)
	}
	return fmt.Errorf("port %d was not seen to close after the server on it was killed: %w", port, open)
}
