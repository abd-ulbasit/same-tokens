package verdict

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// two gives a kept run and one like it: 2 answers of 3 tokens, 76 lines of layer values.
func two(t *testing.T) (kept, run report.Run) {
	want := example(t)
	return honest(want, 1, 7), honest(want, 4, 3)
}

func TestProcessorsCounts(t *testing.T) {
	const other = "ffffffffffffffff"
	for _, c := range []struct {
		name  string
		spoil func(*report.Run)
		want  Differ
		token string
	}{
		{"the same", func(*report.Run) {}, Differ{0, 2, 0, 6}, ""},
		{"one fingerprint", func(r *report.Run) { r.Answers[1].Fingerprints[2] = other }, Differ{0, 2, 1, 6},
			"question 2, token 3: the fingerprint is ffffffffffffffff, the kept one "},
		{"each fingerprint counts", func(r *report.Run) {
			r.Answers[0].Fingerprints[0], r.Answers[0].Fingerprints[1], r.Answers[1].Fingerprints[0] = other, other, other
		}, Differ{0, 2, 3, 6}, "question 1, token 1: the fingerprint is ffff"},
		{"one token", func(r *report.Run) { r.Answers[1].Tokens[2]++ }, Differ{1, 2, 0, 6}, "question 2, token 3: the token is 7, the kept one 6"},
		{"an answer counts once", func(r *report.Run) { r.Answers[0].Tokens[0]++; r.Answers[0].Tokens[1]++ }, Differ{1, 2, 0, 6}, "question 1, token 1: the token is 8, the kept one 7"},
		{"both answers", func(r *report.Run) { r.Answers[0].Tokens[0]++; r.Answers[1].Tokens[0]++ }, Differ{2, 2, 0, 6}, "question 1, token 1: the token is 8, "},
		{"a fingerprint before a token", func(r *report.Run) { r.Answers[0].Fingerprints[1] = other; r.Answers[0].Tokens[2]++ }, Differ{1, 2, 1, 6},
			"question 1, token 2: the fingerprint is ffff"},
		{"at one place the token is named", func(r *report.Run) { r.Answers[0].Fingerprints[1] = other; r.Answers[0].Tokens[1]++ }, Differ{1, 2, 1, 6},
			"question 1, token 2: the token is 9, the kept one 8"},
	} {
		kept, run := two(t)
		c.spoil(&run)
		got, err := Processors(kept, run)
		if err != nil || got.Layer != "" || got.Lines != 76 || got.Differ != c.want ||
			!strings.HasPrefix(got.Token, c.token) || (c.token == "") != (got.Token == "") {
			t.Errorf("%s: %+v, %v, want %+v, %q", c.name, got, err, c.want, c.token)
		}
	}
}

func TestProcessorsNamesTheFirstLayerValue(t *testing.T) {
	for _, c := range []struct {
		name, want string
		spoil      func(*report.Run)
	}{
		{"one bit", "question 1, position 0, layer 0, query: number 1 is -0.25 and -0.25000003",
			func(r *report.Run) { r.Values[2].Numbers[1] = oneBit(-0.25) }},
		{"the first of two", "question 1, position 0, layer 0, query: number 0 is 0.5 and 0.50000006", func(r *report.Run) {
			r.Values[2].Numbers[0], r.Values[3].Numbers[0] = oneBit(0.5), oneBit(0.5)
		}},
		{"the last line", "question 2, position 4, layer -1, scores: number 9 is",
			func(r *report.Run) { r.Values[75].Numbers[9] = oneBit(r.Values[75].Numbers[9]) }},
		{"the largest", "question 1, position 0, layer -1, embed: largest is 0.5 and 0.50000006",
			func(r *report.Run) { r.Values[0].Largest = oneBit(0.5) }},
		{"the sign of zero", "question 1, position 0, layer -1, embed: number 1 is 0 and -0",
			func(r *report.Run) { r.Values[0].Numbers[1] = float32(math.Copysign(0, -1)) }},
	} {
		kept, run := two(t)
		kept.Values[0].Numbers[1], run.Values[0].Numbers[1] = 0, 0
		c.spoil(&run)
		got, err := Processors(kept, run)
		if err != nil || got.Differ != (Differ{0, 2, 0, 6}) || got.Lines != 76 || got.Token != "" {
			t.Errorf("%s: %+v, %v", c.name, got, err)
		}
		says(t, c.name, errorOf(got.Layer), c.want)
	}
}

// errorOf lets says look at a name: an empty one is no error, which says refuses.
func errorOf(text string) error {
	if text == "" {
		return nil
	}
	return errors.New(text)
}

// The kept file of the real model has no layer values: there is nothing to name.
func TestProcessorsWithoutLayerValues(t *testing.T) {
	for _, without := range []int{0, 1} {
		kept, run := two(t)
		run.Values[0].Numbers[0] = 0
		[]*report.Run{&kept, &run}[without].Values = nil
		got, err := Processors(kept, run)
		if err != nil || got != (Compared{Differ: Differ{0, 2, 0, 6}}) {
			t.Errorf("without in %d: %+v, %v", without, got, err)
		}
	}
}

func refusedRun(t *testing.T, name string, kept, run report.Run, want ...string) {
	t.Helper()
	got, err := Processors(kept, run)
	says(t, name, err, want...)
	if got != (Compared{}) {
		t.Errorf("%s: refused, and still %+v", name, got)
	}
}

// A difference that rule 1 or company made is none between processors.
func TestProcessorsRefusesAnotherKindOfRun(t *testing.T) {
	kept, run := two(t)
	run.Broken = "rule 1"
	refusedRun(t, "broken", kept, run, "this run: it says broken \"rule 1\"")
	kept, run = two(t)
	kept.Together = 8
	refusedRun(t, "together", kept, run, "the kept run: it says", "8 requests together")
}

// Each spoils one of the two runs; the refusal says which of them.
func TestProcessorsRefusesAHole(t *testing.T) {
	for _, c := range []struct {
		name, want string
		spoil      func(*report.Answer)
	}{
		{"a token missing", "2 tokens and 3 fingerprints, want 3 of each", func(a *report.Answer) { a.Tokens = a.Tokens[:2] }},
		{"a token too many", "4 tokens and 3 fingerprints", func(a *report.Answer) { a.Tokens = append(a.Tokens, 1) }},
		{"a fingerprint missing", "3 tokens and 2 fingerprints", func(a *report.Answer) { a.Fingerprints = a.Fingerprints[:2] }},
		{"a fingerprint too many", "3 tokens and 4 fingerprints", func(a *report.Answer) { a.Fingerprints = append(a.Fingerprints, a.Fingerprints[0]) }},
		{"an empty fingerprint", `fingerprint 2 is "", not 16 hex digits`, func(a *report.Answer) { a.Fingerprints[1] = "" }},
	} {
		for i, which := range []string{"the kept run: ", "this run: "} {
			kept, run := two(t)
			c.spoil(&[]report.Run{kept, run}[i].Answers[1])
			refusedRun(t, c.name, kept, run, which+"question 2: ", c.want)
		}
	}
}

func TestProcessorsRefuses(t *testing.T) {
	for _, c := range []struct {
		name, want string
		spoil      func(kept, run *report.Run)
	}{
		{"another model", `the kept run is of the model "0123`, func(_, r *report.Run) { r.SHA256 = "abc" }},
		{"an empty kept run", "the kept run holds no answers", func(k, r *report.Run) { k.Answers, r.Answers = nil, nil }},
		{"no tokens at all", "the kept run: question 1: 0 tokens and 0 fingerprints", func(k, r *report.Run) {
			k.Answers, r.Answers = []report.Answer{{}}, []report.Answer{{}}
		}},
		{"an answer less", "1 answers, the kept run has 2", func(_, r *report.Run) { r.Answers = r.Answers[:1] }},
		{"an answer more", "3 answers, the kept run has 2", func(_, r *report.Run) { r.Answers = append(r.Answers, r.Answers[0]) }},
		{"a line less", "75 lines of layer values, the kept run has 76", func(_, r *report.Run) { r.Values = r.Values[:75] }},
		{"one line more", "77 lines of layer values, the kept run has 76", func(_, r *report.Run) { r.Values = append(r.Values, r.Values[0]) }},
		{"another line", "layer values line 3: ", func(_, r *report.Run) { r.Values[2].Layer = 1 }},
		{"another every", "layer values line 3: ", func(_, r *report.Run) { r.Values[2].Every = 2 }},
		{"a shorter row", "layer values line 3: ", func(_, r *report.Run) { r.Values[2].Numbers = r.Values[2].Numbers[:1] }},
		{"a wrong line after other bits", "layer values line 76: ", func(_, r *report.Run) {
			r.Values[0].Numbers[0], r.Values[75].Position = 0, 9
		}},
	} {
		kept, run := two(t)
		c.spoil(&kept, &run)
		refusedRun(t, c.name, kept, run, c.want)
	}
}
