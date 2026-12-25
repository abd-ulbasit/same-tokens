package main

// One round against engines that the test plays, with the real router. The
// victim is played slow: it holds its lines back until its state is asked, or
// for a while. So a state that is asked before the lines went out shows it.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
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
}

func (p *playedEngine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/state" {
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
func playedRig(t *testing.T, victim int, short bool) (r *rig, asked *[2]atomic.Int64) {
	t.Helper()
	question := verdict.KillsQuestion{Prompt: []int{1, 2}, Seed: 3}
	r = &rig{want: verdict.KillsReference{Length: 60, Questions: []verdict.KillsQuestion{question, question}}}
	asked = &[2]atomic.Int64{}
	for slot := range r.engines {
		played := &playedEngine{mark: []string{"A", "B"}[slot], slow: slot == victim, short: short,
			stateAsked: make(chan struct{})}
		engine := httptest.NewServer(played)
		process, err := startProcess("sleep", "600")
		if err != nil {
			t.Fatal(err)
		}
		process.address, process.mark = engine.Listener.Addr().String(), played.mark
		r.engines[slot], r.holdbacks[slot] = process, newHoldback()
		r.holdbacks[slot].aim(process.address)
		front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			if q.URL.Path == "/state" {
				asked[slot].Add(1)
			}
			r.holdbacks[slot].ServeHTTP(w, q)
		}))
		r.fronts[slot] = front.Listener.Addr().String()
		t.Cleanup(func() { front.Close(); engine.Close(); process.stop() })
	}
	router := httptest.NewServer(&rescue.Router{Engines: r.fronts[:], Patience: time.Minute, Log: quiet()})
	t.Cleanup(router.Close)
	r.router = router.URL
	return r, asked
}

func gone(p *process) bool {
	select {
	case <-p.exited:
		return true
	default:
		return false
	}
}

func playedRound(t *testing.T, r *rig, p plan) kills.Kill {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	k, err := r.round(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestRound(t *testing.T) {
	const cut = 17
	for victim := range 2 {
		r, asked := playedRig(t, victim, false)
		p := planned(victim, 2, 60)
		p.cut = cut
		k := playedRound(t, r, p)
		marks := []string{"A", "B"}
		if k.Victim != marks[victim] || k.Survivor != marks[1-victim] || k.Signal != 9 {
			t.Errorf("victim %s, survivor %s, signal %d", k.Victim, k.Survivor, k.Signal)
		}
		if !gone(r.engines[victim]) || gone(r.engines[1-victim]) {
			t.Errorf("victim %d: the wrong engine was killed", victim)
		}
		// The state right before the kill is asked when both answers are held,
		// and of the engine itself.
		if k.Last.Written < 2*cut || k.Last.Engine != k.Victim {
			t.Errorf("right before the kill %+v, want %d written or more", k.Last, 2*cut)
		}
		if n := asked[victim].Load(); n != 0 {
			t.Errorf("the victim's state was asked %d times through the holdback", n)
		}
		if k.Before.Engine != k.Survivor || k.Before.Questions != 0 || k.After.Questions != 4 {
			t.Errorf("before %+v, after %+v", k.Before, k.After)
		}
		if k.Conditions != [2]string{"c", "c"} || k.Broken != "" {
			t.Errorf("conditions %q, broken %q", k.Conditions, k.Broken)
		}
		for i, a := range k.Answers {
			want := p.asks[i]
			if a.Question != want.question || a.Temperature != want.temperature || a.Seed != 3 || a.Problem != "" {
				t.Errorf("answer %d is of question %d at %g, seed %d, %q", i, a.Question, a.Temperature, a.Seed, a.Problem)
			}
			// The router gives answer i to engine i mod 2.
			first := marks[i%2]
			handed := 0
			for _, line := range a.Lines {
				if line.Engine == first {
					handed++
				}
			}
			if len(a.Lines) != 60 || i%2 == victim && handed != cut || i%2 != victim && handed != 60 {
				t.Errorf("answer %d: %d lines, %d of engine %s", i, len(a.Lines), handed, first)
			}
		}
	}
}

// An answer that breaks off before the cut does not stop the round: it gets its
// Problem, and the record says so.
func TestRoundWithABrokenAnswer(t *testing.T) {
	r, _ := playedRig(t, 2, true)
	p := planned(0, 2, 60)
	p.cut = 17
	k := playedRound(t, r, p)
	for i, a := range k.Answers {
		if a.Problem == "" || len(a.Lines) == 60 {
			t.Errorf("answer %d: %d lines and %q", i, len(a.Lines), a.Problem)
		}
	}
}

func TestBothBroken(t *testing.T) {
	for _, c := range [][3]string{
		{"", "", ""}, {"rule 1", "rule 1", "rule 1"}, {"rule 4", "", "rule 4, one of two"},
		{"", "rule 4", "rule 4, one of two"}, {"rule 1", "rule 4", "rule 1 and rule 4"},
	} {
		if got := bothBroken(c[0], c[1]); got != c[2] {
			t.Errorf("%q and %q: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestAnswerThatBreaksOff(t *testing.T) {
	line := `{"position":1,"token":2,"fingerprint":"0123456789abcdef","engine":"A"}` + "\n"
	for _, c := range []struct {
		body    string
		lines   int
		problem string
	}{
		{line + line, 2, ""},
		{line, 1, "it ended in order after 1 lines of 2"},
		{line + line[:20], 1, "after 1 lines:"},
		{line + "nothing\n" + line, 1, "after 1 lines:"},
		{line + line + line, 3, ""}, // a line too many is written down
	} {
		a := &asking{}
		a.read(strings.NewReader(c.body), 2)
		if len(a.answer.Lines) != c.lines || !strings.HasPrefix(a.answer.Problem, c.problem) || c.problem == "" && a.answer.Problem != "" {
			t.Errorf("%q: %d lines, %q", c.body, len(a.answer.Lines), a.answer.Problem)
		}
	}
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "router: nobody", http.StatusBadGateway)
	}))
	defer refusing.Close()
	got := begin(context.Background(), refusing.URL, wire.Question{Tokens: []int{1}, Length: 2}, 1).whole()
	if got.Problem != `status 502: "router: nobody"` || got.Lines == nil {
		t.Errorf("%q, lines %v", got.Problem, got.Lines)
	}
}

// Each wait ends with its context, and says what was waited for.
func TestWaitsEnd(t *testing.T) {
	over, cancel := context.WithCancel(context.Background())
	cancel()
	held := &asking{done: make(chan struct{})}
	err := atCut(over, make(chan struct{}), held, held)
	if err == nil || !strings.Contains(err.Error(), "to reach the cut, 0 of 2 did") {
		t.Errorf("at the cut: %v", err)
	}
	busy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		text, _ := json.Marshal(wire.State{Waiting: 1})
		w.Write(text)
	}))
	defer busy.Close()
	soon, stop := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer stop()
	// The limit can end the look itself, or the pause between two.
	if _, err := emptied(soon, busy.Listener.Addr().String()); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a line that does not empty: %v", err)
	}
}
