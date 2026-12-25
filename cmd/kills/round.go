// One round is one kill: four questions, a kill in the middle of two of them,
// and what every side said. See "The kills" in docs/milestones/4-interfaces.md.
// If it were wrong, the record would tell of another kill than the one that
// happened. It judges nothing: what is wrong with an answer is written down.
//
// "In the middle of two answers" is said of the reader: it has a part of both.
// The engine is ahead of the holdback, and when it dies it has often calculated
// one or both to their end. Last.Waiting says how many it had not.

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// rig is what a round works on: two engines, each behind its holdback, and the
// router in front of the two holdbacks.
type rig struct {
	want      verdict.KillsReference
	router    string // the router's URL
	engines   [2]*process
	holdbacks [2]*holdback
	fronts    [2]string // where the holdbacks listen, for the router
}

func (r *rig) question(a ask) wire.Question {
	q := r.want.Questions[a.question-1]
	return wire.Question{Tokens: q.Prompt, Length: r.want.Length, Temperature: a.temperature, Seed: q.Seed}
}

// round asks, kills and reads, in the order of the design. Kill.Next is left to
// whoever starts the next engine.
func (r *rig) round(ctx context.Context, p plan) (kills.Kill, error) {
	// The end of this cuts every answer that is still being read.
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	victim, survivor := r.engines[p.victim], r.engines[1-p.victim]
	k := kills.Kill{Victim: victim.mark, Survivor: survivor.mark}
	var err error
	if k.Before, err = readState(ctx, survivor.address); err != nil {
		return k, err
	}
	reached := r.holdbacks[p.victim].hold(p.cut)
	defer r.holdbacks[p.victim].release()
	var asked [4]*asking
	for i, a := range p.asks {
		asked[i] = begin(ctx, r.router, r.question(a), a.question)
	}
	if err := atCut(ctx, reached, asked[p.victim], asked[p.victim+2]); err != nil {
		return k, err
	}
	// Nothing may come between these two.
	if k.Last, err = readState(ctx, victim.address); err != nil {
		return k, err
	}
	if k.Signal, err = victim.kill(ctx); err != nil {
		return k, err
	}
	if err := silent(ctx, victim.address, victim.mark); err != nil {
		return k, err
	}
	r.holdbacks[p.victim].release()
	for i, a := range asked {
		k.Answers[i] = a.whole()
	}
	// An answer can end because the time is up. That is no record of a kill.
	if err := ctx.Err(); err != nil {
		return k, fmt.Errorf("waiting for the four answers to end: %w", err)
	}
	if k.After, err = emptied(ctx, survivor.address); err != nil {
		return k, err
	}
	k.Conditions = [2]string{k.Last.Conditions, k.Before.Conditions}
	k.Broken = bothBroken(k.Last.Broken, k.Before.Broken)
	return k, nil
}

// atCut waits until both answers of the victim are held. One that ends instead
// has broken off: then there is nothing left to wait for, and its Problem is in
// the record.
func atCut(ctx context.Context, reached <-chan struct{}, one, other *asking) error {
	for held := 0; held < 2; held++ {
		select {
		case <-reached:
		case <-one.done:
			return nil
		case <-other.done:
			return nil
		case <-ctx.Done():
			return fmt.Errorf("waiting for both answers of the victim to reach the cut, %d of 2 did: %w", held, ctx.Err())
		}
	}
	return nil
}

// emptied reads the survivor's state when it has nothing in its line. Its
// answers are read, so that is at once unless one of them broke off.
func emptied(ctx context.Context, address string) (wire.State, error) {
	for {
		state, err := readState(ctx, address)
		if err != nil || state.Waiting == 0 {
			return state, err
		}
		select {
		case <-ctx.Done():
			return state, fmt.Errorf("waiting for the survivor's line to empty, %d requests are in it: %w",
				state.Waiting, ctx.Err())
		case <-time.After(pause):
		}
	}
}

// bothBroken is Kill.Broken: what both say, or that they do not agree.
func bothBroken(one, other string) string {
	if one == other {
		return one
	}
	if one == "" || other == "" {
		return one + other + ", one of two"
	}
	return one + " and " + other
}
