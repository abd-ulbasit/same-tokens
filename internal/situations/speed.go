package situations

// The price of one token per step: the same questions, asked together, with the
// normal limit and with 1. What is said about the rounds is left to judge.Speed.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// warmUp is how many questions a new server answers before its round is timed.
const warmUp = 8

// oneToken says which of the eight rounds have a limit of 1: normal, 1, 1,
// normal, normal, 1, 1, normal, so that a slow drift of the machine hits both.
var oneToken = [8]bool{false, true, true, false, false, true, true, false}

// Speed times eight rounds, each on a new server with p.Memory: a warm-up, then
// all questions, p.AtOnce at a time. p.Cuts and p.LowMemory are not used.
//
// The price needs all eight, so after a round with a Problem no further server is
// started. The rounds before it are kept, and those after it say that they were
// not run: there are always eight, and the judge names the round that failed.
//
// Like Run it returns an error only when nothing useful can be recorded, and it
// leaves QuestionsSHA256 to the caller.
func Speed(ctx context.Context, p Plan) (record.Speed, error) {
	s := &session{plan: p}
	rounds, err := s.speed(ctx)
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return record.Speed{}, fmt.Errorf("measuring the speed: %w", err)
	}
	return record.Speed{Head: s.record.Head, Rounds: rounds}, nil
}

func (s *session) speed(ctx context.Context) ([]record.Round, error) {
	p := s.plan
	if err := p.checkSpeed(); err != nil {
		return nil, err
	}
	head, err := newHead(p)
	if err != nil {
		return nil, err
	}
	s.record.Head = head
	if err := os.MkdirAll(p.Logs, 0o700); err != nil {
		return nil, fmt.Errorf("making the folder for the logs: %w", err)
	}
	rounds := make([]record.Round, len(oneToken))
	for i, one := range oneToken {
		rounds[i] = record.Round{Limit: p.Limit, Run: record.Run{Situation: record.Together}}
		if one {
			rounds[i].Limit = 1
		}
	}
	failed := 0 // the number of the round that stopped the comparison
	for i := range rounds {
		run := &rounds[i].Run
		if failed > 0 {
			run.Problem = fmt.Sprintf("not run: round %d could not be measured", failed)
			continue
		}
		err := s.onServer(ctx, p.Memory, rounds[i].Limit, func(r *running) *string {
			*run = r.round(ctx, p)
			return &run.Problem
		})
		if err != nil {
			return nil, err
		}
		if run.Problem != "" {
			failed = i + 1
		}
	}
	return rounds, nil
}

// checkSpeed is check without the cuts, and with a limit that can be compared.
func (p Plan) checkSpeed() error {
	switch {
	case p.Limit <= 1:
		return fmt.Errorf("the limit %d must be above 1, to be compared with 1", p.Limit)
	case len(p.Questions) == 0 || slices.ContainsFunc(p.Questions, func(q []int) bool { return len(q) == 0 }):
		return errors.New("the plan needs questions, none of them empty")
	case p.Length < 1 || p.AtOnce < 1:
		return fmt.Errorf("length %d and %d at once must each be 1 or more", p.Length, p.AtOnce)
	case p.StartLimit <= 0 || p.AnswerLimit <= 0:
		return fmt.Errorf("the limits %v to start and %v for an answer must be more than 0", p.StartLimit, p.AnswerLimit)
	}
	return nil
}

// round warms the server up and then measures it. The warm-up has ended before
// the counters are read and the clock starts, so it is in neither. When it
// fails, nothing is timed: the round could not count.
func (r *running) round(ctx context.Context, p Plan) record.Run {
	run := record.Run{Situation: record.Together}
	if r.failed == nil {
		if _, err := r.askAll(ctx, p.warmUpQuestions(), p.AtOnce, p.AnswerLimit); err != nil {
			note(&run.Problem, r.doubt)
			note(&run.Problem, fmt.Errorf("warming up: %w", err))
			return run
		}
	}
	return r.measure(ctx, run, p.alone(), p.AtOnce, p.AnswerLimit)
}

// warmUpQuestions are the first questions of the plan, from the first again when
// there are fewer.
func (p Plan) warmUpQuestions() []question {
	all := p.alone()
	asks := make([]question, warmUp)
	for i := range asks {
		asks[i] = all[i%len(all)]
	}
	return asks
}
