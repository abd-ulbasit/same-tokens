package fake

import (
	"slices"
	"testing"
)

func TestNextDependsOnEveryToken(t *testing.T) {
	base := []int{5, 900, 3, 3, 41000, 7, 12, 0, 49151, 8}
	want := next(base)
	change := map[string][]int{
		"one lost":   slices.Delete(slices.Clone(base), 0, 1),
		"one double": slices.Insert(slices.Clone(base), 2, 3),
		"two turned": {900, 5, 3, 3, 41000, 7, 12, 0, 49151, 8},
	}
	for i := range base {
		c := slices.Clone(base)
		c[i] = (c[i] + 1) % vocabulary
		change["changed "+string(rune('a'+i))] = c
	}
	for name, other := range change {
		if next(other) == want {
			t.Errorf("%s: the next token is still %d", name, want)
		}
	}
	for i := range 3000 {
		if n := next([]int{i}); n < 0 || n >= vocabulary {
			t.Fatalf("token %d is outside the vocabulary", n)
		}
	}
}
