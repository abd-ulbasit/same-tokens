package fake

// For a test that sends requests together through a whole run of a tool. When
// they arrive is up to the machine, and the fake of vLLM starts stepping when no
// new one has come for a moment. A request that is later than that changes who
// is pushed out and when, and with little memory an honest run can then be
// refused. So here no step is made before all of a batch are in the line. A real
// server has nothing like it, and the program fakeserver does not use it.

import (
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"
)

// How long a batch may take to be complete. Far more than a busy machine needs,
// and well before the tool gives up on an answer and can only say which one.
const heldFor = 20 * time.Second

// NewVLLMHeld is NewVLLM for a server whose first alone requests come one at a
// time, and all later ones in batches of together. together 0: nothing is held.
// A batch of which one request is refused or never comes is never stepped: the
// server says how many did come, and ends. Its other requests come alone, so
// it waits for no more of them before a step.
func NewVLLMHeld(o VLLMOptions, alone, together int) (http.Handler, error) {
	s, err := newVLLMServer(o)
	if err != nil {
		return nil, err
	}
	s.gathers = 0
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
				go s.stepWhen(together, heldFor, func() { os.Exit(3) })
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

// stepWhen makes the steps once so many requests are in the line, and ends the
// server when they are not there within the time.
func (s *vllmServer) stepWhen(requests int, within time.Duration, end func()) {
	for deadline := time.Now().Add(within); ; {
		s.mu.Lock()
		there := len(s.line.waiting)
		short := there < requests && time.Now().After(deadline)
		if short {
			// Begins as what serversSaid of the tests of the command prints. A
			// server that cannot write it ends all the same.
			_, _ = fmt.Fprintf(s.options.Log, "fakeserver: %d of %d requests arrived after %v\n", there, requests, within)
		}
		s.mu.Unlock()
		if short {
			end()
			return
		}
		if there >= requests {
			s.work()
			return
		}
		time.Sleep(time.Millisecond)
	}
}
