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
	"fmt"
	"net/http"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/schedule"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// most is how many requests can be in the line, those of readers who left too.
const most = 64

// Server is one engine behind HTTP.
type Server struct {
	// Set by New and never changed, so every goroutine may read them.
	patience time.Duration // how long one write to a reader may take
	notes    chan func()   // run by Run, between two steps

	// Of Run's goroutine.
	model   *engine.Model
	line    *schedule.Line
	answers map[int]chan schedule.Token // by ID, of the requests in line
	// What /state says, and counted in it since the start. A handler reads only
	// Engine and Conditions of it, which nobody writes after New. They are fields
	// of their own, so that is no race with the counting.
	said wire.State
}

// New makes a server of an empty line of m. start holds what /state says from
// the start on: Engine, this start's own mark, Conditions, what two engines that
// must give the same bits have in common, and Broken.
func New(m *engine.Model, l *schedule.Line, start wire.State) *Server {
	return &Server{
		said: start, patience: 30 * time.Second, notes: make(chan func()),
		model: m, line: l, answers: map[int]chan schedule.Token{},
	}
}

// Run is the one goroutine of the line. It runs all notes that wait, then
// calculates one step, and with nobody in the line waits for a note. It ends
// only when a step failed: the line cannot be trusted after that. Whoever called
// it must then end the program: nobody runs notes any more, and the cut
// connections are what tells the readers that their answers are not whole.
func (s *Server) Run() error {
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

// note has Run run f and waits until it has.
func (s *Server) note(f func()) {
	done := make(chan struct{})
	s.notes <- func() { f(); close(done) }
	<-done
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
	// Everything but a full line is the question's own fault.
	status := http.StatusBadRequest
	var tokens chan schedule.Token
	if err == nil {
		s.note(func() {
			if s.line.Len() >= most {
				status = http.StatusServiceUnavailable
				err = fmt.Errorf("serve: %d requests are in the line already, try again later", s.line.Len())
				return
			}
			tokens, err = s.join(q)
		})
	}
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	s.send(w, r, q, tokens)
}

// join puts q at the end of the line. A question that is refused is not counted
// and gets no ID. Only for Run's goroutine.
func (s *Server) join(q wire.Question) (chan schedule.Token, error) {
	id := s.said.Questions + 1
	err := s.line.Add(schedule.Request{ID: id, Question: q.Tokens, Length: q.Length,
		Temperature: q.Temperature, Seed: q.Seed})
	if err != nil {
		return nil, err
	}
	s.said.Questions = id
	// All of them, also those that are the answer so far of an earlier request.
	s.said.Read += len(q.Tokens)
	// Made after Add, which has seen that the length is one a model can have.
	s.answers[id] = make(chan schedule.Token, q.Length)
	return s.answers[id], nil
}

// send writes the status at once, so that the router knows the question was
// taken however long it waits, and then a line for each token. A reader that
// leaves, or only closes its sending side, is cut off: a return would end its
// answer in order, as if whole. Its request stays: nothing can be taken out.
func (s *Server) send(w http.ResponseWriter, r *http.Request, q wire.Question, tokens <-chan schedule.Token) {
	w.Header().Set(wire.Conditions, s.said.Conditions)
	w.WriteHeader(http.StatusOK)
	s.flush(w, nil)
	for i := range q.Length {
		var t schedule.Token
		select {
		case t = <-tokens:
		case <-r.Context().Done():
			panic(http.ErrAbortHandler)
		}
		s.write(w, wire.Token{Position: len(q.Tokens) + i,
			Token: t.Token, Fingerprint: t.Fingerprint, Engine: s.said.Engine}, "\n")
	}
}

// write sends value as json.Marshal writes it, which is the only way the readers
// take it, with end behind it.
func (s *Server) write(w http.ResponseWriter, value any, end string) {
	data, err := json.Marshal(value)
	// It cannot: a token and a state hold only numbers and texts.
	if err != nil {
		panic(fmt.Sprintf("serve: writing %+v: %v", value, err))
	}
	s.flush(w, append(data, end...))
}

// flush sends data to the reader now. A reader that does not take it in time, or
// is gone, is cut off: the server closes the connection without ending the answer.
func (s *Server) flush(w http.ResponseWriter, data []byte) {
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
	s.note(func() {
		now = s.said
		now.Steps, now.Rows, now.Pushed = s.model.Steps, s.model.Rows, s.line.Pushed
		now.Waiting = s.line.Len()
	})
	s.write(w, now, "")
}
