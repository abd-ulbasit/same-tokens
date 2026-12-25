package schedule

// The numbers in the blocks of a random round, compared bit for bit.

import (
	"math"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/answer"
	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

// lone is a question asked alone, with the block that holds all it stored.
type lone struct {
	answered
	block *memory.Block
}

// aloneKept does what alone does, and keeps the block.
func aloneKept(t *testing.T, m *engine.Model, q Request) (out lone) {
	t.Helper()
	question, length := q.Question, q.Length
	known := slices.Clone(question)
	p, held := pool(len(question)+length, 1), &memory.Holder{}
	p.Take(held, p.Next(), nil)
	for position := range len(question) + length - 1 {
		scores, err := m.Step([]engine.Row{{Token: known[position], Position: position,
			Blocks: held.Blocks, WantScores: position == len(known)-1}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if scores[0] != nil {
			known = append(known, answer.Choose(scores[0], q.Temperature, q.Seed, len(known)))
			out.tokens = append(out.tokens, known[len(known)-1])
			out.fingerprints = append(out.fingerprints, answer.Fingerprint(scores[0]))
		}
	}
	out.block = held.Blocks[0]
	return out
}

// compareWithAlone: every position a request has read holds in its blocks what
// it holds alone, also in a block that is not full yet and in a shared one.
func (w *watcher) compareWithAlone() {
	size := w.round.positions
	for _, r := range w.line.line {
		want := w.round.alone[r.ID-1].block
		for position := range r.next {
			if !slices.Equal(bitsAt(r.held.Blocks[position/size], position), bitsAt(want, position)) {
				w.t.Fatalf("%s: question %d: position %d does not hold the numbers of alone", w.where, r.ID, position)
			}
		}
	}
}

// bitsAt gives the bits of the keys and values of one position in all layers.
func bitsAt(b *memory.Block, position int) []uint32 {
	var out []uint32
	for layer := range engine.Tiny.Layers {
		keys, values := b.At(layer, position)
		for _, numbers := range [][]float32{keys, values} {
			for _, v := range numbers {
				out = append(out, math.Float32bits(v))
			}
		}
	}
	return out
}

// compareBlocks holds every finished block that somebody holds against the copy
// made after the step that filled it, bit for bit.
func (w *watcher) compareBlocks() {
	for _, r := range w.line.line {
		for _, block := range r.held.Blocks {
			if block.Filling() {
				continue
			}
			now := bitsOf(block)
			if was, ok := w.filled[block]; ok && !slices.Equal(was, now) {
				w.t.Fatalf("%s: question %d holds a finished block whose numbers have changed", w.where, r.ID)
			}
			w.filled[block] = now
		}
	}
}

func bitsOf(b *memory.Block) []uint32 {
	var out []uint32
	for position := range b.Positions() {
		out = append(out, bitsAt(b, position)...)
	}
	return out
}
