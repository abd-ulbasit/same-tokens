package main

// Watching a position, and the clock of a question.

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// Every position that may be watched, watched and not. The numbers handed to Watch are
// the engine's own, the stored values among them, so a Watch that wrote to them
// would change the answer it is there to check.
func TestWatchingChangesNothing(t *testing.T) {
	path, _, _ := tinyAsk(t)
	var ask report.Ask
	readJSON(t, path, &ask)
	ask.Watch = nil
	plain := answerTiny(t, ask)
	watchAll(&ask)
	watched := answerTiny(t, ask)
	sameAnswers(t, watched, plain)
	if watched.LargestStep != plain.LargestStep || !reflect.DeepEqual(watched.Steps, plain.Steps) {
		t.Error("watching changed the steps")
	}
}

// Watched places come lowest first, each with every part, the scores included.
func TestWatchedPlaces(t *testing.T) {
	path, _, _ := tinyAsk(t)
	var ask report.Ask
	readJSON(t, path, &ask)
	q := ask.Questions[3] // 12 tokens
	run := answerTiny(t, report.Ask{Length: 4, Questions: [][]int{q}, Watch: []report.Place{
		{Question: 1, Position: len(q) + 2}, {Question: 1, Position: len(q) - 1}, {Question: 1, Position: len(q)},
	}})
	each := 1 + 8*engine.Tiny.Layers + 2
	if len(run.Values) != 3*each {
		t.Fatalf("%d lines, want %d for each of three positions", len(run.Values), each)
	}
	for i, v := range run.Values {
		if want := []int{len(q) - 1, len(q), len(q) + 2}[i/each]; v.Position != want {
			t.Fatalf("line %d is of position %d, want %d", i, v.Position, want)
		}
	}
	if last := run.Values[each-1]; last.Part != "scores" || len(last.Numbers) != engine.Tiny.Vocabulary {
		t.Errorf("last line of a position: %s of %d numbers", last.Part, len(last.Numbers))
	}
}

// watchAll watches every position that may be watched: from each question's last
// token on.
func watchAll(ask *report.Ask) {
	ask.Watch = nil
	for i, q := range ask.Questions {
		for position := len(q) - 1; position < len(q)+ask.Length-1; position++ {
			ask.Watch = append(ask.Watch, report.Place{Question: i + 1, Position: position})
		}
	}
}

// Position 0 of a question of 20 tokens is calculated, and has no scores. The
// ask file is refused for this, so the ask is given to answerAll itself: what a
// change of the line could leave out must end the run, not be missing from it.
func TestAPlaceWithoutAllItsValuesEndsTheRun(t *testing.T) {
	o, model := tinyModel(t)
	var run report.Run
	ask := report.Ask{Length: 3, Questions: [][]int{make([]int, 20)},
		Watch: []report.Place{{Question: 1, Position: 0}}}
	err := answerAll(&run, model, o, ask)
	want := "question 1, position 0: 18 lines of layer values, want 19"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%v, want %q", err, want)
	}
}

// The judge compares the reference's layer values, so each of its places must be
// one that may be watched.
func TestReferencePlacesCanBeWatched(t *testing.T) {
	for _, folder := range []string{"../../reference/", tiny} {
		var want reference
		var values layerValues
		readJSON(t, folder+"tokens.json", &want)
		readJSON(t, folder+"values.json", &values)
		ask := report.Ask{Length: len(want.Questions[0].Answer)}
		for _, q := range want.Questions {
			ask.Questions = append(ask.Questions, q.Prompt)
		}
		for _, v := range values.Values {
			place := report.Place{Question: v.Question, Position: v.Position}
			if !slices.Contains(ask.Watch, place) {
				ask.Watch = append(ask.Watch, place)
			}
		}
		if err := checkWatch(ask); err != nil || len(ask.Watch) == 0 {
			t.Errorf("%s: %d places, %v", folder, len(ask.Watch), err)
		}
	}
}

// A second reading replaces the lines of the first one by one, and keeps those it
// does not have itself.
func TestNewerValuesReplaceOlder(t *testing.T) {
	v := newWatchedValues(2, []report.Place{{Question: 1, Position: 3}, {Question: 2, Position: 5}})
	if v.watch(3) != nil {
		t.Error("watches a position of another question")
	}
	first, numbers := v.watch(5), []float32{1}
	first("key", 0, numbers)
	first("key", 1, numbers)
	first("scores", -1, numbers)
	numbers[0] = -2 // the engine's row is used again
	second := v.watch(5)
	second("key", 0, numbers)
	second("key", 1, numbers)
	var got []string
	// No layers: the three lines of a position are all that is wanted.
	all, err := v.all(0)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range all {
		got = append(got, line.Part)
		want := map[bool][]float32{true: {1}, false: {-2}}[line.Part == "scores"]
		if line.Question != 2 || line.Position != 5 || !slices.Equal(line.Numbers, want) ||
			line.Largest != max(want[0], -want[0]) {
			t.Errorf("%+v, want numbers %v", line, want)
		}
	}
	if !slices.Equal(got, []string{"key", "key", "scores"}) {
		t.Errorf("lines %v", got)
	}
}

func tinyModel(t *testing.T) (options, *engine.Model) {
	t.Helper()
	o := options{model: tiny + "model.safetensors", sizeName: "tiny", sizes: engine.Tiny, threads: 1}
	model, err := loadModel(o)
	if err != nil {
		t.Fatal(err)
	}
	return o, model
}

// No bound on real durations would hold on every machine. So the clock is
// replaced by one that shows an hour for each step the engine has calculated:
// every time in the run is then a count of steps.
func stepClock(t *testing.T, model *engine.Model) {
	start := time.Now()
	now = func() time.Time { return start.Add(time.Duration(model.Steps) * time.Hour) }
	t.Cleanup(func() { now = time.Now })
}

// The speed rule counts the time of reading the question, so the clock starts
// before it, and a token's time is read after the step that gave it. Alone, the
// second question starts its own clock. Together, it is sent with the first and
// waits for it, one at a time here, and the wait counts.
func TestClockStartsBeforeTheQuestion(t *testing.T) {
	ask := report.Ask{Length: 3, Questions: [][]int{make([]int, 20), {1, 2, 3, 4, 5}}}
	for _, c := range []struct {
		together, blocks     int
		first, last, waiting float64 // hours
	}{
		{0, 0, 2, 4, 1},
		{1, 3, 2, 4, 5},
	} {
		o, model := tinyModel(t)
		o.together, o.blocks = c.together, c.blocks
		stepClock(t, model)
		var run report.Run
		if err := answerAll(&run, model, o, ask); err != nil {
			t.Fatal(err)
		}
		a, b := run.Answers[0], run.Answers[1]
		if a.First != c.first*3600 || a.Last != c.last*3600 || b.First != c.waiting*3600 {
			t.Errorf("together %d: first %g s and last %g s, then first %g s; want %g, %g, %g hours",
				c.together, a.First, a.Last, b.First, c.first, c.last, c.waiting)
		}
	}
}

// A question alone has blocks of its own, and a person waits while they are made.
func TestClockStartsBeforeThePool(t *testing.T) {
	o, model := tinyModel(t)
	reads, atPool := 0, -1
	now = func() time.Time { reads++; return time.Now() }
	makePool = func(s engine.Sizes, blocks int) *memory.Pool { atPool = reads; return newPool(s, blocks) }
	defer func() { now, makePool = time.Now, newPool }()
	var run report.Run
	if err := answerAll(&run, model, o, report.Ask{Length: 2, Questions: [][]int{{1}}}); err != nil {
		t.Fatal(err)
	}
	if atPool != 1 {
		t.Errorf("the pool was made after %d readings of the clock, want 1", atPool)
	}
}
