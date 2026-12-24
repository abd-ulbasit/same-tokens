package memory

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// small is a pool of blocks whose three sizes differ, so that one taken for
// another shows.
func small(blocks int) *Pool { return NewPool(3, 6, 4, blocks) }

// take gives h the next free block, without a label.
func take(p *Pool, h *Holder) *Block {
	p.Take(h, p.Next(), nil)
	return h.Blocks[len(h.Blocks)-1]
}

// everyRow calls f with the keys and values of each layer and position of b.
func everyRow(b *Block, f func(layer, position int, keys, values []float32)) {
	for layer := range b.pool.layers {
		for position := range b.pool.positions {
			keys, values := b.At(layer, position)
			f(layer, position, keys, values)
		}
	}
}

func fill(b *Block, x float32) {
	everyRow(b, func(_, _ int, keys, values []float32) {
		for i := range keys {
			keys[i], values[i] = x, x
		}
	})
}

// onlyNaN fails on the first number of b that is a number. NaN is the one value
// that is not equal to itself.
func onlyNaN(t *testing.T, b *Block) {
	t.Helper()
	everyRow(b, func(layer, position int, keys, values []float32) {
		for i, x := range slices.Concat(keys, values) {
			if x == x {
				t.Fatalf("layer %d, position %d, number %d is %v, want NaN", layer, position, i, x)
			}
		}
	})
}

func TestTakeGivesOnlyNaN(t *testing.T) {
	onlyNaN(t, take(small(1), &Holder{}))
}

func TestTakeGivesOnlyNaNOnReuse(t *testing.T) {
	p, h := small(1), &Holder{}
	b := take(p, h)
	fill(b, 1)
	old := &b.numbers[0]
	p.Fill(h)
	p.Stop(h)
	again := take(p, h)
	if &again.numbers[0] != old {
		t.Fatal("the given-back memory was not used again")
	}
	onlyNaN(t, again)
}

func TestPoolHasItsBlocksAndNoMore(t *testing.T) {
	p, h := small(2), &Holder{}
	if p.Blocks() != 2 || p.Free() != 2 || p.Positions() != 4 {
		t.Fatalf("%d blocks, %d free, of %d positions, want 2, 2, 4", p.Blocks(), p.Free(), p.Positions())
	}
	a := take(p, h)
	p.Fill(h)
	b := take(p, h)
	if a == b || &a.numbers[0] == &b.numbers[0] {
		t.Fatal("two blocks in use share their memory")
	}
	if p.Next() != nil || p.Free() != 0 || p.Blocks() != 2 {
		t.Fatalf("after 2 of 2: %d free, %d blocks, next %p", p.Free(), p.Blocks(), p.Next())
	}
	p.Fill(h)
	mustPanic(t, "not free", func() { p.Take(h, p.Next(), nil) })
}

func TestEveryRowHasItsOwnPlace(t *testing.T) {
	b := take(small(1), &Holder{})
	// The second block of a row: positions 4 to 7.
	for layer := range 3 {
		for position := 4; position < 8; position++ {
			keys, values := b.At(layer, position)
			if len(keys) != 6 || len(values) != 6 {
				t.Fatalf("%d keys and %d values, want 6 of each", len(keys), len(values))
			}
			for i := range keys {
				keys[i] = float32(1000*layer + 100*position + i)
				values[i] = -keys[i]
			}
		}
	}
	everyRow(b, func(layer, position int, keys, values []float32) {
		for i := range keys {
			want := float32(1000*layer + 100*(position+4) + i)
			if keys[i] != want || values[i] != -want {
				t.Fatalf("layer %d, position %d: key %v and value %v, want %v and %v", layer, position, keys[i], values[i], want, -want)
			}
		}
	})
}

// The keys of one position are followed by its values, and then by the next position.
func TestKeysAndValuesLieSideBySide(t *testing.T) {
	b := take(small(1), &Holder{})
	keys, values := b.At(0, 1)
	for i := range keys {
		keys[i], values[i] = 1, 2
	}
	got := b.numbers[2*6 : 4*6]
	want := []float32{1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2}
	if !slices.Equal(got, want) {
		t.Fatalf("position 1 holds %v, want %v", got, want)
	}
}

func TestAppendStaysOutOfTheNeighbour(t *testing.T) {
	b := take(small(1), &Holder{})
	fill(b, 1)
	keys, values := b.At(1, 2)
	_ = append(keys, 9)
	_ = append(values, 9)
	everyRow(b, func(layer, position int, keys, values []float32) {
		if slices.Contains(keys, 9) || slices.Contains(values, 9) {
			t.Fatalf("append wrote into layer %d, position %d", layer, position)
		}
	})
}

func TestBlockKeepsItsSize(t *testing.T) {
	if got := take(small(1), &Holder{}).Positions(); got != 4 {
		t.Fatalf("Positions() = %d, want 4", got)
	}
}

func mustPanic(t *testing.T, says string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		got := recover()
		if got == nil || !strings.HasPrefix(fmt.Sprint(got), "memory: ") || !strings.Contains(fmt.Sprint(got), says) {
			t.Fatalf("panic %q, want one of memory that says %q", got, says)
		}
	}()
	f()
}

func TestAtOutOfRangePanics(t *testing.T) {
	b := take(small(1), &Holder{})
	mustPanic(t, "layer -1, position 0", func() { b.At(-1, 0) })
	mustPanic(t, "layer 3, position 0", func() { b.At(3, 0) })
	// In layer 1, one position back would still be inside the block's numbers.
	mustPanic(t, "layer 1, position -1", func() { b.At(1, -1) })
}

// The next Take uses the memory again. The old block must not see it, and nobody
// must get it as a block once more.
func TestOldBlockStaysDeadAfterReuse(t *testing.T) {
	p, h := small(1), &Holder{}
	p.Take(h, p.Next(), []int{1, 2, 3, 4})
	a := h.Blocks[0]
	p.Fill(h)
	p.Stop(h)
	// A free block keeps its numbers until somebody takes it.
	a.At(0, 0)
	c := take(p, h)
	if c == a {
		t.Fatal("Take gave the old block again")
	}
	mustPanic(t, "taken anew", func() { a.At(0, 0) })
	other := &Holder{}
	mustPanic(t, "another label", func() { p.Share(other, a, []int{1, 2, 3, 4}) })
	p.Fill(h)
	p.Stop(h)
	mustPanic(t, "not free", func() { p.Take(other, a, nil) })
}
