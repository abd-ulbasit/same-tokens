package main

import (
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// The judge wants every number of lines and every question at both
// temperatures, and each engine with one of each in every round.
func TestPlanOfTheRounds(t *testing.T) {
	const length = 180
	for _, c := range []struct{ kills, questions, cuts int }{
		{4, 6, 4}, {20, 6, 20}, {100, 6, 100}, {179, 6, 179}, {200, 6, 179}, {100, 16, 100},
	} {
		var cuts []int
		handed := [2]map[int]bool{{}, {}} // by temperature, the questions of the victims
		for k := range c.kills {
			p := planned(k, c.questions, length-1)
			if p.victim != k%2 {
				t.Fatalf("round %d kills engine %d, want them in turns", k+1, p.victim)
			}
			if p.cut < 1 || p.cut > length-1 {
				t.Fatalf("round %d cuts at %d, want 1 to %d", k+1, p.cut, length-1)
			}
			cuts = append(cuts, p.cut)
			// The router gives its answers to the two engines in turns.
			for slot := range 2 {
				one, other := p.asks[slot], p.asks[slot+2]
				if got := []float64{one.temperature, other.temperature}; !slices.Contains(got, 0) || !slices.Contains(got, verdict.Chance) {
					t.Fatalf("round %d, engine %d is asked at %v, want 0 and %v", k+1, slot, got, verdict.Chance)
				}
			}
			for _, a := range []ask{p.asks[p.victim], p.asks[p.victim+2]} {
				warmth := 0
				if a.temperature != 0 {
					warmth = 1
				}
				handed[warmth][a.question] = true
			}
			for _, a := range p.asks {
				if a.question < 1 || a.question > c.questions {
					t.Fatalf("round %d asks question %d of %d", k+1, a.question, c.questions)
				}
			}
		}
		slices.Sort(cuts)
		if got := len(slices.Compact(cuts)); got != c.cuts {
			t.Errorf("%d kills: %d different cuts, want %d", c.kills, got, c.cuts)
		}
		// Each round hands over one question at each temperature.
		want := min(c.kills, c.questions)
		for warmth, seen := range handed {
			if len(seen) != want {
				t.Errorf("%d kills: %d questions handed over at temperature %d of 2, want %d", c.kills, len(seen), warmth+1, want)
			}
		}
	}
}

// The numbers themselves, so that a change of the plan is seen.
func TestPlanByHand(t *testing.T) {
	var cuts []int
	for k := range 6 {
		cuts = append(cuts, planned(k, 6, 179).cut)
	}
	if want := []int{1, 38, 75, 112, 149, 7}; !slices.Equal(cuts, want) {
		t.Errorf("cuts %v, want %v", cuts, want)
	}
	// 20 kills reach from the first tokens to the last, not only the first 20.
	var far int
	for k := range 20 {
		far = max(far, planned(k, 6, 179).cut)
	}
	if far < 160 {
		t.Errorf("20 kills cut no later than %d of 180", far)
	}
}
