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
	Layers, Width, Positions int // Width: keys per position, and as many values: 3*64. Positions: per block, 16
	Limit                    int // most blocks out at once

	out  int
	free [][]float32 // numbers of blocks given back, to be used again
}

// Block holds the keys and values of Positions positions, in every layer. It is
// dead once given back: the next Take makes a new Block for the same memory.
type Block struct {
	pool                     *Pool
	layers, width, positions int
	// Layer after layer, position after position: width keys, then width values.
	numbers []float32 // nil once given back
}

// Take gives a block in which every number is NaN, or nil when Limit blocks are
// out. NaN, because numbers left from before can make a wrong engine right by
// luck: reading what was never written must spoil the scores.
func (p *Pool) Take() *Block {
	if p.out >= p.Limit {
		return nil
	}
	p.out++
	b := &Block{pool: p, layers: p.Layers, width: p.Width, positions: p.Positions}
	if last := len(p.free) - 1; last >= 0 {
		b.numbers, p.free = p.free[last], p.free[:last]
	} else {
		b.numbers = make([]float32, p.Layers*p.Positions*2*p.Width)
	}
	nan := float32(math.NaN())
	for i := range b.numbers {
		b.numbers[i] = nan
	}
	return b
}

// Give puts the memory of b back on the free list, and At and Give on b panic from
// then on. Slices that somebody already holds from At still point at the memory,
// and see what its next owner writes there: nothing here can stop that. Give
// panics if b is not a block that this pool has out, because only a mistake in our
// own code does that.
func (p *Pool) Give(b *Block) {
	switch {
	case b == nil:
		panic("memory: Give was given a nil block")
	case b.pool != p:
		panic("memory: Give was given a block from another pool")
	case b.numbers == nil:
		panic("memory: the same block was given back twice")
	}
	p.out--
	p.free = append(p.free, b.numbers)
	b.numbers = nil
}

// Positions is the number of positions the block holds.
func (b *Block) Positions() int { return b.positions }

// At gives the keys and values of one position in one layer. position counts from
// the start of the question. The block does not know which part of the question it
// holds, so two positions that are Positions() apart get the same place.
func (b *Block) At(layer, position int) (keys, values []float32) {
	if b.numbers == nil {
		panic("memory: At on a block that was given back")
	}
	// Checked here: a wrong layer or position can still land inside numbers.
	if layer < 0 || layer >= b.layers || position < 0 {
		panic(fmt.Sprintf("memory: no layer %d, position %d in a block of %d layers", layer, position, b.layers))
	}
	start := (layer*b.positions + position%b.positions) * 2 * b.width
	middle, end := start+b.width, start+2*b.width
	// The third index keeps append from writing into the neighbour's numbers.
	return b.numbers[start:middle:middle], b.numbers[middle:end:end]
}
