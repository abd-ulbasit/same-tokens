package situations

// Asking the questions of one run, one or several at a time.

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// question is one request to make.
type question struct {
	number int // from 1
	send   []int
	length int // tokens to ask for
}

func (r *running) askOne(ctx context.Context, q question, limit time.Duration) (record.Answer, error) {
	ctx, cancel := r.within(ctx, limit)
	defer cancel()
	answer, err := r.client.Ask(ctx, q.send, q.length)
	if err != nil {
		return record.Answer{}, fmt.Errorf("question %d: %w", q.number, r.why(ctx, err))
	}
	// Scores and start mark as they came: what is missing stays missing.
	return record.Answer{Question: q.number, Sent: q.send, Tokens: answer.Tokens, Cached: answer.Cached,
		Scores: answer.Scores, Start: answer.Start}, nil
}

// askAll asks the questions in order and keeps atOnce of them in progress as
// long as there are any left. The answers come back in the order of the
// questions, without those that got none.
//
// After an error no further question is asked: the run cannot count any more,
// and a server that hangs would cost the whole limit for every question. Those
// in progress are left to end.
func (r *running) askAll(ctx context.Context, asks []question, atOnce int, limit time.Duration) ([]record.Answer, error) {
	var (
		mu      sync.Mutex // guards next and failed
		next    int
		failed  error
		workers sync.WaitGroup
		answers = make([]*record.Answer, len(asks))
	)
	take := func() (int, bool) {
		mu.Lock()
		defer mu.Unlock()
		if failed != nil || next == len(asks) || ctx.Err() != nil {
			return 0, false
		}
		next++
		return next - 1, true
	}
	for range atOnce {
		workers.Go(func() {
			for i, more := take(); more; i, more = take() {
				answer, err := r.askOne(ctx, asks[i], limit)
				if err != nil {
					mu.Lock()
					if failed == nil {
						failed = err
					}
					mu.Unlock()
					continue
				}
				answers[i] = &answer
			}
		})
	}
	workers.Wait()
	var got []record.Answer
	for _, answer := range answers {
		if answer != nil {
			got = append(got, *answer)
		}
	}
	return got, failed
}
