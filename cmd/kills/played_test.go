package main

// Engines that the test plays, with the real router. The victim is played slow:
// it holds its lines back until its state is asked, or for a while. So a state
// that is asked before the lines went out shows it. The survivor holds its
// answers back until the victim's process is gone: who reads them all before the
// kill never gets there.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/rescue"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

type playedEngine struct {
	mark            string
	slow            bool
	short           bool // every answer ends without a line
	written, asked  atomic.Int64
	stateAsked      chan struct{}
	stateAskedClose sync.Once
	died            <-chan struct{} // closed when its process is gone
	holdUntil       <-chan struct{} // its lines wait for this, when there is one
	seen            *seen
	heir            string // the mark that answers on its port when it is dead, "" for none
}

// seen is what reached the played engines, in order.
type seen struct {
	mu   sync.Mutex
	list []string
}

func (s *seen) add(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, what)
}

func (p *playedEngine) dead() bool {
	select {
	case <-p.died:
		return true
	default:
		return false
	}
}

func (p *playedEngine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/state" {
		if p.dead() {
			p.seen.add(p.mark + " state, dead")
			if p.heir == "" {
				panic(http.ErrAbortHandler) // a dead engine says nothing
			}
			text, _ := json.Marshal(wire.State{Engine: p.heir})
			w.Write(text)
			return
		}
		p.seen.add(p.mark + " state")
		text, _ := json.Marshal(wire.State{Engine: p.mark, Conditions: "c",
			Questions: int(p.asked.Load()), Written: int(p.written.Load())})
		w.Write(text)
		p.stateAskedClose.Do(func() { close(p.stateAsked) })
		return
	}
	var q wire.Question
	body, _ := io.ReadAll(r.Body)
	if err := json.Unmarshal(body, &q); err != nil {
		panic(err)
	}
	p.seen.add(p.mark + " answer")
	p.asked.Add(1)
	w.Header().Set(wire.Conditions, "c")
	w.WriteHeader(http.StatusOK)
	http.NewResponseController(w).Flush()
	if p.slow {
		select {
		case <-p.stateAsked:
		case <-time.After(time.Second):
		}
	}
	if p.holdUntil != nil {
		select {
		case <-p.holdUntil:
		case <-r.Context().Done():
			return
		}
	}
	if p.short {
		return
	}
	for i := range q.Length {
		text, _ := json.Marshal(wire.Token{Position: len(q.Tokens) + i, Token: i,
			Fingerprint: "0123456789abcdef", Engine: p.mark})
		p.written.Add(1)
		w.Write(append(text, '\n'))
	}
}

// playedRig is a rig with played engines. Each has a process of its own to kill,
// which only sleeps. asked counts what reached each holdback's /state.
// heir is the mark that answers on the port of an engine that died.
func playedRig(t *testing.T, victim int, short bool, heir string) (r *rig, asked *[2]atomic.Int64, log *seen) {
	t.Helper()
	question := verdict.KillsQuestion{Prompt: []int{1, 2}, Seed: 3}
	r = &rig{want: verdict.KillsReference{Length: 60, Questions: []verdict.KillsQuestion{question, question}}}
	asked, log = &[2]atomic.Int64{}, &seen{}
	var both [2]*playedEngine
	var processes [2]*process
	for slot := range r.engines {
		played := &playedEngine{mark: []string{"A", "B"}[slot], slow: slot == victim, short: short,
			stateAsked: make(chan struct{}), seen: log, heir: heir}
		both[slot] = played
		engine := httptest.NewServer(played)
		process, err := startProcess("sleep", "600")
		if err != nil {
			t.Fatal(err)
		}
		played.died, processes[slot] = process.exited, process
		process.listens, process.mark = engine.Listener.Addr().String(), played.mark
		r.engines[slot], r.marks[slot], r.holdbacks[slot] = process, played.mark, newHoldback()
		r.holdbacks[slot].aim(process.listens)
		front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			if q.URL.Path == "/state" {
				asked[slot].Add(1)
			}
			r.holdbacks[slot].ServeHTTP(w, q)
		}))
		r.fronts[slot] = front.Listener.Addr().String()
		t.Cleanup(func() { front.Close(); engine.Close(); process.stop() })
	}
	if victim < 2 {
		both[1-victim].holdUntil = processes[victim].exited
	}
	router := httptest.NewServer(&rescue.Router{Engines: r.fronts[:], Patience: time.Minute, Log: quiet()})
	t.Cleanup(router.Close)
	r.router = router.URL
	return r, asked, log
}

func gone(p *process) bool {
	select {
	case <-p.exited:
		return true
	default:
		return false
	}
}
