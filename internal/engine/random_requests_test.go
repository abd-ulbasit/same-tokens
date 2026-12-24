// This file makes the requests of the random groups (random_test.go) and takes
// each one alone, which is what a group is compared with. If it were wrong, the
// groups would hold nothing that a mistake could show on, or the comparison would
// share the mistake.
package engine_test

import (
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/answer"
	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

func pool(positions, limit int) *memory.Pool {
	s := engine.Tiny
	return &memory.Pool{Layers: s.Layers, Width: s.Keys * s.HeadWidth, Positions: positions, Limit: limit}
}

// tokens makes the tokens of request n. Every second request is an earlier one
// with one of its first five tokens changed. Random tokens alone seldom put two
// rows with the same token, position and token before into one step, so a mistake
// that carries something from one such row to the other would pass.
func (g *group) tokens(n int) []int {
	vocabulary := engine.Tiny.Vocabulary
	if n%2 == 1 {
		tokens := slices.Clone(g.requests[g.rng.IntN(n)].tokens)
		at := g.rng.IntN(5)
		tokens[at] = (tokens[at] + 1 + g.rng.IntN(vocabulary-1)) % vocabulary
		return tokens
	}
	tokens := make([]int, 5+g.rng.IntN(40))
	for i := range tokens {
		tokens[i] = g.rng.IntN(vocabulary)
	}
	return tokens
}

// alone takes one request through the model by itself: one row in a step, one
// thread, its own pool. It gives the fingerprint of the scores at each position.
// The model is loaded anew, so that nothing a Model may keep from the group, or
// from another request, can reach what the group is compared with.
func alone(t *testing.T, file []byte, tokens []int) []string {
	m, err := engine.Load(file, engine.Tiny)
	if err != nil {
		t.Fatal(err)
	}
	p := pool(16, (len(tokens)+15)/16)
	var blocks []*memory.Block
	out := make([]string, len(tokens))
	for position, token := range tokens {
		if position%16 == 0 {
			blocks = append(blocks, p.Take())
		}
		scores, err := m.Step([]engine.Row{{Token: token, Position: position, Blocks: blocks, WantScores: true}}, 1)
		if err != nil {
			t.Fatalf("alone, position %d of %v: %v", position, tokens, err)
		}
		out[position] = answer.Fingerprint(scores[0])
	}
	return out
}
