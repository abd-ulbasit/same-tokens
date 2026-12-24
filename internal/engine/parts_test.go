package engine

import (
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

// TestLookBackAddsInOrderOfPosition: keys of 0 give four equal shares, so each
// position adds a quarter of its value. In order ((1e8 + 1) - 1e8) + 1 is 1,
// because the first 1 is lost in 1e8. From the last position to the first it is
// 0. The layer values cannot see this: the difference is far below their limit.
func TestLookBackAddsInOrderOfPosition(t *testing.T) {
	m := &Model{sizes: Sizes{Queries: 1, Keys: 1, HeadWidth: 8}, divisor: 1}
	for _, size := range []int{1, 3, 16} {
		row := Row{Position: 3}
		pool := &memory.Pool{Layers: 1, Width: 8, Positions: size, Limit: 4}
		for len(row.Blocks)*size <= row.Position {
			row.Blocks = append(row.Blocks, pool.Take())
		}
		for position, value := range []float32{4e8, 4, -4e8, 4} {
			keys, values := row.at(0, position)
			clear(keys)
			for i := range values {
				values[i] = value
			}
		}
		summed := make([]float32, 8)
		m.lookBack(row, 0, make([]float32, 8), summed)
		if want := slices.Repeat([]float32{1}, 8); !slices.Equal(summed, want) {
			t.Errorf("blocks of %d: %v, want %v", size, summed, want)
		}
	}
}
