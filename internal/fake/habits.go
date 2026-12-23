package fake

// habits are the places where a server can be told to lie. honest gives what an
// honest server does at each of them, and a lie in lies.go changes one.

import "time"

type habits struct {
	// write gives the token the model writes after r.tokens.
	write func(c *core, r *request) int
	// lose says how many tokens a push-out counts as lost.
	lose func(r *request) int
	// called is what happens after each call, ended when an answer ends.
	called func(c *core)
	ended  func(c *core, r *request)

	// accept takes a new request from HTTP to the scheduler.
	accept func(s *server, r *request)
	// length is how many tokens are written when n are asked for.
	length func(n int) int
	// events wraps the sending of one stream's events.
	events func(send func(reply)) func(reply)
	health int // the status of GET /health
	report func(all []metric) []metric
	logged func(lines []string) []string
	cost   func(d time.Duration) time.Duration // how long a call takes
	// lateLog is 0 when the settings are logged before the server can be asked
	// anything. Else they are logged in two parts, each this long after the one
	// before, counted from the first time it said it was ready.
	lateLog time.Duration
}

func honest() habits {
	return habits{
		write:  func(_ *core, r *request) int { return next(r.tokens) },
		lose:   func(r *request) int { return r.inMemory },
		called: func(*core) {},
		ended:  func(*core, *request) {},
		accept: (*server).submit,
		length: func(n int) int { return n },
		events: func(send func(reply)) func(reply) { return send },
		health: 200,
		report: func(all []metric) []metric { return all },
		logged: func(lines []string) []string { return lines },
		cost:   func(d time.Duration) time.Duration { return d },
	}
}
