package situations

// Starting a server, waiting until it is ready and stopping it.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/llama"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/server"
)

var errEnded = errors.New("the server ended")

// running is one started server.
type running struct {
	process *server.Process // nil when it could not be started
	client  llama.Client
	done    <-chan struct{} // closed when the server has ended
	info    record.Server   // what goes into the head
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
	r := &running{info: record.Server{Memory: memory, Limit: limit}}
	path := filepath.Join(p.Logs, log)
	process, err := server.Start(ctx, p.Command, memory, limit, path)
	if err != nil {
		r.failed = err
		return r
	}
	r.process, r.done, r.client = process, process.Done(), llama.Client{Port: process.Port}
	if r.failed = r.ready(ctx, p.StartLimit); r.failed != nil {
		return r
	}
	r.doubt = r.describe(ctx, path, p.AnswerLimit)
	return r
}

// gone says that there is no server process and never was a ready one.
func (r *running) gone() bool {
	return r.process == nil || errors.Is(r.failed, errEnded)
}

// ready asks until the server answers that it is ready. There is nothing else
// to wait on than its answer.
func (r *running) ready(ctx context.Context, limit time.Duration) error {
	ctx, cancel := r.within(ctx, limit)
	defer cancel()
	again := time.NewTicker(20 * time.Millisecond)
	defer again.Stop()
	for !r.client.Ready(ctx) {
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for the server to be ready: %w", context.Cause(ctx))
		case <-again.C:
		}
	}
	return nil
}

// describe fills info from the log and the start mark.
func (r *running) describe(ctx context.Context, log string, limit time.Duration) error {
	counters, err := r.counters(ctx, limit)
	file, openErr := os.Open(log)
	if openErr != nil {
		return errors.Join(err, openErr)
	}
	defer file.Close()
	info, logErr := llama.ReadLog(file)
	info.Start, info.Memory, info.Limit = counters.Start, r.info.Memory, r.info.Limit
	r.info = info
	return errors.Join(err, logErr)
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
	return counters, nil
}

// stop kills the server and everything it started. A port that still answers
// afterwards is an error: something outside the server's process group is
// there, and the next server must not be mistaken for it.
func (r *running) stop() error {
	if r.process == nil {
		return nil
	}
	end, err := r.process.Kill()
	if err == nil && !end.PortClosed {
		err = fmt.Errorf("port %d still answers after the server on it was killed", r.client.Port)
	}
	return err
}
