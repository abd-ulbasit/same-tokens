// This file looks at each multiplication of a step by itself. The fingerprints
// (break_test.go) change as soon as one of them takes the fast way, so they
// cannot tell if all of them do. If it were wrong, Model.BreakRule1 could reach
// only some of the sums, and the run file would still say the model used it.
package engine

import (
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/sums"
)

// parts keeps what one row's Watch was shown, by part and layer.
type parts map[string][]float32

func TestBreakRule1ReachesEveryMultiplication(t *testing.T) {
	m := tinyModel(t)
	m.BreakRule1 = true
	rows := question(t, Tiny, []int{5, 9, 2, 7}, 16)
	seen := make([]parts, len(rows))
	name := func(part string, layer int) string { return part + " " + string(rune('0'+layer+1)) }
	for r := range rows {
		seen[r] = parts{}
		rows[r].Watch = func(part string, layer int, numbers []float32) {
			seen[r][name(part, layer)] = slices.Clone(numbers)
		}
	}
	step(t, m, rows, 1)

	// fast gives what MultiplyFast makes of the four rows' inputs.
	fast := func(weights []float32, outputs int, in func(r int) []float32) [][]float32 {
		all, out := make([][]float32, len(rows)), make([][]float32, len(rows))
		for r := range rows {
			all[r], out[r] = in(r), make([]float32, outputs)
		}
		sums.MultiplyFast(weights, all, out, 1)
		return out
	}
	same := func(part string, layer int, want [][]float32) {
		t.Helper()
		for r := range rows {
			if !slices.Equal(bits(seen[r][name(part, layer)]), bits(want[r])) {
				t.Errorf("layer %d, %s, row %d: not the bits of the fast sum", layer, part, r)
				return
			}
		}
	}
	part := func(p string, layer int) func(int) []float32 {
		return func(r int) []float32 { return seen[r][name(p, layer)] }
	}
	heads := Tiny.Queries * Tiny.HeadWidth
	for n, l := range m.layers {
		first := part("normalize 1", n)
		same("query", n, fast(l.query, heads, first))
		same("key", n, fast(l.key, Tiny.Keys*Tiny.HeadWidth, first))
		same("value", n, fast(l.value, Tiny.Keys*Tiny.HeadWidth, first))
		same("attention", n, fast(l.out, Tiny.Width, func(r int) []float32 {
			queries, summed := slices.Clone(seen[r][name("query", n)]), make([]float32, heads)
			m.turn(queries, rows[r].Position)
			m.lookBack(rows[r], n, queries, summed)
			return summed
		}))
		second := part("normalize 2", n)
		gate, up := fast(l.gate, Tiny.Wide, second), fast(l.up, Tiny.Wide, second)
		same("think", n, fast(l.down, Tiny.Width, func(r int) []float32 {
			sums.Gate(gate[r], up[r])
			return gate[r]
		}))
	}
	same("scores", -1, fast(m.tokens, Tiny.Vocabulary, part("normalize 3", -1)))
}
