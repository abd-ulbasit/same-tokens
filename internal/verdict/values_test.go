package verdict

import (
	"math"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// row is one line of the reference: every third of 7 numbers, largest 0.5.
func row() (want, got []report.Values) {
	line := report.Values{Question: 1, Position: 4, Part: "key", Layer: 2}
	w, g := line, line
	w.Every, w.Largest, w.Numbers = 3, 0.5, []float32{0.5, -0.25, 0}
	g.Every, g.Largest, g.Numbers = 1, 0.5, []float32{0.5, 0.1, 0.1, -0.25, 0.1, 0.1, 0}
	return []report.Values{w}, []report.Values{g}
}

func TestValuesPasses(t *testing.T) {
	want, got := row()
	if err := Values(want, got, 0.000005); err != nil {
		t.Error(err)
	}
}

// With 2^-18 as the limit, "exactly at the limit" is a float32.
func TestValuesAtTheLimit(t *testing.T) {
	const limit = 1.0 / (1 << 18)
	for _, direction := range []float32{1, -1} {
		want, got := row()
		at := -0.25 + direction*0.5*limit
		got[0].Numbers[3] = at
		if err := Values(want, got, limit); err != nil {
			t.Errorf("at the limit: %v", err)
		}
		got[0].Numbers[3] = math.Nextafter32(at, direction)
		says(t, "just over", Values(want, got, limit), "question 1, position 4, layer 2, key: number 3: got -0.2", "want -0.25", "of the row's largest, limit 3.8146")
	}
}

func TestValuesRefuses(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	for _, c := range []struct {
		name, want string
		spoil      func(w, g *report.Values)
	}{
		{"off", "number 6: got 0.00999999978, want 0: off by 0.02", func(_, g *report.Values) { g.Numbers[6] = 0.01 }},
		{"not a number, kept", "number 0 is NaN", func(_, g *report.Values) { g.Numbers[0] = nan }},
		{"not a number, not kept", "number 1 is NaN", func(_, g *report.Values) { g.Numbers[1] = nan }},
		{"infinite", "number 2 is +Inf", func(_, g *report.Values) { g.Numbers[2] = inf }},
		{"minus infinite", "number 2 is -Inf", func(_, g *report.Values) { g.Numbers[2] = -inf }},
		{"not a number in the reference", "number 3: got -0.25, want NaN", func(w, _ *report.Values) { w.Numbers[1] = nan }},
		{"largest 0 in the reference", "its largest is 0: nothing to measure", func(w, _ *report.Values) { w.Largest = 0 }},
		{"every 0 in the reference", "keeps every 0", func(w, _ *report.Values) { w.Every = 0 }},
		{"largest not its own", "largest is 0.400000006, but the largest of its numbers is 0.5", func(_, g *report.Values) { g.Largest = 0.4 }},
		{"largest 0", "largest is 0, but", func(_, g *report.Values) { g.Largest = 0 }},
		{"largest not a number", "largest is NaN", func(_, g *report.Values) { g.Largest = nan }},
		{"a large number that the reference did not keep", "largest: got 9, want 0.5", func(_, g *report.Values) { g.Numbers[1], g.Largest = -9, 9 }},
		{"not every number", "7 numbers, every 2; want all", func(_, g *report.Values) { g.Every = 2 }},
		{"too few numbers", "6 numbers, every 1; want all of them, of which the reference keeps 3, every 3", func(_, g *report.Values) { g.Numbers = g.Numbers[:6] }},
		{"too many numbers", "10 numbers", func(_, g *report.Values) { g.Numbers = append(g.Numbers, 0, 0, 0) }},
		{"another question", "the line is missing or out of place, found question 2", func(_, g *report.Values) { g.Question = 2 }},
		{"another position", "found question 1, position 5", func(_, g *report.Values) { g.Position = 5 }},
		{"another layer", "layer 3, key", func(_, g *report.Values) { g.Layer = 3 }},
		{"another part", "layer 2, value", func(_, g *report.Values) { g.Part = "value" }},
	} {
		want, got := row()
		c.spoil(&want[0], &got[0])
		says(t, c.name, Values(want, got, 0.000005), "question 1, position 4, layer 2, key: ", c.want)
	}
}

func TestValuesCountsLines(t *testing.T) {
	want := example(t)
	got := honest(want, 1, 1).Values
	says(t, "no reference", Values(nil, nil, 1), "holds no layer values")
	says(t, "last line missing", Values(want.Values, got[:75], 1), "question 2, position 4, layer -1, scores: the line is missing")
	says(t, "no lines", Values(want.Values, nil, 1), "question 1, position 0, layer -1, embed: the line is missing")
	says(t, "one too many", Values(want.Values, append(got, got[0]), 1), "an extra line after the last: question 1, position 0")
	middle := append(append([]report.Values{}, got[:2]...), got[3:]...)
	says(t, "a line missing inside", Values(want.Values, middle, 1), "layer 0, query: the line is missing or out of place, found question 1, position 0, layer 0, key")
}

// Where a person starts to look: the first in the order the engine makes them.
func TestValuesNamesTheFirst(t *testing.T) {
	want := example(t)
	got := honest(want, 1, 1).Values
	got[40].Numbers[1], got[21].Numbers[1], got[21].Numbers[0] = 1, 1, 1
	says(t, "two off", Values(want.Values, got, want.Tolerance), "question 1, position 2, layer 0, query: number 0:")
}

// In 32 bits the first difference would be exactly 1 and pass, and the second
// quotient would be rounded up and fail.
func TestValuesAreMeasuredIn64Bits(t *testing.T) {
	says(t, "just over", near(-1, 0x1p-30, 1, 1), "off by 1 of")
	if err := near(0, 1, 3, 1.0/3); err != nil {
		t.Errorf("at the limit: %v", err)
	}
}
