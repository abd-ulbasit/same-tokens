package situations

// Reading the log of a server that has a line for each step, as vLLM's. The
// counters and this log are two pages of one program, read one after the other.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// lateWait is how long a log is waited for once one was waited for to the limit.
// A server that writes too few lines would else cost a limit at every reading:
// at 2 s, 156 readings cost at most about 5 minutes. It is still a wait, so that
// a line that is only a little late is read.
const lateWait = 2 * time.Second

// errLogBehind marks a log that lacked a line when its wait ended. It is a
// problem of the run or kill, which goes on: what is there goes into the file.
var errLogBehind = errors.New("the log is behind")

// stepsFor reads the log after the counters. The server may still be writing: a
// log with fewer lines than calls is read again until it has them, the wait is
// over or the server has ended. What is there then is returned, and with fewer
// lines it comes with an error, every time.
func (r *running) stepsFor(ctx context.Context, calls int64) (*record.Steps, error) {
	if r.logLate != nil && *r.logLate {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, lateWait, fmt.Errorf("not done within %v", lateWait))
		defer cancel()
	}
	again := time.NewTicker(20 * time.Millisecond)
	defer again.Stop()
	for {
		// Asked before the log is read, as for the settings.
		over := ctx.Err() != nil
		steps, err := r.stepsNow()
		if err != nil || steps.Lines >= calls {
			return steps, err
		}
		if over {
			if r.logLate != nil && !errors.Is(context.Cause(ctx), errEnded) {
				*r.logLate = true
			}
			return steps, fmt.Errorf("%w: the server's log has %d lines of steps and its counters say %d: %w",
				errLogBehind, steps.Lines, calls, context.Cause(ctx))
		}
		select {
		case <-ctx.Done():
		case <-again.C:
		}
	}
}

// stepsNow reads the log once. It returns nil and no error for a kind whose log
// has no such lines.
func (r *running) stepsNow() (*record.Steps, error) {
	if r.kind.Steps == nil {
		return nil, nil
	}
	file, err := os.Open(r.log)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return r.kind.Steps(file)
}
