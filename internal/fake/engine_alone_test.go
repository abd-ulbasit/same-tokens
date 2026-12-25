package fake

// The lies of the fake engine that show over more than one start, in the state,
// in time, or not at all in a whole answer.

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// inNewEngine sends the four questions of "together" to a new engine on state.
func inNewEngine(t *testing.T, lie, state string) enginePlayed {
	t.Helper()
	return enginePlay(t, "together", EngineOptions{Lie: lie, State: state})
}

// Every run of the tool has a new engine, so this lie counts in the folder.
func TestEngineLieWrongSecondTime(t *testing.T) {
	honest := inNewEngine(t, "none", t.TempDir())
	state := t.TempDir()
	for i, want := range []string{"", "q1 token 12-24, q1 score 12-24", "", ""} {
		got := inNewEngine(t, "wrong-second-time", state)
		got.counters.Start = honest.counters.Start // another start, another mark
		for _, a := range got.answers {
			a.got.Start = honest.answers[0].got.Start
		}
		if d := engineDiff(honest, got); d != want {
			t.Errorf("run %d: %q, want %q", i+1, d, want)
		}
	}
}

// killed leaves the state folder as a kill in the middle of an answer does.
func killed(t *testing.T, state string) {
	t.Helper()
	if _, err := countStart(state); err != nil {
		t.Fatal(err)
	}
	if err := setMark(state, true); err != nil {
		t.Fatal(err)
	}
}

// What a lie on a later start shows, against an honest engine of the same start.
func TestEngineLiesOfALaterStart(t *testing.T) {
	for _, l := range []struct {
		lie, scene string
		kill       bool // the start before ended in an answer
		want       string
	}{
		{"wrong-again", "alone", false, "q1 token 1-16, q1 score 1-16"},
		{"wrong-again", "alone", true, ""},
		{"wrong-after-restart", "continued", true, "q2 token 1-8, q2 score 1-8"},
		{"wrong-after-restart", "continued", false, ""},
		{"same-start-mark", "alone", false, ""},
	} {
		var both [2]enginePlayed
		for i, lie := range []string{"none", l.lie} {
			state := t.TempDir()
			enginePlay(t, "alone", EngineOptions{Lie: lie, State: state}) // the first start
			if l.kill {
				killed(t, state)
			}
			both[i] = enginePlay(t, l.scene, EngineOptions{Lie: lie, State: state})
		}
		if got := engineDiff(both[0], both[1]); got != l.want {
			t.Errorf("%s, killed %v: %q, want %q", l.lie, l.kill, got, l.want)
		}
	}
}

func TestEngineLieSameStartMark(t *testing.T) {
	for lie, same := range map[string]bool{"none": false, "same-start-mark": true} {
		state := t.TempDir()
		first := enginePlay(t, "alone", EngineOptions{Lie: lie, State: state})
		killed(t, state)
		next := enginePlay(t, "alone", EngineOptions{Lie: lie, State: state})
		lines := next.answers[0].got.Start
		if (next.counters.Start == first.counters.Start) != same || lines != next.counters.Start {
			t.Errorf("%s: marks %q, then %q and %q in the lines", lie, first.counters.Start, next.counters.Start, lines)
		}
	}
}

// The mark of /state changes; answers, lines and counts do not.
func TestEngineLieRestartsMidway(t *testing.T) {
	honest := enginePlay(t, "together", EngineOptions{})
	if got := engineDiff(honest, enginePlay(t, "together", EngineOptions{Lie: "restarts-midway"})); got != "start" {
		t.Errorf("together: %q", got)
	}
	honest = enginePlay(t, "alone", EngineOptions{})
	if got := engineDiff(honest, enginePlay(t, "alone", EngineOptions{Lie: "restarts-midway"})); got != "" {
		t.Errorf("alone: %q", got)
	}
}

// What /state says, or does not, to the tool.
func TestEngineLiesInTheState(t *testing.T) {
	ctx := patience(t)
	f := serveEngine(t, EngineOptions{Lie: "no-settings"})
	if _, _, err := f.Settings(ctx, nil); err == nil || !strings.Contains(err.Error(), "0 words program=") {
		t.Errorf("no-settings: %v", err)
	}
	countedBy(t, f.Client) // and the counters are there

	f = serveEngine(t, EngineOptions{Lie: "no-counter"})
	if _, err := f.Counters(ctx); err == nil || !strings.Contains(err.Error(), "json.Marshal writes") {
		t.Errorf("no-counter: %v", err)
	}

	f = serveEngine(t, EngineOptions{Lie: "resets-counters"})
	before := countedBy(t, f.Client)
	f.oneByOne(t, askedQuestions(1, 20, 4))
	after := countedBy(t, f.Client)
	if after.Read >= before.Read-900_000 || after.Calls >= before.Calls-900_000 || after.Written >= before.Written ||
		after.Pushed >= before.Pushed || after.Counted.Asked >= before.Counted.Asked ||
		after.Counted.Rows >= before.Counted.Rows || after.Start != before.Start {
		t.Errorf("resets-counters: %+v, then %+v", before, after)
	}

	f = serveEngine(t, EngineOptions{Lie: "hangs-at-start"})
	if err := f.Ready(ctx); err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("hangs-at-start: %v", err)
	}
}

// postEngine sends a question and gives the reply when the status is there.
func postEngine(t *testing.T, f engineFixture, body string) *http.Response {
	t.Helper()
	request, err := http.NewRequestWithContext(patience(t), http.MethodPost,
		"http://127.0.0.1:"+strconv.Itoa(f.Port)+"/answer", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

const eight = `{"tokens":[1,2,3],"length":8,"temperature":0,"seed":0}`

// A status and then nothing, and nothing counted.
func TestEngineLieHangsInAnswer(t *testing.T) {
	f := serveEngine(t, EngineOptions{Lie: "hangs-in-answer"})
	response := postEngine(t, f, eight)
	got := make(chan error, 1)
	go func() {
		_, err := bufio.NewReader(response.Body).ReadByte()
		got <- err
	}()
	select {
	case err := <-got:
		t.Errorf("%d, then %v", response.StatusCode, err)
	case <-time.After(10 * gatherPause):
	}
	if c := countedBy(t, f.Client); response.StatusCode != 200 || c.Counted.Asked != 0 || c.Written != 0 {
		t.Errorf("%d, %+v", response.StatusCode, c)
	}
}

// No line can be read before the last token is written.
func TestEngineLieAllAtOnce(t *testing.T) {
	for _, lie := range []string{"none", "all-at-once"} {
		f := serveEngine(t, EngineOptions{Lie: lie})
		f.s.pause = time.Hour // before the last token
		response := postEngine(t, f, eight)
		got := make(chan string, 1)
		go func() {
			line, _ := bufio.NewReader(response.Body).ReadString('\n')
			got <- line
		}()
		wait := 30 * time.Second
		if lie == "all-at-once" {
			// The honest engine of this test has sent 7 lines by then.
			wait = 20 * gatherPause
		}
		select {
		case line := <-got:
			if lie != "none" || !strings.HasPrefix(line, `{"position":3,`) {
				t.Errorf("%s: a line %q before the end", lie, line)
			}
		case <-time.After(wait):
			if lie != "all-at-once" {
				t.Errorf("%s: no line", lie)
			}
		}
		response.Body.Close()
	}
}

// How long a step takes, for the price.
func TestEngineLiesOfSpeed(t *testing.T) {
	for _, l := range []struct {
		lie    string
		start  int // how many starts in the folder, this one included
		broken bool
		want   time.Duration
	}{
		{"none", 1, false, callCost}, {"none", 3, true, callCost},
		{"half-speed", 1, false, 20 * callCost}, {"half-speed", 1, true, 10 * callCost},
		{"uneven-speed", 2, false, callCost}, {"uneven-speed", 3, false, 3 * callCost},
	} {
		state := t.TempDir()
		for range l.start - 1 {
			killed(t, state)
		}
		s := serveEngine(t, EngineOptions{Lie: l.lie, State: state, BreakRule1: l.broken}).s
		if got := s.line.cost(callCost); got != l.want {
			t.Errorf("%s, start %d, broken %v: %v, want %v", l.lie, l.start, l.broken, got, l.want)
		}
	}
}

// Status codes and words for a question that is not taken.
func TestEngineRefusesBadQuestions(t *testing.T) {
	f := serveEngine(t, EngineOptions{Blocks: 2})
	for body, want := range map[string]string{
		`{"tokens":[],"length":8,"temperature":0,"seed":0}`:      "a question of 0 tokens",
		`{"tokens":[1],"length":0,"temperature":0,"seed":0}`:     "length 0, want at least 1 token",
		`{"tokens":[-1],"length":1,"temperature":0,"seed":0}`:    "token -1 at position 0",
		`{"tokens":[1],"length":99999,"temperature":0,"seed":0}`: "the model has 8192 positions",
		`{"tokens":[1],"length":40,"temperature":0,"seed":0}`:    "it needs 3 blocks of 16 positions, there are 2",
		`{"tokens":[1],"length":1,"temperature":1,"seed":0}`:     "only at temperature 0",
		`{"tokens":null,"length":1,"temperature":0,"seed":0}`:    `"tokens" is null`,
		`nonsense`: "reading the question",
	} {
		response := postEngine(t, f, body)
		said, err := io.ReadAll(response.Body)
		if response.StatusCode != 400 || err != nil || !bytes.Contains(said, []byte(want)) {
			t.Errorf("%s: %d %q, want %q", body, response.StatusCode, said, want)
		}
	}
	if c := countedBy(t, f.Client); c.Counted.Asked != 0 || c.Read != 0 {
		t.Errorf("refused questions are counted: %+v", c)
	}
}
