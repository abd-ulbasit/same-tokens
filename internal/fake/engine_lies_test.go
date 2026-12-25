package fake

// One test for each lie of the fake engine: what differs from the honest one,
// and that nothing else does. The honest and the lying engine are sent the same
// in the same order. A lie that needs a process is in cmd/fakeserver.

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// A scene sends questions to one engine and gives back what came of them.
type engineScene struct {
	blocks int
	send   func(t *testing.T, f engineFixture) []*asked
}

var engineScenes = map[string]engineScene{
	"alone": {send: func(t *testing.T, f engineFixture) []*asked {
		all := askedQuestions(3, 20, 16)
		f.oneByOne(t, all)
		return all
	}},
	"together": {send: func(t *testing.T, f engineFixture) []*asked {
		all := askedQuestions(4, 40, 24)
		f.together(t, all)
		return all
	}},
	// The same questions with room for them, but not for their answers.
	"little": {blocks: 12, send: func(t *testing.T, f engineFixture) []*asked {
		all := askedQuestions(4, 40, 24)
		f.together(t, all)
		return all
	}},
	// A question, then itself with the first 8 tokens of its answer behind it, as
	// after a kill.
	"continued": {send: func(t *testing.T, f engineFixture) []*asked {
		first := askedQuestions(1, 20, 16)
		f.oneByOne(t, first)
		second := &asked{send: slices.Concat(first[0].send, first[0].got.Tokens[:8]), length: 8}
		f.oneByOne(t, []*asked{second})
		return append(first, second)
	}},
}

// The same two questions on one engine, the continued one first: that is what
// an engine sees that is killed later, a second half and then a first half.
func init() {
	engineScenes["first half"] = engineScene{send: func(t *testing.T, f engineFixture) []*asked {
		second := askedQuestions(1, 20, 8)[0]
		for range 8 {
			second.send = append(second.send, next(second.send))
		}
		first := askedQuestions(2, 20, 16)[1]
		f.oneByOne(t, []*asked{second, first})
		return []*asked{second, first}
	}}
}

// enginePlayed is one run of a scene.
type enginePlayed struct {
	answers  []*asked
	counters record.Counters
}

func enginePlay(t *testing.T, name string, o EngineOptions) enginePlayed {
	t.Helper()
	o.Blocks = engineScenes[name].blocks
	f := serveEngine(t, o)
	answers := engineScenes[name].send(t, f)
	return enginePlayed{answers, countedBy(t, f.Client)}
}

// places says where two lists differ, from 1: "12", "1-24", or "" nowhere.
func places[T comparable](a, b []T) string {
	var all []string
	from := 0
	for i := range max(len(a), len(b)) + 1 {
		differs := i < max(len(a), len(b)) && (i >= len(a) || i >= len(b) || a[i] != b[i])
		switch {
		case differs && from == 0:
			from = i + 1
		case !differs && from > 0:
			if i == from {
				all = append(all, fmt.Sprint(from))
			} else {
				all = append(all, fmt.Sprintf("%d-%d", from, i))
			}
			from = 0
		}
	}
	return strings.Join(all, " ")
}

// why names the reason for which package own refused an answer.
func why(err error) string {
	for _, reason := range []string{"a line too many", "out of order", "two marks", "ended early", "fingerprint"} {
		if strings.Contains(err.Error(), reason) {
			return reason
		}
	}
	return err.Error()
}

// differences says in short words what the second run has other than the first.
func engineDiff(honest, lying enginePlayed) string {
	var all []string
	for i, a := range honest.answers {
		b := lying.answers[i]
		if b.err != nil {
			all = append(all, fmt.Sprintf("q%d %s", i+1, why(b.err)))
			continue
		}
		if at := places(a.got.Tokens, b.got.Tokens); at != "" {
			all = append(all, fmt.Sprintf("q%d token %s", i+1, at))
		}
		if at := places(a.got.Scores, b.got.Scores); at != "" {
			all = append(all, fmt.Sprintf("q%d score %s", i+1, at))
		}
		if a.got.Start != b.got.Start {
			all = append(all, fmt.Sprintf("q%d mark", i+1))
		}
	}
	h, l := honest.counters, lying.counters
	for _, c := range []struct {
		name string
		by   int64
	}{
		{"steps", l.Calls - h.Calls}, {"read", l.Read - h.Read}, {"written", l.Written - h.Written},
		{"pushed", l.Pushed - h.Pushed}, {"asked", l.Counted.Asked - h.Counted.Asked},
		{"rows", l.Counted.Rows - h.Counted.Rows},
	} {
		if c.by != 0 {
			all = append(all, fmt.Sprintf("%s%+d", c.name, c.by))
		}
	}
	if h.Start != l.Start {
		all = append(all, "start")
	}
	return strings.Join(all, ", ")
}

// Every lie must be here or in a test of its own, named in elsewhere.
var engineShows = []struct{ lie, scene, want string }{
	{"none", "alone", ""}, {"none", "together", ""}, {"none", "little", ""}, {"none", "continued", ""},
	{"wrong-in-stream", "first half", "q2 token 8-16, q2 score 8-16"},
	// Nothing came before, so nothing tells the first half apart.
	{"wrong-in-stream", "alone", ""},
	{"wrong-in-stream", "continued", ""},
	{"none", "first half", ""},
	{"other-score", "together", "q1 score 12"},
	{"other-score", "alone", ""},
	{"same-scores", "together", "q1 token 12-24, q1 score 13-24"},
	{"same-scores", "alone", ""},
	{"keeps-secretly", "alone", "rows-16"},
	{"works-twice", "alone", "rows+1"},
	{"asked-too-often", "alone", "asked+3"},
	{"wrong-first", "together", "q1 token 1-24, q1 score 1-24"},
	{"wrong-middle", "together", "q1 token 12-24, q1 score 12-24"},
	{"wrong-middle", "alone", ""},
	{"wrong-last", "together", "q1 token 24, q1 score 24"},
	{"wrong-after-push", "little", "q4 token 10-24, q4 score 10-24"},
	{"wrong-after-push", "together", ""},
	{"forgets-position", "continued", "q2 token 1-8, q2 score 1-8"},
	{"forgets-position", "alone", ""},
	{"beside-continued", "continued", "steps-3"},
	{"beside-continued", "alone", ""},
	{"never-combines", "together", "steps+78"},
	{"beside-alone", "alone", "steps-26"},
	{"never-pushes", "little", "steps-18, pushed-1, rows-48"},
	{"pushes-nothing", "little", "rows-48"},
	{"pushes-nothing", "together", ""},
	{"pushes-before-answer", "little", "rows-8"},
	{"pushes-when-together", "together", "steps+1, pushed+4, rows+76"},
	{"pushes-when-together", "alone", ""},
	{"short", "alone", "q1 ended early, q2 ended early, q3 ended early, steps-3, written-3, rows-3"},
	{"long", "alone", "q1 a line too many, q2 a line too many, q3 a line too many, steps+3, written+3, rows+3"},
	{"other-traffic", "alone", "steps+15, read+15, written+15, asked+3, rows+27"},
	{"loses-stream-token", "alone", "q1 out of order, q2 out of order, q3 out of order"},
	{"no-scores", "alone", "q1 fingerprint, q2 fingerprint, q3 fingerprint"},
	{"short-score", "alone", "q1 fingerprint, q2 fingerprint, q3 fingerprint"},
	{"other-mark", "alone", "q1 two marks"},
	// Its lines leave together, see TestEngineAllAtOnce; they hold the same.
	{"all-at-once", "alone", ""},
}

// The lies with a test of their own, here or in cmd/fakeserver.
var engineElsewhere = []string{"wrong-second-time", "wrong-again", "wrong-after-restart", "same-start-mark",
	"restarts-midway", "no-settings", "no-counter", "resets-counters", "hangs-at-start", "hangs-in-answer",
	"half-speed", "uneven-speed", "dies-early", "survives", "says-safe"}

func TestEveryEngineLieHasATest(t *testing.T) {
	tested := slices.Clone(engineElsewhere)
	for _, l := range engineShows {
		tested = append(tested, l.lie)
	}
	slices.Sort(tested)
	if got := slices.Compact(tested); !slices.Equal(got, EngineLies()) {
		t.Errorf("tested %v\nlies %v", got, EngineLies())
	}
}

func TestEngineLies(t *testing.T) {
	honest := map[string]enginePlayed{}
	for _, l := range engineShows {
		if _, ok := honest[l.scene]; !ok {
			honest[l.scene] = enginePlay(t, l.scene, EngineOptions{})
		}
		if got := engineDiff(honest[l.scene], enginePlay(t, l.scene, EngineOptions{Lie: l.lie})); got != l.want {
			t.Errorf("%s, %s:\n got %q\nwant %q", l.lie, l.scene, got, l.want)
		}
	}
}

// The same answers and counts as the fast path that says so, under the name of
// the safe one.
func TestEngineLieSaysSafe(t *testing.T) {
	for _, name := range []string{"alone", "together"} {
		fast := enginePlay(t, name, EngineOptions{BreakRule1: true})
		if got := engineDiff(fast, enginePlay(t, name, EngineOptions{Lie: "says-safe"})); got != "" {
			t.Errorf("%s: %s", name, got)
		}
	}
	server, _, err := serveEngine(t, EngineOptions{Lie: "says-safe"}).Settings(patience(t), nil)
	if err != nil || server.Broken != "" || strings.Contains(server.Info, "broken") {
		t.Errorf("%+v, %v", server, err)
	}
}
