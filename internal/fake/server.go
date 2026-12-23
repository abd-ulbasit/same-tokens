package fake

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Options say how a fake server behaves.
type Options struct {
	Lie                  string
	Slots, Memory, Limit int
	State                string // folder that outlives the process
	Log                  io.Writer
}

const (
	// A real server takes some milliseconds for a call. Without that the speed
	// of this one would be the noise of the network.
	callCost = 2 * time.Millisecond
	// Requests sent together do not arrive together. An idle server waits until
	// none has arrived for this long, so that they share their first call.
	gatherPause = 20 * time.Millisecond
	// Before the last token of a stream, so that a test has time to kill the
	// server in the middle of it, also on a busy machine.
	lastTokenPause = 2 * time.Second
)

// server drives the scheduler and puts it behind HTTP.
type server struct {
	options   Options
	starts    int    // of a server in this state folder, this one included
	afterKill bool   // the server before this one ended in the middle of an answer
	start     string // the start mark, another one after every start
	arrived   chan struct{}

	lateLog sync.Once // so that a late log is written once

	mu      sync.Mutex // guards all below
	core    *core
	working bool // a goroutine is making calls
}

// New gives a server that has just started. An empty lie is "none".
func New(o Options) (http.Handler, error) {
	s, err := newServer(o)
	if err != nil {
		return nil, err
	}
	return s.handler(), nil
}

// handler writes the log and puts the server behind its addresses.
func (s *server) handler() http.Handler {
	if s.core.lateLog == 0 {
		writeLog(s.options.Log, s.core.logged(logLines(s.options)))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /metrics", s.metrics)
	mux.HandleFunc("POST /completion", s.completion)
	return mux
}

func newServer(o Options) (*server, error) {
	if o.Lie == "" {
		o.Lie = "none"
	}
	lie, known := lies[o.Lie]
	if !known {
		return nil, fmt.Errorf("starting the fake server: there is no lie %q, only %s",
			o.Lie, strings.Join(Lies(), ", "))
	}
	if o.Slots < 1 || o.Memory < 1 || o.Limit < 1 {
		return nil, fmt.Errorf("starting the fake server: slots %d, memory %d and limit %d must each be 1 or more",
			o.Slots, o.Memory, o.Limit)
	}
	if o.State == "" || o.Log == nil {
		return nil, errors.New("starting the fake server: it needs a state folder and a log")
	}
	starts, err := countStart(o.State)
	if err != nil {
		return nil, fmt.Errorf("starting the fake server: %w", err)
	}
	afterKill, err := takeMark(o.State)
	if err != nil {
		return nil, fmt.Errorf("starting the fake server: %w", err)
	}
	s := &server{
		options:   o,
		starts:    starts,
		afterKill: afterKill,
		start:     fmt.Sprint(starts),
		arrived:   make(chan struct{}, 1),
		core:      newCore(o.Slots, o.Memory, o.Limit),
	}
	lie(s)
	return s, nil
}

func (s *server) submit(r *request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.core.add(r)
	select {
	case s.arrived <- struct{}{}:
	default: // a signal is already waiting
	}
	if !s.working {
		s.working = true
		go s.work()
	}
}

func (s *server) cancel(r *request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.core.drop(r)
	s.mark()
}

// work makes calls until no request is left.
func (s *server) work() {
	s.gather()
	for {
		cost, more := s.call()
		if !more {
			return
		}
		time.Sleep(cost)
	}
}

// gather waits for requests that are about to arrive.
func (s *server) gather() {
	quiet := time.NewTimer(gatherPause)
	defer quiet.Stop()
	for {
		s.mu.Lock()
		full := len(s.core.waiting)+len(s.core.running) >= s.core.slots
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

// call makes one call and hands each new token to its request.
func (s *server) call() (cost time.Duration, more bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cost = s.core.cost(callCost)
	got := s.core.turn()
	// Before the tokens leave: whoever has the last one may kill the server, and
	// the mark must not say that this happened in the middle of an answer.
	s.mark()
	for _, r := range got {
		r.out <- r.tokens[len(r.tokens)-1]
		if r.done() {
			close(r.out)
		}
	}
	for _, r := range s.core.running {
		if r.stream && r.want-len(r.answer()) == 1 { // the next call ends it
			cost += lastTokenPause
		}
	}
	s.working = s.core.hasWork()
	return cost, s.working
}

// mark keeps the mark in the state folder while an answer is in progress.
func (s *server) mark() {
	if err := setMark(s.options.State, len(s.core.running) > 0); err != nil {
		// A server that cannot keep its state would mislead the next test.
		panic(fmt.Sprintf("fake server: %v", err))
	}
}
