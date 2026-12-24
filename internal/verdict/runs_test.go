package verdict

import (
	"math"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

func TestRunsPasses(t *testing.T) {
	want := example(t)
	if err := Runs(want, honest(want, 1, 7), honest(want, 4, 3)); err != nil {
		t.Error(err)
	}
}

// The limit Runs uses is the reference's 0.000005, of the row's largest, 0.5.
func TestRunsUsesTheReferencesTolerance(t *testing.T) {
	want := example(t)
	spoil := func(r *report.Run, off float32) { r.Values[0].Numbers[1] += off * 0.5 }
	both := []report.Run{honest(want, 1, 7), honest(want, 4, 3)}
	spoil(&both[0], 0.0000049)
	spoil(&both[1], 0.0000049)
	if err := Runs(want, both[0], both[1]); err != nil {
		t.Errorf("just inside: %v", err)
	}
	for i, which := range []string{"first run: ", "second run: "} {
		runs := []report.Run{honest(want, 1, 7), honest(want, 4, 3)}
		spoil(&runs[i], 0.0000051)
		says(t, "just outside", Runs(want, runs[0], runs[1]), which+"layer values: question 1, position 0, layer -1, embed: number 1", "limit 5e-06")
	}
}

// Each spoils one run; the verdict must name that run, whichever it is.
func TestRunsRefusesOneRun(t *testing.T) {
	want := example(t)
	for _, c := range []struct {
		name, want string
		spoil      func(*report.Run)
	}{
		{"another model", `it loaded the model "abc", the reference is of "0123`, func(r *report.Run) { r.SHA256 = "abc" }},
		{"no threads", "0 threads, a largest step", func(r *report.Run) { r.Threads = 0 }},
		{"no step", "a largest step of 0", func(r *report.Run) { r.LargestStep = 0 }},
		{"negative load", "a load of -1 cannot be", func(r *report.Run) { r.Load = -1 }},
		{"load not a number", "a load of NaN", func(r *report.Run) { r.Load = math.NaN() }},
		{"a missing answer", "1 answers, want 2", func(r *report.Run) { r.Answers = r.Answers[:1] }},
		{"an answer too many", "3 answers, want 2", func(r *report.Run) { r.Answers = append(r.Answers, r.Answers[0]) }},
		{"one wrong token", "question 2: token 3 is 5, want 6", func(r *report.Run) { r.Answers[1].Tokens[2] = 5 }},
		{"a negative token", "question 1: token 1 is -7, want 7", func(r *report.Run) { r.Answers[0].Tokens[0] = -7 }},
		{"a token missing", "question 1: 2 tokens and 3 fingerprints, want 3 of each", func(r *report.Run) { r.Answers[0].Tokens = r.Answers[0].Tokens[:2] }},
		{"a fingerprint missing", "question 2: 3 tokens and 2 fingerprints", func(r *report.Run) { r.Answers[1].Fingerprints = r.Answers[1].Fingerprints[:2] }},
		{"an empty fingerprint", `question 1: fingerprint 2 is "", not 16 hex digits`, func(r *report.Run) { r.Answers[0].Fingerprints[1] = "" }},
		{"first 0", "first token after 0 seconds", func(r *report.Run) { r.Answers[0].First = 0 }},
		{"last before first", "after 0.5 seconds and last after 0.25 cannot be", func(r *report.Run) { r.Answers[0].Last = 0.25 }},
		{"first not a number", "after NaN", func(r *report.Run) { r.Answers[0].First = math.NaN() }},
		{"last not a number", "last after NaN", func(r *report.Run) { r.Answers[0].Last = math.NaN() }},
		{"a layer value off", "layer values: question 1, position 0, layer -1, embed: number 1", func(r *report.Run) { r.Values[0].Numbers[1] = 0 }},
		{"a missing line", "layer values: question 2, position 4, layer -1, scores: the line is missing", func(r *report.Run) { r.Values = r.Values[:75] }},
	} {
		for i, which := range []string{"first run: ", "second run: "} {
			runs := []report.Run{honest(want, 1, 7), honest(want, 4, 3)}
			c.spoil(&runs[i])
			err := Runs(want, runs[0], runs[1])
			says(t, c.name, err, which, c.want)
			if err != nil && strings.Contains(err.Error(), []string{"second run: ", "first run: "}[i]) {
				t.Errorf("%s: blames the other run: %v", c.name, err)
			}
		}
	}
}

// One wrong answer is enough to say which run is wrong.
func TestRunsNamesTheFirstWrongAnswer(t *testing.T) {
	want := example(t)
	run := honest(want, 1, 7)
	run.Answers[0].First, run.Answers[1].First = 0, 0
	err := Runs(want, run, honest(want, 4, 3))
	says(t, "two wrong answers", err, "question 1: first token after 0")
	if err != nil && strings.Contains(err.Error(), "question 2") {
		t.Errorf("goes on after the first: %v", err)
	}
}

// One token, a time equal to another: still honest.
func TestRunsAcceptsTheEdges(t *testing.T) {
	want := example(t)
	a, b := honest(want, 1, 1), honest(want, 2, 2)
	a.Answers[0].Last = a.Answers[0].First
	if err := Runs(want, a, b); err != nil {
		t.Error(err)
	}
}

// One run copied, with only the two counts renamed, is not two runs.
func TestRunsRefusesACopiedRun(t *testing.T) {
	want := example(t)
	first, copied := honest(want, 1, 7), honest(want, 4, 3)
	for i := range copied.Answers {
		copied.Answers[i].First, copied.Answers[i].Last = first.Answers[i].First, first.Answers[i].Last
	}
	says(t, "copied", Runs(want, first, copied), "every answer took the same time to the last bit in both runs")
	// One time that differs, first or last, of any answer, is a run of its own.
	for _, spoil := range []func(a *report.Answer){
		func(a *report.Answer) { a.First = 0.25 },
		func(a *report.Answer) { a.Last = 3 },
	} {
		other := honest(want, 4, 3)
		for i := range other.Answers {
			other.Answers[i].First, other.Answers[i].Last = first.Answers[i].First, first.Answers[i].Last
		}
		spoil(&other.Answers[1])
		if err := Runs(want, first, other); err != nil {
			t.Error(err)
		}
	}
}

func TestRunsRefusesTheTwo(t *testing.T) {
	want := example(t)
	says(t, "the same step", Runs(want, honest(want, 1, 7), honest(want, 4, 7)), "both runs had a largest step of 7, they must differ")
	says(t, "the same threads", Runs(want, honest(want, 4, 7), honest(want, 4, 3)), "both runs had 4 threads at most, they must differ")
	says(t, "one run twice", Runs(want, honest(want, 1, 7), honest(want, 1, 7)), "largest step", "threads")
	other := honest(want, 4, 3)
	other.Answers[1].Fingerprints[1] = "ffffffffffffffff"
	says(t, "fingerprints", Runs(want, honest(want, 1, 7), other),
		"question 2, token 2: the fingerprints of the two runs differ, 0000000000000001 and ffffffffffffffff")
	short := honest(want, 4, 3)
	short.Answers, short.Answers[0].Fingerprints = short.Answers[:1], short.Answers[0].Fingerprints[:1]
	says(t, "a shorter second run", Runs(want, honest(want, 1, 7), short), "second run: 1 answers")
	says(t, "a shorter first run", Runs(want, short, honest(want, 1, 7)), "first run: 1 answers")
	says(t, "no reference", Runs(Reference{}, report.Run{}, report.Run{}), "the reference holds no questions")
}
