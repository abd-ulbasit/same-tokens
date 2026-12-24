package memory

// What a request does with blocks. Each method is one action of the model.

import (
	"fmt"
	"slices"
)

// Holder is what one request holds. The zero value holds nothing. Only the pool
// changes it, and it must not be copied: the copy would give the blocks back a
// second time.
type Holder struct {
	Blocks  []*Block // in order of position
	filling bool     // the last block is still being filled
}

// Find gives the block whose label is exactly these tokens, finished or still
// being filled, or nil. It looks at every block: a second list of the labels
// could go wrong by itself.
func (p *Pool) Find(tokens []int) *Block {
	for _, b := range p.blocks {
		if b.label != nil && slices.Equal(b.label, tokens) {
			return b
		}
	}
	return nil
}

// wants refuses a holder that cannot have one more block, and a label that does
// not fit what the holder has. A label must end where the new block ends, and
// begin with the label of the block before. Else the block is filed under other
// tokens than the request has read, or the request goes on in another beginning.
//
// After a block without a label, no block has one. A step ("How a step is
// planned" in docs/milestones/3-interfaces.md) gives a block no label when it
// ends at or after the last known token. The next block is needed only when
// that token is past the end, and it grows one token a step, so the next block
// ends after it too. After a push-out the request starts again, holding nothing.
func (p *Pool) wants(h *Holder, tokens []int) {
	if h.filling {
		panic("memory: one more block for a holder whose last block is not full")
	}
	if tokens == nil {
		return
	}
	if end := (len(h.Blocks) + 1) * p.positions; len(tokens) != end {
		panic(fmt.Sprintf("memory: a label of %d tokens for a block that ends after %d", len(tokens), end))
	}
	if len(h.Blocks) == 0 {
		return
	}
	switch before := h.Blocks[len(h.Blocks)-1].label; {
	case before == nil:
		panic("memory: a label after a block without one")
	case !slices.Equal(before, tokens[:len(before)]):
		panic("memory: a label that does not begin with that of the block before")
	}
}

// Share gives h a block that is already calculated for these tokens. It has one
// user more.
func (p *Pool) Share(h *Holder, b *Block, tokens []int) {
	p.wants(h, tokens)
	switch {
	case b == nil || b.pool != p:
		panic("memory: Share of a block that is not of this pool")
	case tokens == nil:
		panic("memory: Share without a label")
	case !slices.Equal(b.label, tokens): // a dead block has no label
		panic("memory: Share of a block with another label")
	case b.filling:
		panic("memory: Share of a block that is being filled")
	}
	if b.users == 0 {
		p.free = slices.DeleteFunc(p.free, func(x *Block) bool { return x == b })
	}
	b.users++
	h.Blocks = append(h.Blocks, b)
}

// Take gives h the free block b, to be calculated for these tokens, which become
// its label; with nil it is never shared. All its numbers are NaN.
//
// What h gets is a new Block around the memory of b. b is dead from now on: a
// request that kept it from before gets a panic at At, not someone else's numbers.
func (p *Pool) Take(h *Holder, b *Block, tokens []int) {
	p.wants(h, tokens)
	at := slices.Index(p.free, b)
	switch {
	case at < 0:
		panic("memory: Take of a block that is not free")
	case tokens != nil && p.Find(tokens) != nil:
		panic("memory: Take with a label that a block has already")
	}
	p.free = slices.Delete(p.free, at, at+1)
	// The label is cloned: the caller's list of tokens goes on to grow.
	fresh := &Block{pool: p, label: slices.Clone(tokens), users: 1, filling: true, numbers: b.numbers}
	p.blocks[slices.Index(p.blocks, b)] = fresh
	b.numbers, b.label = nil, nil
	spoil(fresh.numbers)
	h.Blocks, h.filling = append(h.Blocks, fresh), true
}

// Fill says that the last block of h is now calculated. Others may share it.
func (p *Pool) Fill(h *Holder) {
	if !h.filling {
		panic("memory: Fill when nothing is being filled")
	}
	last := h.Blocks[len(h.Blocks)-1]
	last.filling, last.full, h.filling = false, true, false
}

// Stop takes all blocks of h back, because the request is finished or is pushed
// out. A block that others still use stays theirs.
func (p *Pool) Stop(h *Holder) {
	if len(h.Blocks) == 0 {
		panic("memory: Stop for a holder that holds nothing")
	}
	// A block given up half done must not be found under its label again.
	if h.filling {
		last := h.Blocks[len(h.Blocks)-1]
		last.label, last.filling = nil, false
	}
	// From the last block to the first, so that of the free blocks the end of a
	// beginning is taken before its start: the end is no use without the start.
	for _, b := range slices.Backward(h.Blocks) {
		b.users--
		switch {
		case b.users > 0:
		case b.label == nil: // nobody can want it again: take it first
			p.free = slices.Insert(p.free, 0, b)
		default:
			p.free = append(p.free, b)
		}
	}
	h.Blocks, h.filling = nil, false
}
