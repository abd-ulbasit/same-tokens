// Package serve answers questions over HTTP with one line of requests: many
// HTTP goroutines outside, one goroutine inside, which alone touches the line,
// its pool and the counters. It exists so that no reader, however slow or
// however many, can disturb a sum or hold up the others.
//
// If it were wrong, a reader could get another request's tokens or a wrong
// position, one slow reader could stop everybody, or an answer that lacks tokens
// could end as if it were whole. The router and the kills believe what /state
// says, so wrong counters would let a kill that tested nothing count.
package serve

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/schedule"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// most is how many requests can be in the line, those of readers who left too.
const most = 64

var errStopped = errors.New("serve: the engine stopped after a step failed")

// Server is one engine behind HTTP.
type Server struct {
	// Set by New and never changed, so every goroutine may read them.
	mark, conditions string
	patience         time.Duration // how long one write to a reader may take
	notes            chan func()   // run by Run, between two steps
	stopped          chan struct{} // closed when Run has ended

	// Of Run's goroutine.
	model   *engine.Model
	line    *schedule.Line
	answers map[int]chan schedule.Token // by ID, of the requests in line
	said    wire.State                  // what /state says, and the counters in it
}

// New makes a server of an empty line of m. mark is this start's own, and
// conditions is what two engines that must give the same bits have in common.
func New(m *engine.Model, l *schedule.Line, mark, conditions string) *Server {
	s := &Server{
		mark: mark, conditions: conditions, patience: 30 * time.Second,
		notes: make(chan func()), stopped: make(chan struct{}),
		model: m, line: l, answers: map[int]chan schedule.Token{},
		said: wire.State{Engine: mark, Conditions: conditions},
	}
	// The conditions say which rule is broken, as two such engines must not pass
	// for the same. Read from there, so that the two cannot say different things.
	for _, field := range strings.Fields(conditions) {
		if rule, found := strings.CutPrefix(field, "broken="); found {
			s.said.Broken = "rule " + rule
		}
	}
	return s
}

// Run is the one goroutine of the line. It runs all notes that wait, then
// calculates one step, and with nobody in the line waits for a note. It ends
// only when a step failed: the line cannot be trusted after that.
func (s *Server) Run() error {
	defer close(s.stopped)
	for {
		if s.line.Len() == 0 {
			(<-s.notes)()
			continue
		}
		select {
		case note := <-s.notes:
			note()
		default:
			if err := s.step(); err != nil {
				return fmt.Errorf("serve: with %d requests in the line: %w", s.line.Len(), err)
			}
		}
	}
}

// step calculates one step and hands each token to its request. It never waits:
// every channel has room for the whole answer.
func (s *Server) step() error {
	tokens, _, err := s.line.Step()
	if err != nil {
		return err
	}
	for _, t := range tokens {
		s.said.Written++
		s.answers[t.ID] <- t
		if t.Last {
			delete(s.answers, t.ID)
		}
	}
	return nil
}

// note has Run run f and waits until it has. It says no when Run has ended: f
// has then not run, and never will.
func (s *Server) note(f func()) bool {
	done := make(chan struct{})
	// notes has no room, so a note that was sent is one that Run has taken.
	select {
	case s.notes <- func() { f(); close(done) }:
		<-done
		return true
	case <-s.stopped:
		return false
	}
}

// Handler serves POST /answer and GET /state.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /answer", s.answer)
	mux.HandleFunc("GET /state", s.tell)
	return mux
}

func (s *Server) answer(w http.ResponseWriter, r *http.Request) {
	q, err := wire.ReadQuestion(r.Body)
	if err != nil {
		http.Error(w, "serve: "+err.Error(), http.StatusBadRequest)
		return
	}
	var tokens chan schedule.Token
	var status int
	if !s.note(func() { tokens, status, err = s.join(q) }) {
		status, err = http.StatusServiceUnavailable, errStopped
	}
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	s.send(w, r, q, tokens)
}

// join puts q at the end of the line. A question that is refused is not counted
// and gets no ID. Only for Run's goroutine.
func (s *Server) join(q wire.Question) (chan schedule.Token, int, error) {
	if s.line.Len() >= most {
		return nil, http.StatusServiceUnavailable,
			fmt.Errorf("serve: %d requests are in the line already, try again later", s.line.Len())
	}
	id := s.said.Questions + 1
	err := s.line.Add(schedule.Request{ID: id, Question: q.Tokens, Length: q.Length,
		Temperature: q.Temperature, Seed: q.Seed})
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	s.said.Questions = id
	s.said.Read += len(q.Tokens)
	// Made after Add, which has seen that the length is one a model can have.
	s.answers[id] = make(chan schedule.Token, q.Length)
	return s.answers[id], http.StatusOK, nil
}

// send writes the status at once, so that the router knows the question was
// taken however long it waits, and then a line for each token as it comes. When
// the reader leaves it just ends: the request stays in the line until its answer
// has its length, because nothing can be taken out.
func (s *Server) send(w http.ResponseWriter, r *http.Request, q wire.Question, tokens <-chan schedule.Token) {
	w.Header().Set(wire.Conditions, s.conditions)
	w.WriteHeader(http.StatusOK)
	s.write(w, nil)
	for i := range q.Length {
		var t schedule.Token
		select {
		case t = <-tokens:
		case <-r.Context().Done():
			return
		case <-s.stopped:
			// Nothing is sent any more. What is here is still right. Without the
			// rest the connection is cut: ended in order, it would look whole.
			if len(tokens) == 0 {
				panic(http.ErrAbortHandler)
			}
			t = <-tokens
		}
		line, err := json.Marshal(wire.Token{Position: len(q.Tokens) + i,
			Token: t.Token, Fingerprint: t.Fingerprint, Engine: s.mark})
		if err != nil {
			panic(fmt.Sprintf("serve: writing token %d of request %d: %v", i, t.ID, err))
		}
		s.write(w, append(line, '\n'))
	}
}

// write sends data to the reader now. A reader that does not take it in time, or
// is gone, is cut off: the server closes the connection without ending the answer.
func (s *Server) write(w http.ResponseWriter, data []byte) {
	flow := http.NewResponseController(w)
	err := flow.SetWriteDeadline(time.Now().Add(s.patience))
	if err == nil {
		_, err = w.Write(data)
	}
	if err == nil {
		err = flow.Flush()
	}
	if err != nil {
		panic(http.ErrAbortHandler)
	}
}

// tell answers GET /state. No new line follows: the readers take only the bytes
// that json.Marshal writes.
func (s *Server) tell(w http.ResponseWriter, _ *http.Request) {
	var now wire.State
	if !s.note(func() { now = s.state() }) {
		http.Error(w, errStopped.Error(), http.StatusServiceUnavailable)
		return
	}
	data, err := json.Marshal(now)
	if err != nil {
		panic(fmt.Sprintf("serve: writing the state %+v: %v", now, err))
	}
	s.write(w, data)
}

// state is only for Run's goroutine.
func (s *Server) state() wire.State {
	now := s.said
	now.Steps, now.Rows, now.Pushed = s.model.Steps, s.model.Rows, s.line.Pushed
	now.Waiting = s.line.Len()
	return now
}
