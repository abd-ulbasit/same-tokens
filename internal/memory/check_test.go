package memory

import (
	"strings"
	"testing"
)

// books is a right pool to spoil: block 0 is shared by a and b, block 1 is being
// filled by a, block 2 is free with a label, block 3 was never used.
func books(t *testing.T) (p *Pool, a, b *Holder) {
	p, a, b = small(4), &Holder{}, &Holder{}
	c := &Holder{}
	finished(p, a, label(4))
	p.Share(b, a.Blocks[0], label(4))
	p.Take(a, p.Next(), label(8))
	finished(p, c, []int{7, 7, 7, 7})
	p.Stop(c)
	right(t, p, a, b)
	return p, a, b
}

// One wrong book of each kind, made by hand, and what Check says about it.
func TestCheckFindsWrongBooks(t *testing.T) {
	type spoil func(p *Pool, a, b *Holder)
	for says, change := range map[string]spoil{
		"block 0 says 3 users, the holders count 2": func(p *Pool, a, b *Holder) { p.blocks[0].users++ },
		"block 0 says 1 users, the holders count 2": func(p *Pool, a, b *Holder) { p.blocks[0].users-- },
		"block 0 is held and on the free list":      func(p *Pool, a, b *Holder) { p.free = append(p.free, p.blocks[0]) },
		"block 2 is on the free list 2 times":       func(p *Pool, a, b *Holder) { p.free = append(p.free, p.blocks[2]) },
		"block 3 has no holder and is missing":      func(p *Pool, a, b *Holder) { p.free = p.free[1:] },
		"block 2 has the label of an earlier block": func(p *Pool, a, b *Holder) { p.blocks[2].label = label(4) },
		"block 2 has a label, nobody fills it":      func(p *Pool, a, b *Holder) { p.blocks[2].full = false },
		"block 1 is being filled by 2 holders": func(p *Pool, a, b *Holder) {
			b.Blocks, b.filling = append(b.Blocks, p.blocks[1]), true
			p.blocks[1].users++
		},
		"block 1 is being filled and has 2 users": func(p *Pool, a, b *Holder) {
			b.Blocks = append(b.Blocks, p.blocks[1])
			p.blocks[1].users++
		},
		"block 1 says filling is false, the holders say true": func(p *Pool, a, b *Holder) { p.blocks[1].filling = false },
		"block 0 says filling is true, the holders say false": func(p *Pool, a, b *Holder) { p.blocks[0].filling = true },
		"block 1 has no label and 2 users": func(p *Pool, a, b *Holder) {
			b.Blocks, a.filling = append(b.Blocks, p.blocks[1]), false
			p.blocks[1].users, p.blocks[1].label, p.blocks[1].filling = 2, nil, false
		},
		// The blocks of a holder: a has the two of its beginning, b the first.
		"holder 0, place 0: a label of 8 tokens, want 4": func(p *Pool, a, b *Holder) { a.Blocks = a.Blocks[1:] },
		"holder 1, place 0: a label of 8 tokens, want 4": func(p *Pool, a, b *Holder) { b.Blocks[0] = a.Blocks[1] },
		"holder 0, place 0: a label of 3 tokens, want 4": func(p *Pool, a, b *Holder) { p.blocks[0].label = label(3) },
		"holder 1 holds a block twice":                   func(p *Pool, a, b *Holder) { b.Blocks = append(b.Blocks, b.Blocks[0]) },
		"holder 0, place 1: a label that does not begin": func(p *Pool, a, b *Holder) { p.blocks[1].label[0] = 9 },
		"holder 0, place 1: a label after a block":       func(p *Pool, a, b *Holder) { p.blocks[0].label = nil },
		"holder 1 is filling and holds nothing":          func(p *Pool, a, b *Holder) { b.Blocks, b.filling = nil, true },
		"block 3 is dead":                                func(p *Pool, a, b *Holder) { p.blocks[3].numbers = nil },
		"block 3 has the memory of an earlier block":     func(p *Pool, a, b *Holder) { p.blocks[3].numbers = p.blocks[2].numbers },
		"holder 1 holds a block that is not": func(p *Pool, a, b *Holder) {
			b.Blocks[0] = &Block{pool: p}
		},
		"the free list has a block that is not": func(p *Pool, a, b *Holder) { p.free[0] = &Block{pool: p} },
	} {
		p, a, b := books(t)
		change(p, a, b)
		err := p.Check([]*Holder{a, b})
		if err == nil || !strings.HasPrefix(err.Error(), "memory: ") || !strings.Contains(err.Error(), says) {
			t.Errorf("Check said %v, want %q", err, says)
		}
	}
}

// A holder that is left out holds blocks that nobody accounts for.
func TestCheckWithAHolderLeftOut(t *testing.T) {
	p, a, _ := books(t)
	if err := p.Check([]*Holder{a}); err == nil {
		t.Fatal("Check did not miss a holder")
	}
}
