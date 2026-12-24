package memory

// The books of the pool, worked out a second time from what the holders hold.

import (
	"fmt"
	"slices"
)

// counted is what the holders say about one block.
type counted struct{ users, filling int }

// Check says what is wrong with the books if holders are all who hold blocks, or
// nil. It counts from the holders alone, not from what the pool wrote down, so a
// mistake in Share, Take, Fill or Stop does not check itself.
func (p *Pool) Check(holders []*Holder) error {
	held := map[*Block]counted{}
	for n, h := range holders {
		for i, b := range h.Blocks {
			if !slices.Contains(p.blocks, b) {
				return fmt.Errorf("memory: holder %d holds a block that is not one of the pool's", n)
			}
			c := held[b]
			c.users++
			if h.filling && i == len(h.Blocks)-1 {
				c.filling++
			}
			held[b] = c
		}
	}
	for _, b := range p.free {
		if !slices.Contains(p.blocks, b) {
			return fmt.Errorf("memory: the free list has a block that is not one of the pool's")
		}
	}
	for i, b := range p.blocks {
		if err := p.checkUse(b, held[b]); err != nil {
			return fmt.Errorf("memory: block %d %w", i, err)
		}
		if err := p.checkLabel(b, held[b]); err != nil {
			return fmt.Errorf("memory: block %d %w", i, err)
		}
	}
	return nil
}

// checkUse compares who uses b, and the free list, with the holders.
func (p *Pool) checkUse(b *Block, c counted) error {
	free := 0
	for _, f := range p.free {
		if f == b {
			free++
		}
	}
	switch {
	case c.filling > 1:
		return fmt.Errorf("is being filled by %d holders", c.filling)
	case b.users != c.users:
		return fmt.Errorf("says %d users, the holders count %d", b.users, c.users)
	case c.users > 0 && free > 0:
		return fmt.Errorf("is held and on the free list")
	case c.users == 0 && free == 0:
		return fmt.Errorf("has no holder and is missing from the free list")
	case free > 1:
		return fmt.Errorf("is on the free list %d times", free)
	case b.filling != (c.filling == 1):
		return fmt.Errorf("says filling is %v, the holders say %v", b.filling, c.filling == 1)
	case b.filling && c.users > 1:
		return fmt.Errorf("is being filled and has %d users", c.users)
	}
	return nil
}

// checkLabel looks at what others would trust when they share b.
func (p *Pool) checkLabel(b *Block, c counted) error {
	switch {
	case b.label == nil && c.users > 1:
		return fmt.Errorf("has no label and %d users", c.users)
	case b.label == nil:
		return nil
	// Find gives the first of them, so this is the second.
	case p.Find(b.label) != b:
		return fmt.Errorf("has the label of an earlier block")
	case c.filling == 0 && !b.full:
		return fmt.Errorf("has a label, nobody fills it and it is not full")
	}
	return nil
}
