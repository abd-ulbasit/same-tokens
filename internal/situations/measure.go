package situations

// One run: the counters before, the questions, the counters after.

import (
	"context"
	"fmt"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// measure asks the questions on r and adds the run to the record.
func (s *session) measure(ctx context.Context, r *running, run record.Run, asks []question, atOnce int) {
	s.record.Runs = append(s.record.Runs, r.measure(ctx, run, asks, atOnce, s.plan.AnswerLimit))
}

// measure fills run with what happens when the questions are asked.
//
// llama.cpp adds an answer's tokens to its count of written ones when the
// answer ends: after it has sent the reply, on the same thread that serves the
// counters. So counters read once every reply has arrived include them all.
func (r *running) measure(ctx context.Context, run record.Run, asks []question, atOnce int,
	limit time.Duration) record.Run {
	note(&run.Problem, r.doubt)
	if r.failed != nil {
		note(&run.Problem, r.failed)
		return run
	}
	var err error
	run.Before, err = r.counters(ctx, limit)
	note(&run.Problem, err)
	run.Load, err = load()
	note(&run.Problem, err)

	sent := time.Now()
	run.Answers, err = r.askAll(ctx, asks, atOnce, limit)
	run.Seconds = time.Since(sent).Seconds()
	note(&run.Problem, err)

	run.After, err = r.counters(ctx, limit)
	note(&run.Problem, err)
	return run
}

// note adds what went wrong to a run's Problem, made fit for a public file.
func note(problem *string, err error) {
	if err == nil {
		return
	}
	text := record.Clean(fmt.Sprint(err))
	if *problem != "" {
		text = *problem + "; " + text
	}
	*problem = text
}
