package memory

import (
	"slices"
	"testing"
)

// label gives the tokens 1, 2, ... up to n.
func label(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

// finished gives h one block for each label, filled.
func finished(p *Pool, h *Holder, labels ...[]int) {
	for _, l := range labels {
		p.Take(h, p.Next(), l)
		p.Fill(h)
	}
}

func right(t *testing.T, p *Pool, holders ...*Holder) {
	t.Helper()
	if err := p.Check(holders); err != nil {
		t.Fatal(err)
	}
}

func TestFindComparesTheWholeLabel(t *testing.T) {
	p, h := small(3), &Holder{}
	finished(p, h, label(4), label(8))
	p.Take(h, p.Next(), nil)
	// The last block's tokens alone are the same, the first token is not.
	other := label(8)
	other[0] = 9
	if p.Find(label(4)) != h.Blocks[0] || p.Find(label(8)) != h.Blocks[1] {
		t.Fatal("Find did not give the block with the label")
	}
	for _, tokens := range [][]int{nil, {}, other, label(3), label(5), label(12)} {
		if b := p.Find(tokens); b != nil {
			t.Errorf("Find(%v) gave a block with the label %v", tokens, b.label)
		}
	}
}

// The label is the pool's own: the caller's list of tokens goes on to change.
func TestTakeKeepsItsOwnLabel(t *testing.T) {
	p, h := small(1), &Holder{}
	tokens := label(4)
	p.Take(h, p.Next(), tokens)
	tokens[0] = 9
	if p.Find(label(4)) != h.Blocks[0] || !h.Blocks[0].Filling() {
		t.Fatal("the block being filled is not found under its label")
	}
}

func TestShareAddsAUserAndLeavesTheFreeList(t *testing.T) {
	p, a, b := small(2), &Holder{}, &Holder{}
	finished(p, a, label(4))
	p.Share(b, p.Find(label(4)), label(4))
	right(t, p, a, b)
	p.Stop(a)
	if p.Free() != 1 {
		t.Fatalf("%d free while one request still uses the block, want 1", p.Free())
	}
	right(t, p, a, b)
	p.Stop(b)
	right(t, p, a, b)
	// A free block can be shared again, and is then not free.
	p.Share(a, p.Find(label(4)), label(4))
	if p.Free() != 1 || p.Next() == a.Blocks[0] {
		t.Fatal("a shared block stayed on the free list")
	}
	right(t, p, a, b)
}

// Blocks without a label go to the front, those with one to the end, the last
// block of the request before the one in front of it.
func TestStopOrdersTheFreeList(t *testing.T) {
	p, h := small(4), &Holder{}
	finished(p, h, label(4), label(8), nil)
	a, b, c, unused := h.Blocks[0], h.Blocks[1], h.Blocks[2], p.Next()
	p.Stop(h)
	if want := []*Block{c, unused, b, a}; !slices.Equal(p.free, want) {
		t.Fatalf("free list %p, want %p", p.free, want)
	}
}

// Blocks that were never used are taken before one that could still be shared.
func TestNeverUsedBlocksAreTakenFirst(t *testing.T) {
	p, h := small(3), &Holder{}
	first := p.Next()
	if first != p.blocks[0] {
		t.Fatal("a new pool does not start with its first block")
	}
	finished(p, h, label(4))
	p.Stop(h)
	if p.Next() != p.blocks[1] {
		t.Fatal("the block with a label is not behind the unused ones")
	}
}

func TestStopWhileFillingLosesTheLabel(t *testing.T) {
	p, h := small(3), &Holder{}
	finished(p, h, label(4))
	p.Take(h, p.Next(), label(8))
	half := h.Blocks[1]
	p.Stop(h)
	if p.Find(label(8)) != nil {
		t.Fatal("a half-filled block kept its label")
	}
	if p.Next() != half || half.Filling() {
		t.Fatal("the half-filled block is not the next to be taken, or still says filling")
	}
	if p.Find(label(4)) == nil {
		t.Fatal("the finished block lost its label")
	}
	right(t, p, h)
}

// Every refusal is tried on the same pool, and none may change the books.
func TestRefusals(t *testing.T) {
	p, a, b := small(7), &Holder{}, &Holder{}
	finished(p, a, label(4))
	p.Take(a, p.Next(), label(8)) // a is filling
	shared, filling, free := a.Blocks[0], a.Blocks[1], (*Block)(nil)
	foreign := take(small(1), &Holder{})
	// c holds a block with a label, d one without.
	c, d := &Holder{}, &Holder{}
	p.Share(c, shared, label(4))
	finished(p, d, nil)
	elsewhere := []int{9, 9, 9, 9, 5, 6, 7, 8}
	e := &Holder{}
	finished(p, e, elsewhere[:4], elsewhere)
	filled := e.Blocks[1]
	free = p.Next()
	var empty Holder
	full := []*Holder{a, b, c, d, e}
	p.Share(b, shared, label(4))
	other := []int{1, 2, 3, 9}
	for _, r := range []struct {
		says string
		do   func()
	}{
		{"not of this pool", func() { p.Share(&empty, nil, label(4)) }},
		{"not of this pool", func() { p.Share(&empty, foreign, label(4)) }},
		{"without a label", func() { p.Share(&empty, free, nil) }},
		{"another label", func() { p.Share(&empty, shared, other) }},
		{"being filled", func() { p.Share(b, filling, label(8)) }},
		{"last block is not full", func() { p.Share(a, shared, label(12)) }},
		{"a label of 8 tokens", func() { p.Share(&empty, filling, label(8)) }},
		{"not free", func() { p.Take(&empty, shared, other) }},
		{"not free", func() { p.Take(&empty, nil, nil) }},
		{"not free", func() { p.Take(&empty, foreign, nil) }},
		{"a block has already", func() { p.Take(&empty, free, label(4)) }},
		{"a block has already", func() { p.Take(b, free, label(8)) }},
		{"last block is not full", func() { p.Take(a, free, nil) }},
		{"a label of 3 tokens", func() { p.Take(&empty, free, label(3)) }},
		{"a label of 4 tokens", func() { p.Take(b, free, other) }},
		{"does not begin with", func() { p.Share(c, filled, elsewhere) }},
		{"does not begin with", func() { p.Take(c, free, elsewhere) }},
		{"after a block without one", func() { p.Share(d, filled, elsewhere) }},
		{"after a block without one", func() { p.Take(d, free, label(8)) }},
		{"nothing is being filled", func() { p.Fill(b) }},
		{"nothing is being filled", func() { p.Fill(&empty) }},
		{"holds nothing", func() { p.Stop(&empty) }},
	} {
		mustPanic(t, r.says, r.do)
		right(t, p, full...)
		if p.Next() != free || len(empty.Blocks) != 0 {
			t.Fatalf("the refused call with %q changed something", r.says)
		}
	}
}

// The caller chooses which free block is taken, not only the next one.
func TestTakeOfAnotherFreeBlock(t *testing.T) {
	p, h := small(3), &Holder{}
	first, second, third := p.blocks[0], p.blocks[1], p.blocks[2]
	memory := &second.numbers[0]
	p.Take(h, second, nil)
	if &h.Blocks[0].numbers[0] != memory {
		t.Fatal("another block's memory was given")
	}
	if want := []*Block{first, third}; !slices.Equal(p.free, want) {
		t.Fatalf("free list %p, want %p", p.free, want)
	}
	right(t, p, h)
}

// A block is full only after Fill. Were it full before, Check could not see a
// block that was given up half done and kept its label.
func TestTakenBlockIsNotFullBeforeFill(t *testing.T) {
	p, h := small(1), &Holder{}
	p.Take(h, p.Next(), label(4))
	if h.Blocks[0].full {
		t.Fatal("full before Fill")
	}
	p.Fill(h)
	if !h.Blocks[0].full {
		t.Fatal("not full after Fill")
	}
}

func TestStopRefusesASecondTime(t *testing.T) {
	p, h := small(2), &Holder{}
	finished(p, h, label(4))
	p.Stop(h)
	mustPanic(t, "holds nothing", func() { p.Stop(h) })
	right(t, p, h)
}
