package main

// Several questions at once, through the program: the same answers as alone, a
// log that the judge of the log takes, and the fields that say how it was run.

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// sharingAsk is the tiny questions and two of them behind a common beginning of
// two blocks, with the reference's places watched.
func sharingAsk(t *testing.T) report.Ask {
	t.Helper()
	path, want, _ := tinyAsk(t)
	var ask report.Ask
	readJSON(t, path, &ask)
	var beginning []int
	for i := range 32 {
		beginning = append(beginning, (5+7*i)%64)
	}
	for _, q := range want.Questions[:2] {
		ask.Questions = append(ask.Questions, append(slices.Clone(beginning), q.Prompt...))
	}
	return ask
}

// answerTiny runs the ask and gives the run.
func answerTiny(t *testing.T, ask report.Ask, more ...string) report.Run {
	t.Helper()
	out := filepath.Join(t.TempDir(), "run.json")
	args := []string{"-model", tiny + "model.safetensors", "-sizes", "tiny", "-ask", writeAsk(t, ask), "-out", out}
	code, stdout, stderr := engineRun(t, append(args, more...)...)
	if code != 0 || stdout != "" {
		t.Fatalf("%v: exit %d, standard output %q, errors:\n%s", more, code, stdout, stderr)
	}
	var run report.Run
	readJSON(t, out, &run)
	return run
}

// judged holds the log of run against the judge's rules.
func judged(t *testing.T, ask report.Ask, run report.Run) verdict.Seen {
	t.Helper()
	asked := verdict.Asked{Questions: ask.Questions, Arrives: ask.Arrives, Positions: 16}
	for range ask.Questions {
		asked.Lengths = append(asked.Lengths, ask.Length)
	}
	if asked.Arrives == nil {
		asked.Arrives = make([]int, len(ask.Questions))
	}
	seen, err := verdict.Steps(asked, run)
	if err != nil {
		t.Fatalf("the judge of the log: %v", err)
	}
	return seen
}

func sameAnswers(t *testing.T, got, want report.Run) {
	t.Helper()
	if len(got.Answers) != len(want.Answers) {
		t.Fatalf("%d answers, want %d", len(got.Answers), len(want.Answers))
	}
	for i, a := range got.Answers {
		w := want.Answers[i]
		if !slices.Equal(a.Tokens, w.Tokens) || !slices.Equal(a.Fingerprints, w.Fingerprints) {
			t.Errorf("question %d: not the tokens and fingerprints of alone", i+1)
		}
		if a.First <= 0 || a.Last < a.First {
			t.Errorf("question %d: first %v, last %v", i+1, a.First, a.Last)
		}
	}
}

// sameLines holds each line of layer values against the line of alone. Positions
// that a question found in a block of another were never calculated for it, so
// their lines are missing: only the two behind a common beginning can do that,
// and only inside it.
func sameLines(t *testing.T, got, alone []report.Values) {
	t.Helper()
	at := 0
	for _, w := range alone {
		place := func(v report.Values) string {
			return fmt.Sprintf("question %d, position %d, %s %d", v.Question, v.Position, v.Part, v.Layer)
		}
		if at < len(got) && place(got[at]) == place(w) {
			if !reflect.DeepEqual(got[at], w) {
				t.Fatalf("%s: not the values of alone", place(w))
			}
			at++
		} else if w.Question <= 6 || w.Position >= 32 {
			t.Fatalf("%s: the line is missing", place(w))
		}
	}
	if at != len(got) {
		t.Fatalf("%d lines, %d of them are lines of alone", len(got), at)
	}
}

// Every position is watched: who is pushed out reads positions again, the second
// time without scores, and the values must still be those of alone.
func TestTogetherIsAsAlone(t *testing.T) {
	ask := sharingAsk(t)
	ask.Watch = nil
	for i, q := range ask.Questions {
		for position := range len(q) + ask.Length - 1 {
			ask.Watch = append(ask.Watch, report.Place{Question: i + 1, Position: position})
		}
	}
	alone := answerTiny(t, ask)
	seen := judged(t, ask, alone)
	if alone.Together != 0 || alone.Blocks != 0 || alone.Broken != "" || seen.PerStep != 1 {
		t.Errorf("alone: together %d, blocks %d, broken %q, %g per step",
			alone.Together, alone.Blocks, alone.Broken, seen.PerStep)
	}
	run := answerTiny(t, ask, "-together", "8", "-blocks", "8", "-piece", "11", "-threads", "2")
	sameAnswers(t, run, alone)
	sameLines(t, run.Values, alone.Values)
	if run.Together != 8 || run.Blocks != 8 || run.Broken != "" || run.LargestStep != 11 || run.Threads != 2 {
		t.Errorf("together %d, blocks %d, broken %q, largest step %d, %d threads",
			run.Together, run.Blocks, run.Broken, run.LargestStep, run.Threads)
	}
	seen = judged(t, ask, run)
	if seen.PerStep < 2 || seen.Shared == 0 || seen.PushedInAnswer == 0 || seen.Again == 0 {
		t.Errorf("want a run with sharing and push-outs, got %+v", seen)
	}
}

// The reference's layer values arrive under their own question also when the
// questions are answered at once.
func TestLayerValuesTogether(t *testing.T) {
	path, _, values := tinyAsk(t)
	var ask report.Ask
	readJSON(t, path, &ask)
	compareValues(t, answerTiny(t, ask, "-together", "6", "-blocks", "5").Values, values)
}

func TestBreakRule1IsSaidInTheRun(t *testing.T) {
	ask := sharingAsk(t)
	alone := answerTiny(t, ask)
	for _, more := range [][]string{
		{"-break-rule-1"}, {"-break-rule-1", "-together", "8", "-blocks", "32"},
	} {
		run := answerTiny(t, ask, more...)
		if run.Broken != "rule 1" {
			t.Errorf("%v: broken is %q", more, run.Broken)
		}
		judged(t, ask, run)
		// The switch reached the engine: together, some bits are others.
		differ := slices.ContainsFunc(run.Answers, func(a report.Answer) bool {
			return !slices.ContainsFunc(alone.Answers, func(w report.Answer) bool {
				return slices.Equal(a.Fingerprints, w.Fingerprints)
			})
		})
		if run.Together != 0 && !differ {
			t.Errorf("%v: every fingerprint is that of alone", more)
		}
	}
}

// The clock goes on while the line is empty, and each such turn is an empty step.
func TestLateArrivals(t *testing.T) {
	ask := sharingAsk(t)
	alone := answerTiny(t, ask)
	ask.Arrives = []int{2, 2, 90, 0, 91, 200, 200, 5}
	run := answerTiny(t, ask, "-together", "4", "-blocks", "16")
	sameAnswers(t, run, alone)
	judged(t, ask, run)
	empty := 0
	for _, step := range run.Steps {
		if len(step) == 0 {
			empty++
		}
	}
	if empty == 0 || run.Counted.Steps != len(run.Steps)-empty || len(run.Steps) <= 200 {
		t.Errorf("%d steps, %d of them empty, counted %d", len(run.Steps), empty, run.Counted.Steps)
	}
	if len(run.Steps[0]) != 1 || run.Steps[0][0][0] != 4 {
		t.Errorf("step 0 is %v, want only question 4", run.Steps[0])
	}
	// Alone, arrivals are not used: no empty step, and in the order of the file.
	late := answerTiny(t, ask)
	judged(t, ask, late)
	if !reflect.DeepEqual(late.Steps, alone.Steps) {
		t.Error("alone, the arrivals changed the steps")
	}
}

// Questions finish out of order. Each line names its question and counts how
// many are done.
func TestProgressTogether(t *testing.T) {
	ask := writeAsk(t, report.Ask{Length: 4, Questions: [][]int{make([]int, 40), {1}, {2, 3}}})
	out := filepath.Join(t.TempDir(), "run.json")
	code, _, stderr := engineRun(t, "-model", tiny+"model.safetensors", "-sizes", "tiny", "-ask", ask,
		"-out", out, "-together", "3", "-blocks", "9")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}
	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	for i, start := range []string{
		"question 2 of 3: 1 tokens read, 4 written,", "question 3 of 3: 2 tokens read, 4 written,",
		"question 1 of 3: 40 tokens read, 4 written,",
	} {
		done := fmt.Sprintf(" s, %d of 3 done", i+1)
		if len(lines) != 3 || !strings.HasPrefix(lines[i], start) || !strings.HasSuffix(lines[i], done) {
			t.Fatalf("line %d: want %q ... %q, got:\n%s", i+1, start, done, stderr)
		}
	}
}

// Refused before the model is read, though the question would join the line only
// after many steps.
func TestNeverFits(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run.json")
	ask := writeAsk(t, report.Ask{Length: 2, Questions: [][]int{{1}, make([]int, 48)}, Arrives: []int{0, 50}})
	refused(t, []string{"-model", "no-such-model", "-sizes", "tiny", "-ask", ask, "-out", out,
		"-together", "2", "-blocks", "3"}, out,
		ask+": questions[1] (question 2): it needs 4 blocks of 16 positions, -blocks is 3")
}

func TestRefusedArrivals(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run.json")
	for _, c := range []struct {
		arrives []int
		said    string
	}{
		{[]int{0}, "arrives: 1 entries, want one for each of 2 questions"},
		{[]int{0, 1, 2}, "arrives: 3 entries"},
		{[]int{0, -1}, "arrives[1] (question 2): step -1"},
		{[]int{mostArrives + 1, 0}, "arrives[0] (question 1): step 1000001"},
	} {
		ask := writeAsk(t, report.Ask{Length: 2, Questions: [][]int{{1}, {2}}, Arrives: c.arrives})
		refused(t, []string{"-model", "no-such-model", "-sizes", "tiny", "-ask", ask, "-out", out},
			out, ask+": "+c.said)
	}
}
