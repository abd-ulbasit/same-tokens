package rescue

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

func TestPassesTheLinesOnAsTheyAre(t *testing.T) {
	a, b := engine(t, all), engine(t, all)
	r, said := router(a.address, b.address)
	wantAnswer(t, ask(t, r), whole())
	wantAsked(t, a, 0)
	wantAsked(t, b)
	if said.String() != "" {
		t.Errorf("the log of a quiet answer says %q", said)
	}
}

// Every way to leave a living or a dead engine: what was whole and in its place
// stays, the next engine is asked for the rest.
func TestCarriesOnAfterABreak(t *testing.T) {
	for what, first := range map[string]step{
		"cut":                     cuts(2, ""),
		"ended too soon":          gives(2),
		"half a line, then cut":   cuts(2, line(5)[:20]),
		"whole JSON, no new line": cuts(2, strings.TrimSuffix(line(5), "\n")),
		"half a line, then end":   writes("same", 2, line(5)[:20]),
		"a position again":        writes("same", 2, line(4)+lines(5, 7)),
		"a position jumped":       writes("same", 2, lines(6, 8)),
		"positions from 0":        writes("same", 2, lines(0, 4)),
		"not a token":             writes("same", 2, "{}\n"+lines(5, 7)),
		"a line too long":         writes("same", 2, strings.Replace(line(5), "MARK", strings.Repeat("M", longestLine), 1)),
	} {
		t.Run(what, func(t *testing.T) {
			a, b := engine(t, first), engine(t, all)
			r, said := router(a.address, b.address)
			wantAnswer(t, ask(t, r), whole())
			wantAsked(t, a, 0)
			wantAsked(t, b, 2)
			if n := strings.Count(said.String(), "left engine "+a.address+" at position 5: "); n != 1 {
				t.Errorf("want one line about leaving the engine, the log says %q", said)
			}
		})
	}
}

func TestASecondKill(t *testing.T) {
	a, b, c := engine(t, cuts(1, "")), engine(t, cuts(2, "")), engine(t, all)
	r, _ := router(a.address, b.address, c.address)
	wantAnswer(t, ask(t, r), whole())
	wantAsked(t, b, 1)
	wantAsked(t, c, 3)
}

func TestNoMoreLinesThanWanted(t *testing.T) {
	a := engine(t, writes("same", 9, ""))
	r, _ := router(a.address)
	wantAnswer(t, ask(t, r), whole())
}

// Not taken: nothing was calculated, and the next engine is asked.
func TestNotTaken(t *testing.T) {
	aim := engine(t, all)
	for what, first := range map[string]step{
		"the line is full": says(503, "64 requests are in the line already"),
		"another status":   says(500, "broken"),
		"no conditions":    writes("", 4, ""),
		"conditions twice": func(w http.ResponseWriter, _ *http.Request, _ wire.Question) {
			w.Header().Add(wire.Conditions, "same")
			w.Header().Add(wire.Conditions, "same")
			send(w, lines(3, 7))
		},
		"a redirect": func(w http.ResponseWriter, request *http.Request, _ wire.Question) {
			http.Redirect(w, request, "http://"+aim.address+"/answer", http.StatusTemporaryRedirect)
		},
		"nobody there": nil,
	} {
		t.Run(what, func(t *testing.T) {
			address := nobody(t)
			if first != nil {
				address = engine(t, first).address
			}
			b := engine(t, all)
			r, said := router(address, b.address)
			began := time.Now()
			wantAnswer(t, ask(t, r), whole())
			if waited := time.Since(began); waited < pause {
				t.Errorf("the next engine was asked after %v, want %v or more", waited, pause)
			}
			wantAsked(t, b, 0)
			if said.String() != "" {
				t.Errorf("no engine was left, but the log says %q", said)
			}
		})
	}
	t.Cleanup(func() { wantAsked(t, aim) })
}

// An engine under other conditions does not carry on an answer, also after it
// was refused once: the conditions are those of the engine that began. Its state
// says so, and it is not asked. The header counts when the state said otherwise.
func TestOtherConditionsDoNotCarryOn(t *testing.T) {
	for what, c := range map[string]struct {
		state string
		asked []int
	}{
		"the state says so":                    {"other", nil},
		"only the header, a moment after that": {"same", []int{1, 1}},
	} {
		t.Run(what, func(t *testing.T) {
			a := engine(t, cuts(1, ""), says(503, "full"), all)
			b := engine(t, writes("other", 3, ""))
			b.states = []step{isIn(c.state)}
			r, _ := router(a.address, b.address)
			wantAnswer(t, ask(t, r), whole())
			wantAsked(t, a, 0, 1, 1)
			wantAsked(t, b, c.asked...)
		})
	}
}

// The header went to the reader, so it holds also when that engine wrote nothing.
func TestTheHeaderTheReaderGotHolds(t *testing.T) {
	a := engine(t, cuts(0, ""), all)
	b := engine(t, writes("other", 4, ""))
	r, _ := router(a.address, b.address)
	wantAnswer(t, ask(t, r), whole())
}

func TestAnEngineUnderOtherConditionsMayBeginAnswers(t *testing.T) {
	a := engine(t, writes("other", 4, ""))
	r, _ := router(a.address)
	wantAnswer(t, ask(t, r), got{status: 200, body: lines(3, 7), conditions: "other"})
	if a.looks() != 0 {
		t.Errorf("the state was read %d times before the beginning", a.looks())
	}
}

func TestNoEngineBeforeAnythingWasSent(t *testing.T) {
	r, said := router(nobody(t), nobody(t))
	r.Patience = 3 * pause
	answer := ask(t, r)
	if answer.status != 502 || answer.cut || !strings.Contains(answer.body, "nobody took the question") {
		t.Errorf("got %+v", answer)
	}
	if !strings.Contains(said.String(), "gave up at position 3: nobody took the question") {
		t.Errorf("the log says %q", said)
	}
}

func TestNoEngineAfterwards(t *testing.T) {
	a := engine(t, cuts(2, ""), says(503, "full"))
	r, said := router(a.address)
	r.Patience = 3 * pause
	wantAnswer(t, ask(t, r), got{status: 200, body: lines(3, 5), conditions: "same", cut: true})
	if !strings.Contains(said.String(), "gave up at position 5: nobody took the question") {
		t.Errorf("the log says %q", said)
	}
}

// turned is a clock that a test turns. It needs its lock: the router stops waiting
// for an engine that never answers, and then nothing else puts the turning before
// the router's next look at the clock.
type turned struct {
	mu  sync.Mutex
	now time.Time
}

func (c *turned) turn(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func (c *turned) read() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// The clock of Patience starts when nobody takes the question, and again after
// somebody did. It is turned by the test.
func TestPatience(t *testing.T) {
	clock := &turned{now: time.Unix(0, 0)}
	later := func(d time.Duration, then step) step {
		return func(w http.ResponseWriter, request *http.Request, q wire.Question) {
			clock.turn(d) // the router is waiting for this answer
			then(w, request, q)
		}
	}
	full := says(503, "full")
	t.Run("a break-off is not on it", func(t *testing.T) {
		a := engine(t, full, full, all)
		mute := engine(t, later(3*time.Second, silent))
		mute.states = []step{later(3*time.Second, silent)}
		r, _ := router(a.address, mute.address)
		r.Patience, r.status, r.now = 2*time.Second, 2*time.Second, clock.read
		wantAnswer(t, ask(t, r), whole())
	})
	t.Run("starts again after a break-off", func(t *testing.T) {
		a := engine(t, full, later(50*time.Second, cuts(1, "")), later(50*time.Second, full), later(50*time.Second, all))
		r, _ := router(a.address)
		r.Patience, r.now = time.Minute, clock.read
		wantAnswer(t, ask(t, r), whole())
	})
	t.Run("ends", func(t *testing.T) {
		a := engine(t, full, later(30*time.Second, full), later(30*time.Second, full), all)
		r, _ := router(a.address)
		r.Patience, r.now = time.Minute, clock.read
		if answer := ask(t, r); answer.status != 502 {
			t.Errorf("got %+v", answer)
		}
		wantAsked(t, a, 0, 0, 0)
	})
}

func TestGivesUpAfterThree(t *testing.T) {
	t.Run("after the status", func(t *testing.T) {
		a := engine(t, cuts(0, ""))
		r, said := router(a.address)
		wantAnswer(t, ask(t, r), got{status: 200, conditions: "same", cut: true})
		wantAsked(t, a, 0, 0, 0)
		if !strings.Contains(said.String(), "gave up at position 3: 3 engines in a row broke off") {
			t.Errorf("the log says %q", said)
		}
	})
	t.Run("before any status", func(t *testing.T) {
		a := engine(t, func(http.ResponseWriter, *http.Request, wire.Question) { panic(http.ErrAbortHandler) })
		r, _ := router(a.address)
		answer := ask(t, r)
		if answer.status != 502 || !strings.Contains(answer.body, "3 engines in a row broke off") {
			t.Errorf("got %+v", answer)
		}
		wantAsked(t, a, 0, 0, 0)
	})
	t.Run("states that break off count too", func(t *testing.T) {
		a := engine(t, cuts(0, ""))
		a.states = []step{says(200, "{}")}
		r, _ := router(a.address)
		wantAnswer(t, ask(t, r), got{status: 200, conditions: "same", cut: true})
		wantAsked(t, a, 0)
		if a.looks() != 2 {
			t.Errorf("the state was read %d times, want 2", a.looks())
		}
	})
	t.Run("a full line in between does not count and does not help", func(t *testing.T) {
		full := says(503, "full")
		a := engine(t, cuts(0, ""), full, cuts(0, ""), full, cuts(0, ""), all)
		r, _ := router(a.address)
		wantAnswer(t, ask(t, r), got{status: 200, conditions: "same", cut: true})
		wantAsked(t, a, 0, 0, 0, 0, 0)
	})
}

func TestANewTokenSetsTheCountBack(t *testing.T) {
	nothing := cuts(0, "")
	a := engine(t, nothing, nothing, cuts(1, ""), nothing, nothing, all)
	r, _ := router(a.address)
	wantAnswer(t, ask(t, r), whole())
	wantAsked(t, a, 0, 0, 0, 1, 1, 1)
}

// A new token gives three tries more, not four: the last engine would have finished.
func TestGivesUpAfterThreeAlsoAfterANewToken(t *testing.T) {
	nothing := cuts(0, "")
	a := engine(t, cuts(1, ""), nothing, nothing, nothing, all)
	r, _ := router(a.address)
	wantAnswer(t, ask(t, r), got{status: 200, body: lines(3, 4), conditions: "same", cut: true})
	wantAsked(t, a, 0, 1, 1, 1)
}

func TestAWrongQuestion(t *testing.T) {
	t.Run("passed on, asked once", func(t *testing.T) {
		a, b := engine(t, says(400, "too long for this model\n")), engine(t, all)
		r, _ := router(a.address, b.address)
		wantAnswer(t, ask(t, r), got{status: 400, body: "too long for this model\n"})
		wantAsked(t, a, 0)
		wantAsked(t, b)
	})
	t.Run("only the first part of its text", func(t *testing.T) {
		a := engine(t, says(400, strings.Repeat("x", longestRefusal+1)))
		r, _ := router(a.address)
		wantAnswer(t, ask(t, r), got{status: 400, body: strings.Repeat("x", longestRefusal)})
	})
	t.Run("a text that never ends", func(t *testing.T) {
		a := engine(t, func(w http.ResponseWriter, request *http.Request, q wire.Question) {
			says(400, "too long")(w, request, q)
			silent(w, request, q)
		})
		r, _ := router(a.address)
		r.status = time.Second
		wantAnswer(t, ask(t, r), got{status: 400, body: "too long"})
	})
	t.Run("for the rest, another engine takes it", func(t *testing.T) {
		a, b := engine(t, cuts(1, ""), all), engine(t, says(400, "no blocks"))
		r, _ := router(a.address, b.address)
		wantAnswer(t, ask(t, r), whole())
		wantAsked(t, a, 0, 1)
		wantAsked(t, b, 1)
	})
	t.Run("for the rest, nobody takes it", func(t *testing.T) {
		a := engine(t, cuts(1, ""), says(400, "no blocks"))
		r, said := router(a.address)
		r.Patience = pause
		wantAnswer(t, ask(t, r), got{status: 200, body: lines(3, 4), conditions: "same", cut: true})
		if asked := a.questions(); len(asked) < 2 || asked[1].Length != 3 {
			t.Errorf("the engine was asked %+v", asked)
		}
		// A refusal is "not taken", not a break-off: only Patience ends it.
		if !strings.Contains(said.String(), "nobody took the question") || !strings.Contains(said.String(), "no blocks") {
			t.Errorf("the log says %q", said)
		}
	})
}
