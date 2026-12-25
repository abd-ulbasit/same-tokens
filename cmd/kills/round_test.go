package main

// One round, against engines that the test plays, and the small things a round
// is made of.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

func playedRound(t *testing.T, r *rig, p plan) kills.Kill {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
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
		r, asked, log := playedRig(t, victim, false, "")
		p := planned(victim, 2, 59)
		p.cut = cut
		k := playedRound(t, r, p)
		marks := []string{"A", "B"}
		if k.Victim != marks[victim] || k.Survivor != marks[1-victim] || k.Signal != 9 {
			t.Errorf("victim %s, survivor %s, signal %d", k.Victim, k.Survivor, k.Signal)
		}
		if !gone(r.engines[victim].(*process)) || gone(r.engines[1-victim].(*process)) {
			t.Errorf("victim %d: the wrong engine was killed", victim)
		}
		// Behind the state right before the kill comes the look at the dead.
		at := slices.Index(log.list, k.Victim+" state")
		if at < 0 || at+1 >= len(log.list) || log.list[at+1] != k.Victim+" state, dead" {
			t.Errorf("between the state and the kill something was asked: %q", log.list)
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
	r, _, _ := playedRig(t, 2, true, "")
	p := planned(0, 2, 59)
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
	got := begin(context.Background(), refusing.URL, wire.Question{Tokens: []int{1}, Length: 2}, 1, after{}).whole()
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
	if _, err := emptied(soon, &process{listens: busy.Listener.Addr().String()}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a line that does not empty: %v", err)
	}
}

// The signal in the record is the one the process ended by.
func TestSignalIsFromTheWaitStatus(t *testing.T) {
	for _, c := range []struct {
		script string
		signal int
	}{{"kill -TERM $$", 15}, {"exit 0", 0}, {"exit 9", 0}, {"exec sleep 600", 9}} {
		p, err := startProcess("sh", "-c", c.script)
		if err != nil {
			t.Fatal(err)
		}
		defer p.stop()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		// All but the last end without us.
		if c.signal != 9 {
			select {
			case <-p.exited:
			case <-ctx.Done():
				t.Fatalf("%q did not end", c.script)
			}
		}
		var k kills.Kill
		if err := errors.Join(p.kill(ctx), p.ended(ctx, &k)); k.Signal != c.signal || err != nil {
			t.Errorf("%q: signal %d, %v, want %d", c.script, k.Signal, err, c.signal)
		}
	}
}

// The answers alone are asked one at a time. The played engine stays with each
// for a while, so that a second one would be there beside it.
func TestAloneIsOneAtATime(t *testing.T) {
	var busy, asked atomic.Int64
	second := make(chan struct{}, 1)
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		if busy.Add(1) > 1 {
			t.Error("two questions at once")
			second <- struct{}{}
		}
		defer busy.Add(-1)
		w.WriteHeader(http.StatusOK)
		http.NewResponseController(w).Flush()
		select {
		case <-second:
		case <-time.After(500 * time.Millisecond):
		}
	}))
	defer engine.Close()
	question := verdict.KillsQuestion{Prompt: []int{1}}
	r := &rig{want: verdict.KillsReference{Length: 1, Questions: []verdict.KillsQuestion{question, question}}}
	answers, err := r.alone(context.Background(), engine.Listener.Addr().String())
	if err != nil || len(answers) != 4 || asked.Load() != 4 {
		t.Errorf("%d answers to %d questions, %v", len(answers), asked.Load(), err)
	}
}

// Another program on the port of the dead engine is no reason to refuse.
func TestAnotherOnThePort(t *testing.T) {
	r, _, log := playedRig(t, 0, false, "somebody")
	p := planned(0, 2, 60)
	if k := playedRound(t, r, p); k.Signal != 9 || !slices.Contains(log.list, "A state, dead") {
		t.Errorf("signal %d, %q", k.Signal, log.list)
	}
}

// Only the mark of the killed engine says that it lives. What does not answer in
// time, or with no state, is no engine that was missed.
func TestSilent(t *testing.T) {
	release := make(chan struct{})
	for _, c := range []struct {
		name    string
		answer  http.HandlerFunc
		refused bool
	}{
		{"its mark", func(w http.ResponseWriter, _ *http.Request) {
			text, _ := json.Marshal(wire.State{Engine: "A"})
			w.Write(text)
		}, true},
		{"another mark", func(w http.ResponseWriter, _ *http.Request) {
			text, _ := json.Marshal(wire.State{Engine: "B"})
			w.Write(text)
		}, false},
		{"no state", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }, false},
		{"no answer in time", func(http.ResponseWriter, *http.Request) { <-release }, true},
	} {
		server := httptest.NewServer(c.answer)
		err := silent(context.Background(), server.Listener.Addr().String(), "A")
		if (err != nil) != c.refused {
			t.Errorf("%s: %v, refused should be %v", c.name, err, c.refused)
		}
		if c.name == "no answer in time" {
			close(release)
		}
		server.Close()
	}
}
