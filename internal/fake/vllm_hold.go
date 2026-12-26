package fake

// For a test that sends requests together through a whole run of a tool. When
// they arrive is up to the machine, and the fake of vLLM starts stepping when no
// new one has come for a moment. A request that is later than that changes who
// is pushed out and when, and with little memory an honest run can then be
// refused. So here no step is made before all of a batch are in the line. A real
// server has nothing like it, and the program fakeserver does not use it.

import (
	"net/http"
	"sync"
	"time"
)

// NewVLLMHeld is NewVLLM for a server whose first alone requests come one at a
// time, and all later ones in batches of together. together 0: nothing is held.
// A batch of which one request is refused or never comes is never stepped.
func NewVLLMHeld(o VLLMOptions, alone, together int) (http.Handler, error) {
	s, err := newVLLMServer(o)
	if err != nil {
		return nil, err
	}
	inner := s.handler()
	var mu sync.Mutex
	asked := 0
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && together > 0 {
			mu.Lock()
			// The batch before is answered, so no step is being made. Said under
			// this lock, so that none of the batch passes before it is said.
			if asked++; asked > alone && (asked-alone-1)%together == 0 {
				s.hold()
				go s.stepWhen(together)
			}
			mu.Unlock()
		}
		inner.ServeHTTP(w, r)
	}), nil
}

// hold keeps join from starting the steps.
func (s *vllmServer) hold() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.working = true
}

// stepWhen makes the steps once so many requests are in the line.
func (s *vllmServer) stepWhen(requests int) {
	for {
		s.mu.Lock()
		there := len(s.line.waiting)
		s.mu.Unlock()
		if there >= requests {
			s.work()
			return
		}
		time.Sleep(time.Millisecond)
	}
}
