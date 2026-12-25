package fake

// The fake of our engine: POST /answer and GET /state, as package serve answers
// them, with the books of engine_line.go behind them.
//
// Simpler than the real one, and why that is enough for the tool:
//   - it answers only at temperature 0, which is all the tool asks;
//   - steps take a fixed short time, and an idle server waits a moment before its
//     first one, so that questions sent together share it;
//   - a reader that leaves does not slow the others, so there is no limit on how
//     long a write may take.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/schedule"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// EnginePause is the pause that the program waits before the last token of the
// first two questions of a start.
const EnginePause = lastTokenPause

// EngineOptions say how a fake of our engine behaves.
type EngineOptions struct {
	Lie              string
	Together, Blocks int    // as the flags of cmd/engine
	State            string // folder that outlives the process
	BreakRule1       bool   // the fast path, and said so
	// Pause is waited before the last token of the first two questions of a
	// start: 0 for none, as in a test, where nobody is killed.
	Pause time.Duration
}

const (
	// The sizes of the model the real engine reads; a test holds them against it.
	enginePositions, engineVocabulary = 8192, vocabulary
	engineMost                        = 64 // requests in the line, as package serve
)

type engineServer struct {
	options   EngineOptions
	starts    int
	afterKill bool
	arrived   chan struct{}
	// pause is waited before the last token of the first two questions of a
	// start. The tool kills an engine that is new or has answered one second
	// half, and its stream looks like every other request: so these two are slow.
	pause time.Duration

	mu      sync.Mutex // guards all below
	line    *engineLine
	working bool
}

// NewEngine gives a fake of our engine that has just started.
func NewEngine(o EngineOptions) (http.Handler, error) {
	s, err := newEngineServer(o)
	if err != nil {
		return nil, err
	}
	return s.handler(), nil
}

func newEngineServer(o EngineOptions) (*engineServer, error) {
	if o.Lie == "" {
		o.Lie = "none"
	}
	lie, known := engineLies[o.Lie]
	if !known {
		return nil, fmt.Errorf("starting the fake engine: there is no lie %q for it, only %s",
			o.Lie, strings.Join(EngineLies(), ", "))
	}
	if o.Together < 1 || o.Blocks < 1 || o.State == "" {
		return nil, fmt.Errorf("starting the fake engine: together %d and blocks %d must each be 1 or more, "+
			"and it needs a state folder", o.Together, o.Blocks)
	}
	starts, err := countStart(o.State)
	if err != nil {
		return nil, fmt.Errorf("starting the fake engine: %w", err)
	}
	afterKill, err := takeMark(o.State)
	if err != nil {
		return nil, fmt.Errorf("starting the fake engine: %w", err)
	}
	s := &engineServer{options: o, starts: starts, afterKill: afterKill, pause: o.Pause,
		arrived: make(chan struct{}, 1), line: newEngineLine(o.Together, o.Blocks)}
	s.line.fast = o.BreakRule1
	// 16 letters and digits, another one after every start.
	s.line.said = wire.State{Engine: fmt.Sprintf("FAKE%012d", starts),
		Conditions: fmt.Sprintf("model=fake program=fake system=%s/%s", runtime.GOOS, runtime.GOARCH)}
	if o.BreakRule1 {
		s.line.said.Broken = "rule 1"
		s.line.said.Conditions += " broken=1"
	}
	lie(s)
	return s, nil
}

func (s *engineServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /answer", s.answer)
	mux.HandleFunc("GET /state", s.tell)
	return mux
}

// refuses says why the real engine would not take q.
func (s *engineServer) refuses(q wire.Question) error {
	err := schedule.Fits(q.Tokens, q.Length, enginePositions, engineVocabulary)
	need := (len(q.Tokens) + q.Length - 1 + blockSize - 1) / blockSize
	if err == nil && need > len(s.line.blocks) {
		err = fmt.Errorf("it needs %d blocks of %d positions, there are %d", need, blockSize, len(s.line.blocks))
	}
	if err == nil && q.Temperature != 0 {
		err = errors.New("the fake engine answers only at temperature 0")
	}
	if err != nil {
		return fmt.Errorf("schedule: adding request %d of %d tokens and length %d: %w",
			s.line.said.Questions+1, len(q.Tokens), q.Length, err)
	}
	return nil
}

// join takes a question into the line, or says with which status it does not.
func (s *engineServer) join(q wire.Question) (*engineRequest, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.line.line); n >= engineMost {
		return nil, http.StatusServiceUnavailable,
			fmt.Errorf("serve: %d requests are in the line already, try again later", n)
	}
	if err := s.refuses(q); err != nil {
		return nil, http.StatusBadRequest, err
	}
	want := len(q.Tokens) + s.line.length(q.Length)
	r := &engineRequest{known: slices.Clone(q.Tokens), question: len(q.Tokens), want: want,
		out: make(chan wire.Token, want-len(q.Tokens))} // nobody waits for a reader
	s.line.accept(s, r)
	return r, http.StatusOK, nil
}

// submit puts r in the line and sees that steps are made. The lock is held.
func (s *engineServer) submit(r *engineRequest) {
	s.line.add(r)
	select {
	case s.arrived <- struct{}{}:
	default:
	}
	if !s.working {
		s.working = true
		go s.work()
	}
}

func (s *engineServer) work() {
	s.gather()
	for {
		wait, more := s.call()
		if !more {
			return
		}
		time.Sleep(wait)
	}
}

// gather waits for requests that are about to arrive.
func (s *engineServer) gather() {
	quiet := time.NewTimer(gatherPause)
	defer quiet.Stop()
	for {
		s.mu.Lock()
		full := len(s.line.line) >= s.line.together
		s.mu.Unlock()
		if full {
			return
		}
		select {
		case <-s.arrived:
			quiet.Reset(gatherPause)
		case <-quiet.C:
			return
		}
	}
}

// call makes one step and hands each token to its request.
func (s *engineServer) call() (wait time.Duration, more bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	wait = s.line.cost(callCost)
	out := s.line.step()
	// Before the tokens leave: whoever has the last one may kill the server.
	if err := setMark(s.options.State, len(s.line.line) > 0); err != nil {
		panic(fmt.Sprintf("fake engine: %v", err))
	}
	for _, w := range out {
		w.to.out <- w.token
		if w.last {
			close(w.to.out)
		}
	}
	if slices.ContainsFunc(s.line.line, func(r *engineRequest) bool { return r.id <= 2 && r.want-len(r.known) == 1 }) {
		wait += s.pause
	}
	s.working = len(s.line.line) > 0
	return wait, s.working
}

// answer sends the status at once and then a line for each token. A reader that
// leaves is cut off; its request stays in the line, as in the real engine.
func (s *engineServer) answer(w http.ResponseWriter, hr *http.Request) {
	q, err := wire.ReadQuestion(hr.Body)
	var r *engineRequest
	status := http.StatusBadRequest
	if err == nil {
		r, status, err = s.join(q)
	}
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	w.Header().Set(wire.Conditions, s.line.said.Conditions)
	w.WriteHeader(http.StatusOK)
	flow := http.NewResponseController(w)
	_ = flow.Flush()
	send := s.line.events(r, func(tokens ...wire.Token) {
		var text []byte
		for _, t := range tokens {
			data, err := json.Marshal(t)
			if err != nil {
				panic(fmt.Sprintf("fake engine: writing %+v: %v", t, err))
			}
			text = append(append(text, data...), '\n')
		}
		// A reader that is gone is noticed through the request's context.
		_, _ = w.Write(text)
		_ = flow.Flush()
	})
	for {
		select {
		case t, more := <-r.out:
			if !more {
				return
			}
			send(t)
		case <-hr.Context().Done():
			panic(http.ErrAbortHandler)
		}
	}
}

func (s *engineServer) tell(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.line.health != http.StatusOK {
		w.WriteHeader(s.line.health)
		return
	}
	now := s.line.said
	now.Waiting = len(s.line.line)
	// The client is this machine and the state is small: the write does not wait.
	_, _ = w.Write(s.line.report(now))
}
