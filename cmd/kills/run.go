// The whole run: start, ask each engine alone, then the rounds. Every process
// that was started is stopped before it returns.

package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// record makes the run of c.kills rounds. It gives no run when something could
// not be done: no round is tried again, and none is left out.
func record(ctx context.Context, c config, want verdict.KillsReference, errs io.Writer) (kills.Run, error) {
	r := &rig{want: want}
	where, start := "processes", r.processes
	if c.pods.node != "" {
		where, start = "pods", r.pods
	}
	run := kills.Run{Where: where, Length: want.Length}
	stop, err := start(ctx, c)
	defer stop()
	if err != nil {
		return run, err
	}
	for slot, engine := range r.engines {
		if run.Alone[slot], err = r.alone(ctx, engine.address()); err != nil {
			return run, fmt.Errorf("asking engine %d alone: %w", slot+1, err)
		}
	}
	for k := range c.kills {
		p := planned(k, len(want.Questions), r.mostCut)
		kill, err := r.round(ctx, p)
		if err == nil {
			kill.Next, err = r.replace(ctx, p.victim)
		}
		if err != nil {
			return run, fmt.Errorf("round %d: %w", k+1, err)
		}
		run.Kills = append(run.Kills, kill)
	}
	r.removeAll(ctx, errs)
	return run, nil
}

// removeAll takes away both engines after the last round. Pods would be in the
// way of the next run in the same cluster. A record that took many minutes to
// make is not given up because of that: it is said, and the next run would fail
// where it makes its Pods.
func (r *rig) removeAll(ctx context.Context, errs io.Writer) {
	for _, engine := range r.engines {
		if err := engine.remove(ctx); err != nil {
			fmt.Fprintf(errs, "kills: %v\n", err)
		}
	}
}

// processes starts the two engines, a holdback before each, and the router.
// stop ends all that was started, also after an error.
func (r *rig) processes(ctx context.Context, c config) (stop func(), err error) {
	var servers []*http.Server
	var router *process
	stop = func() {
		router.stop()
		for _, server := range servers {
			_ = server.Close() // nothing is left that it could tell us
		}
		for _, engine := range r.engines {
			if p, ok := engine.(*process); ok {
				p.stop()
			}
		}
	}
	r.mostCut = r.want.Length - 1
	r.start = func(ctx context.Context, slot int) (engine, string, error) {
		p, err := startEngine(ctx, c)
		if err != nil {
			return nil, "", err
		}
		// The new one stands behind the same holdback, so that the router
		// keeps its two addresses.
		if r.holdbacks[slot] == nil {
			r.holdbacks[slot] = newHoldback()
		}
		r.holdbacks[slot].aim(p.address())
		return p, p.mark, nil
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	for slot := range r.engines {
		if _, err := r.replace(ctx, slot); err != nil {
			return stop, err
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return stop, fmt.Errorf("listening for a holdback: %w", err)
		}
		server := &http.Server{Handler: r.holdbacks[slot]}
		servers = append(servers, server)
		go func() { _ = server.Serve(listener) }() // it ends when it is closed
		r.fronts[slot] = listener.Addr().String()
	}
	if router, err = startRouter(ctx, c.router, r.fronts); err != nil {
		return stop, err
	}
	r.router = "http://" + router.listens
	return stop, nil
}

// replace takes away the engine of slot, when there is one, and puts a new one
// there. It gives the new engine's mark.
func (r *rig) replace(ctx context.Context, slot int) (mark string, err error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	// A dead Pod has to be gone before one of the same name can be made.
	if old := r.engines[slot]; old != nil {
		if err := old.remove(ctx); err != nil {
			return "", err
		}
	}
	engine, mark, err := r.start(ctx, slot)
	if err != nil {
		return "", err
	}
	r.engines[slot], r.marks[slot] = engine, mark
	return mark, nil
}

// alone asks the engine at address every question, one at a time, at both
// temperatures, and nothing else.
func (r *rig) alone(ctx context.Context, address string) ([]kills.Answer, error) {
	var answers []kills.Answer
	for number := 1; number <= len(r.want.Questions); number++ {
		for _, temperature := range []float64{0, verdict.Chance} {
			one, cancel := context.WithTimeout(ctx, limit)
			answer := begin(one, "http://"+address, r.question(ask{number, temperature}), number, after{}).whole()
			late := one.Err()
			cancel()
			if late != nil {
				return nil, fmt.Errorf("waiting for the answer to question %d at %g: %w", number, temperature, late)
			}
			answers = append(answers, answer)
		}
	}
	return answers, nil
}
