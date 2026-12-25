// One round is one kill: four questions, a kill in the middle of two of them,
// and what every side said. See "The kills" in docs/milestones/4-interfaces.md.
// If it were wrong, the record would tell of another kill than the one that
// happened. It judges nothing: what is wrong with an answer is written down.
//
// "In the middle of two answers" is said of the reader: it has a part of both.
// With processes the engine is ahead of the holdback, and when it dies it has
// often calculated one or both to their end. With Pods nothing is in between.
// Last.Waiting says how many it had not finished.

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// engine is one engine that a round can kill, a process or a Pod.
type engine interface {
	address() string // where it answers, directly and not through the router
	state(ctx context.Context) (wire.State, error)
	// kill sends signal 9 and nothing else.
	kill(ctx context.Context) error
	// ended looks at how the killed engine ended and writes that into k.
	ended(ctx context.Context, k *kills.Kill) error
	remove(ctx context.Context) error
}

// rig is what a round works on: two engines and the router in front of them.
// With processes each engine stands behind a holdback. With Pods there is none.
type rig struct {
	want    verdict.KillsReference
	router  string // the router's URL
	engines [2]engine
	marks   [2]string // their start marks
	// start makes a new engine for a slot and waits until it says who it is.
	start     func(ctx context.Context, slot int) (engine, string, error)
	mostCut   int // the most lines that have arrived at a kill
	holdbacks [2]*holdback
	fronts    [2]string // where the holdbacks listen, for the router
}

// watch says how a round learns that the victim's two answers are at the cut.
// With processes its holdback holds them there and says so. With Pods nothing
// is in between, and the lines that reach the reader are counted.
func (r *rig) watch(p plan) (reached <-chan struct{}, at [4]after, release func()) {
	if h := r.holdbacks[p.victim]; h != nil {
		return h.hold(p.cut), at, h.release
	}
	both := make(chan struct{}, 2)
	at[p.victim] = after{p.cut, both}
	at[p.victim+2] = after{p.cut, both}
	return both, at, func() {}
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
	k := kills.Kill{Victim: r.marks[p.victim], Survivor: r.marks[1-p.victim]}
	var err error
	if k.Before, err = survivor.state(ctx); err != nil {
		return k, err
	}
	reached, at, release := r.watch(p)
	defer release()
	var asked [4]*asking
	for i, a := range p.asks {
		asked[i] = begin(ctx, r.router, r.question(a), a.question, at[i])
	}
	if err := atCut(ctx, reached, asked[p.victim], asked[p.victim+2]); err != nil {
		return k, err
	}
	// Nothing may come between these two.
	if k.Last, err = victim.state(ctx); err != nil {
		return k, err
	}
	if err := victim.kill(ctx); err != nil {
		return k, err
	}
	if err := victim.ended(ctx, &k); err != nil {
		return k, err
	}
	release()
	for i, a := range asked {
		k.Answers[i] = a.whole()
	}
	// An answer can end because the time is up. That is no record of a kill.
	if err := ctx.Err(); err != nil {
		return k, fmt.Errorf("waiting for the four answers to end: %w", err)
	}
	if err := turns(k, p, asked); err != nil {
		return k, err
	}
	if k.After, err = emptied(ctx, survivor); err != nil {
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

// turns says whether the router gave the two answers that were watched to the
// victim, as the plan has it. A router that was asked before this run can be at
// the other engine: then the cut was of the survivor's answers. All four answers
// have been read.
func turns(k kills.Kill, p plan, asked [4]*asking) error {
	for _, i := range []int{p.victim, p.victim + 2} {
		if lines := asked[i].answer.Lines; len(lines) > 0 && lines[0].Engine != k.Victim {
			return fmt.Errorf("the router gave question %d of the round to engine %q, not to the victim %q: "+
				"its turns are not where the plan has them, start a new router", i+1, lines[0].Engine, k.Victim)
		}
	}
	return nil
}

// emptied reads the survivor's state when it has nothing in its line. Its
// answers are read, so that is at once unless one of them broke off.
func emptied(ctx context.Context, survivor engine) (wire.State, error) {
	for {
		state, err := survivor.state(ctx)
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
