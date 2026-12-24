// Package memory hands out the blocks that hold keys and values: what a request
// keeps of the tokens it has read. It exists so that one place owns how large a
// block is, how many there may be, and where each number lies in it. If it were
// wrong, one position could read what was written for another, or what an earlier
// request left behind, and the answer would still look like an answer.
//
// A pool and its blocks are used by one goroutine at a time. Nothing here locks.
package memory

import (
	"fmt"
	"math"
)

// Pool owns the size of the blocks and how many there may be. The four numbers
// are set before the first Take and then left alone.
type Pool struct {
	Layers, Width, Positions int // Width: numbers per position, 3*64. Positions: per block, 16
	Limit                    int // most blocks out at once

	out  int
	free []*Block // given back, to be used again
}

// Block holds the keys and values of Positions positions, in every layer.
type Block struct {
	pool                     *Pool
	out                      bool // taken and not yet given back
	layers, width, positions int
	// Layer after layer, position after position: width keys, then width values.
	numbers []float32
}

// Take gives a block in which every number is NaN, or nil when Limit blocks are
// out. NaN, because numbers left from before can make a wrong engine right by
// luck: reading what was never written must spoil the scores.
func (p *Pool) Take() *Block {
	if p.out >= p.Limit {
		return nil
	}
	p.out++
	var b *Block
	if last := len(p.free) - 1; last >= 0 {
		b, p.free = p.free[last], p.free[:last]
	} else {
		b = &Block{
			pool: p, layers: p.Layers, width: p.Width, positions: p.Positions,
			numbers: make([]float32, p.Layers*p.Positions*2*p.Width),
		}
	}
	b.out = true
	// Also after Give has done it: somebody may have written to the block since.
	b.spoil()
	return b
}

// Give puts b back on the free list. It panics if b is not a block that this pool
// has out, because only a mistake in our own code does that.
func (p *Pool) Give(b *Block) {
	switch {
	case b == nil:
		panic("memory: Give was given a nil block")
	case b.pool != p:
		panic("memory: Give was given a block from another pool")
	case !b.out:
		panic("memory: the same block was given back twice")
	}
	b.out = false
	// Here too, so that who still reads the block gets NaN from now on, not
	// numbers that look right until the next Take.
	b.spoil()
	p.out--
	p.free = append(p.free, b)
}

func (b *Block) spoil() {
	nan := float32(math.NaN())
	for i := range b.numbers {
		b.numbers[i] = nan
	}
}

// Positions is the number of positions the block holds.
func (b *Block) Positions() int { return b.positions }

// At gives the keys and values of one position in one layer. position counts from
// the start of the question. The block does not know which part of the question it
// holds, so two positions that are Positions() apart get the same place.
func (b *Block) At(layer, position int) (keys, values []float32) {
	// Checked here: a wrong layer or position can still land inside numbers.
	if layer < 0 || layer >= b.layers || position < 0 {
		panic(fmt.Sprintf("memory: no layer %d, position %d in a block of %d layers", layer, position, b.layers))
	}
	start := (layer*b.positions + position%b.positions) * 2 * b.width
	middle, end := start+b.width, start+2*b.width
	// The third index keeps append from writing into the neighbour's numbers.
	return b.numbers[start:middle:middle], b.numbers[middle:end:end]
}
