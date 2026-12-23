package fake

// Requests sent together arrive when the machine lets them. Tests that need them
// side by side hold the first call back until all are there, so that no load can
// make one of them miss the others.

import (
	"net/http/httptest"
	"testing"
	"time"
)

// serveHeld is serve, with the server at hand.
func serveHeld(t *testing.T, o Options) fixture {
	t.Helper()
	o, log := filled(t, o)
	s, err := newServer(o)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(s.handler())
	t.Cleanup(web.Close)
	return fixture{url: web.URL, log: log, held: s}
}

// until waits for what is true of the server, looked at under its lock.
func (s *server) until(t *testing.T, what string, is func() bool) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(time.Millisecond) {
		s.mu.Lock()
		done := is()
		s.mu.Unlock()
		if done {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("waited for " + what)
		}
	}
}

// hold waits until no calls are being made and then keeps any from starting: to
// the server it looks as if something were already making them.
func (s *server) hold(t *testing.T) {
	t.Helper()
	s.until(t, "the last calls to end", func() bool {
		if s.working {
			return false
		}
		s.working = true
		return true
	})
}

// release makes the calls, once n requests are there.
func (s *server) release(t *testing.T, n int) {
	t.Helper()
	s.until(t, "the requests to arrive", func() bool { return len(s.core.waiting)+len(s.core.running) == n })
	go s.work()
}

// The tests that hold the first call do not see whether an idle server waits for
// requests that are about to arrive. The tool depends on it: what it sends
// together must share a call.
func TestTheFirstCallWaitsForMore(t *testing.T) {
	t.Parallel()
	f := serve(t, Options{})
	asked := time.Now()
	ask(t, f, questions(1, 5)[0], 1)
	if took := time.Since(asked); took < gatherPause {
		t.Errorf("one token took %v, want %v at least", took, gatherPause)
	}
}
