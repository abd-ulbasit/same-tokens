package main

// Watching a position, and the clock of a question.

import (
	"io"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// Every position that is read, watched and not. The numbers handed to Watch are
// the engine's own, the stored values among them, so a Watch that wrote to them
// would change the answer it is there to check.
func TestWatchingChangesNothing(t *testing.T) {
	path, _, _ := tinyAsk(t)
	var ask report.Ask
	readJSON(t, path, &ask)
	ask.Watch = nil
	plain := answerTiny(t, ask)
	for i, q := range ask.Questions {
		for position := range len(q) + ask.Length - 1 {
			ask.Watch = append(ask.Watch, report.Place{Question: i + 1, Position: position})
		}
	}
	watched := answerTiny(t, ask)
	sameAnswers(t, watched, plain)
	if watched.LargestStep != plain.LargestStep || !reflect.DeepEqual(watched.Steps, plain.Steps) {
		t.Error("watching changed the steps")
	}
}

// A watched position in the middle of the question has every part but the
// scores, which only the last known token has. Positions come lowest first.
func TestWatchInTheMiddleOfTheQuestion(t *testing.T) {
	path, _, _ := tinyAsk(t)
	var ask report.Ask
	readJSON(t, path, &ask)
	q := ask.Questions[3] // 12 tokens
	run := answerTiny(t, report.Ask{Length: 2, Questions: [][]int{q}, Watch: []report.Place{
		{Question: 1, Position: len(q) - 1}, {Question: 1, Position: 4}, {Question: 1, Position: 0},
	}})
	each := 1 + 8*engine.Tiny.Layers + 1
	if len(run.Values) != 3*each+1 {
		t.Fatalf("%d lines, want %d for each of three positions and one of scores", len(run.Values), each)
	}
	for i, v := range run.Values {
		if want := []int{0, 4, len(q) - 1}[min(i/each, 2)]; v.Position != want {
			t.Fatalf("line %d is of position %d, want %d", i, v.Position, want)
		}
	}
	if middle := run.Values[2*each-1]; middle.Part != "normalize 3" {
		t.Errorf("last line of a middle position: %s", middle.Part)
	}
	if last := run.Values[3*each]; last.Part != "scores" || len(last.Numbers) != engine.Tiny.Vocabulary {
		t.Errorf("last line of the question's end: %s of %d numbers", last.Part, len(last.Numbers))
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
	for _, line := range v.all() {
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

// The speed rule counts the time of reading the question. No bound on real
// durations would hold on every machine, so the clock of the start is replaced:
// it is set back an hour, which First and Last then have to show, and it looks
// whether the engine has calculated anything, which it has not before the
// question is sent.
func TestClockStartsBeforeTheQuestion(t *testing.T) {
	o := options{model: tiny + "model.safetensors", sizeName: "tiny", sizes: engine.Tiny, threads: 1}
	model, _, err := loadModel(o)
	if err != nil {
		t.Fatal(err)
	}
	now = func() time.Time {
		if model.Steps != 0 {
			t.Errorf("the clock was read after %d steps", model.Steps)
		}
		return time.Now().Add(-time.Hour)
	}
	defer func() { now = time.Now }()
	var run report.Run
	ask := report.Ask{Length: 3, Questions: [][]int{make([]int, 20)}}
	if err := answerAll(&run, model, o, ask, io.Discard); err != nil {
		t.Fatal(err)
	}
	if a := run.Answers[0]; a.First < 3600 || a.Last < 3600 {
		t.Errorf("first %g s, last %g s: not counted from the start", a.First, a.Last)
	}
}
