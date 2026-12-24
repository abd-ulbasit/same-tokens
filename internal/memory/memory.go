// Package memory hands out the blocks that hold keys and values: what a request
// keeps of the tokens it has read, so that it need not calculate them again. It
// exists so that one place owns how large a block is, how many there are, who may
// use which, and where each number lies in it.
//
// A block holds a fixed number of positions. The keys and values of a position
// depend on its token and on every token before it, from position 0 on. So two
// requests may use one block only if they have the same tokens from 0 to the end
// of the block (rule 2 of the PRD). The block's label is that list of tokens.
// It is compared token by token, so two different beginnings never pass for the
// same one. Several requests can be users of a block at once. A block nobody
// uses is free: it keeps its label and numbers, and can be shared again, until
// somebody takes it for something else.
//
// The methods are the actions of specs/blocks.qnt: Share, Take, Fill, Stop. A
// request must not ask for what the model does not allow. Only a mistake in our
// own code does that, so it is a panic.
//
// If this package were wrong, a request could read numbers that were calculated
// for other tokens, what an earlier request left behind, or a block that is only
// half written. The answer would still look like an answer.
//
// A pool and its blocks are used by one goroutine at a time. Nothing here locks.
package memory

import (
	"fmt"
	"math"
)

// Pool owns all the blocks and the list of the free ones.
type Pool struct {
	layers, width, positions int

	blocks []*Block // all of them, free or not
	free   []*Block // those without users. The first is taken next
}

// Block holds the keys and values of its positions, in every layer. It is dead
// once another Take has been given its memory: the pool then has a new Block.
type Block struct {
	pool  *Pool
	label []int // the tokens from position 0 to the end of the block; nil: never shared
	users int
	// filling: its one user is still calculating it. full: that was finished.
	// Neither: never taken, or given up half done. Check needs to tell these apart.
	filling, full bool
	// Layer after layer, position after position: width keys, then width values.
	numbers []float32 // nil once the block is dead
}

// NewPool makes all the blocks at once, so that what a run needs is known before
// it starts. width is the keys of one position, and as many values: 3*64.
// positions is how many positions one block holds: 16.
func NewPool(layers, width, positions, blocks int) *Pool {
	p := &Pool{layers: layers, width: width, positions: positions}
	size := layers * positions * 2 * width
	for range blocks {
		b := &Block{pool: p, numbers: make([]float32, size)}
		p.blocks = append(p.blocks, b)
		p.free = append(p.free, b)
	}
	return p
}

// Positions is the number of positions a block holds.
func (p *Pool) Positions() int { return p.positions }

// Blocks is how many blocks there are, free or not.
func (p *Pool) Blocks() int { return len(p.blocks) }

// Free is how many blocks can be taken.
func (p *Pool) Free() int { return len(p.free) }

// Next is the free block that is to be taken next, or nil if none is free.
func (p *Pool) Next() *Block {
	if len(p.free) == 0 {
		return nil
	}
	return p.free[0]
}

// Positions is the number of positions the block holds.
func (b *Block) Positions() int { return b.pool.positions }

// Filling says that the block is still being calculated. Nobody may share it yet.
func (b *Block) Filling() bool { return b.filling }

// At gives the keys and values of one position in one layer. position counts from
// the start of the question. The block does not know which part of the question it
// holds, so two positions that are Positions() apart get the same place.
//
// Slices that somebody keeps from At still point at the memory after the block is
// dead, and see what its next owner writes there: nothing here can stop that.
func (b *Block) At(layer, position int) (keys, values []float32) {
	if b.numbers == nil {
		panic("memory: At on a block whose memory was taken anew")
	}
	p := b.pool
	// Checked here: a wrong layer or position can still land inside numbers.
	if layer < 0 || layer >= p.layers || position < 0 {
		panic(fmt.Sprintf("memory: no layer %d, position %d in a block of %d layers", layer, position, p.layers))
	}
	start := (layer*p.positions + position%p.positions) * 2 * p.width
	middle, end := start+p.width, start+2*p.width
	// The third index keeps append from writing into the neighbour's numbers.
	return b.numbers[start:middle:middle], b.numbers[middle:end:end]
}

// spoil writes NaN over a block that is taken. Numbers left from before can make
// a wrong engine right by luck: reading what was never written must spoil the
// scores.
func spoil(numbers []float32) {
	nan := float32(math.NaN())
	for i := range numbers {
		numbers[i] = nan
	}
}
