package situations

// The price of the safe path of our engine: the same questions, asked together,
// on the safe path and on the fast one. What is said about the rounds is left to
// judge.PathPrice.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

const (
	priceRounds = 16
	// quietLoad is what the load must be under before anything is started: a
	// price that began beside other work is refused after the long run.
	quietLoad = 2.0
)

// fastRound says which rounds take the fast path: safe, fast, fast, safe, four
// times, so that a slow drift of the machine hits both paths.
func fastRound(i int) bool { return i%4 == 1 || i%4 == 2 }

// Price times sixteen rounds, each on a new engine with p.Memory: a warm-up,
// then all questions, p.AtOnce at a time. The fast rounds have fastSwitch behind
// p.Command. load is asked before each round's engine starts, so that the
// round's own warm-up is not in it. p.Cuts, p.LowMemory and p.Limit are not used.
//
// The price needs all rounds, so after one with a Problem no further engine is
// started. The rounds before it are kept, and those after it say that they were
// not run.
//
// Like Run it returns an error only when nothing useful can be recorded, and it
// leaves QuestionsSHA256 to the caller.
func Price(ctx context.Context, p Plan, fastSwitch string, load func() (float64, error)) (record.Price, error) {
	s := &session{plan: p}
	rounds, err := s.price(ctx, fastSwitch, load)
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return record.Price{}, fmt.Errorf("measuring the price: %w", err)
	}
	return record.Price{Head: s.record.Head, Switch: fastSwitch, Rounds: rounds}, nil
}

func (s *session) price(ctx context.Context, fastSwitch string,
	load func() (float64, error)) ([]record.PriceRound, error) {
	p := s.plan
	if err := p.checkPrice(); err != nil {
		return nil, err
	}
	// Before anything is started. Written this way round, so that "not a number"
	// is busy too.
	before, err := load()
	if err != nil {
		return nil, err
	}
	if !(before < quietLoad) {
		return nil, fmt.Errorf("the load is %.2f, it must be under %.0f: stop whatever else is running and try again",
			before, quietLoad)
	}
	if s.record.Head, err = newHead(p); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(p.Logs, 0o700); err != nil {
		return nil, fmt.Errorf("making the folder for the logs: %w", err)
	}
	rounds := make([]record.PriceRound, priceRounds)
	failed := 0 // the number of the round that stopped the price
	for i := range rounds {
		rounds[i] = record.PriceRound{Fast: fastRound(i), Run: record.Run{Situation: record.Together}}
		run := &rounds[i].Run
		if failed > 0 {
			run.Problem = fmt.Sprintf("not run: round %d could not be measured", failed)
			continue
		}
		if i > 0 {
			before, err = load()
		}
		if err != nil {
			note(&run.Problem, err)
		} else {
			s.plan.Command = p.Command
			if rounds[i].Fast {
				s.plan.Command = slices.Concat(p.Command, []string{fastSwitch})
			}
			err := s.onServer(ctx, p.Memory, 0, func(r *running) *string {
				*run = r.round(ctx, p)
				run.Load = before
				return &run.Problem
			})
			if err != nil {
				return nil, err
			}
		}
		if run.Problem != "" {
			failed = i + 1
		}
	}
	return rounds, nil
}

// checkPrice is what the rounds need of a plan.
func (p Plan) checkPrice() error {
	switch {
	case len(p.Questions) == 0 || slices.ContainsFunc(p.Questions, func(q []int) bool { return len(q) == 0 }):
		return errors.New("the plan needs questions, none of them empty")
	case p.Length < 1 || p.AtOnce < 1:
		return fmt.Errorf("length %d and %d at once must each be 1 or more", p.Length, p.AtOnce)
	case p.StartLimit <= 0 || p.AnswerLimit <= 0:
		return fmt.Errorf("the limits %v to start and %v for an answer must be more than 0", p.StartLimit, p.AnswerLimit)
	}
	return nil
}
