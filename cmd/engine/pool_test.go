package main

import (
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
)

// The positions read are the question and all but the last token of the answer.
func TestPoolForAQuestion(t *testing.T) {
	for _, c := range []struct{ question, length, blocks int }{
		{1, 1, 1}, {1, 16, 1}, {2, 16, 2}, {16, 1, 1}, {17, 1, 2}, {80, 64, 9},
	} {
		p := newPool(engine.Tiny, blocksFor(make([]int, c.question), c.length))
		if p.Blocks() != c.blocks || p.Positions() != blockPositions {
			t.Errorf("a question of %d, length %d: %d blocks of %d, want %d of %d",
				c.question, c.length, p.Blocks(), p.Positions(), c.blocks, blockPositions)
		}
	}
}
