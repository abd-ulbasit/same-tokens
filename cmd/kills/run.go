// The whole run: start, ask each engine alone, then the rounds. Everything that
// was started is stopped before it returns.

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// record makes the run of c.kills rounds. It gives no run when something could
// not be done: no round is tried again, and none is left out.
func record(ctx context.Context, c config, want verdict.KillsReference) (kills.Run, error) {
	r := &rig{want: want}
	run := kills.Run{Where: "processes", Length: want.Length}
	stop, err := r.start(ctx, c)
	defer stop()
	if err != nil {
		return run, err
	}
	for slot, engine := range r.engines {
		if run.Alone[slot], err = r.alone(ctx, engine.address); err != nil {
			return run, fmt.Errorf("asking engine %d alone: %w", slot+1, err)
		}
	}
	for k := range c.kills {
		p := planned(k, len(want.Questions), want.Length)
		kill, err := r.round(ctx, p)
		if err == nil {
			kill.Next, err = r.replace(ctx, c, p.victim)
		}
		if err != nil {
			return run, fmt.Errorf("round %d: %w", k+1, err)
		}
		run.Kills = append(run.Kills, kill)
	}
	return run, nil
}

// start starts the two engines, a holdback before each, and the router. stop
// ends all that was started, also after an error.
func (r *rig) start(ctx context.Context, c config) (stop func(), err error) {
	var servers []*http.Server
	var router *process
	stop = func() {
		router.stop()
		for _, server := range servers {
			_ = server.Close() // nothing is left that it could tell us
		}
		r.engines[0].stop()
		r.engines[1].stop()
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	for slot := range r.engines {
		if _, err := r.replace(ctx, c, slot); err != nil {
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
	r.router = "http://" + router.address
	return stop, nil
}

// replace puts a new engine in the place of slot, behind the same holdback, so
// that the router keeps its two addresses. It gives the new engine's mark.
func (r *rig) replace(ctx context.Context, c config, slot int) (mark string, err error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	engine, err := startEngine(ctx, c)
	if err != nil {
		return "", err
	}
	// The one before was killed in the round; this only makes sure.
	r.engines[slot].stop()
	r.engines[slot] = engine
	if r.holdbacks[slot] == nil {
		r.holdbacks[slot] = newHoldback()
	}
	r.holdbacks[slot].aim(engine.address)
	return engine.mark, nil
}

// alone asks the engine at address every question, one at a time, at both
// temperatures, and nothing else.
func (r *rig) alone(ctx context.Context, address string) ([]kills.Answer, error) {
	var answers []kills.Answer
	for number := 1; number <= len(r.want.Questions); number++ {
		for _, temperature := range []float64{0, verdict.Chance} {
			one, cancel := context.WithTimeout(ctx, limit)
			answer := begin(one, "http://"+address, r.question(ask{number, temperature}), number).whole()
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
