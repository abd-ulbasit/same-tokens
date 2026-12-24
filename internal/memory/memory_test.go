package memory

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// small is a pool whose three sizes differ, so that one taken for another shows.
func small() *Pool { return &Pool{Layers: 3, Width: 6, Positions: 4, Limit: 2} }

// everyRow calls f with the keys and values of each layer and position of b.
func everyRow(p *Pool, b *Block, f func(layer, position int, keys, values []float32)) {
	for layer := range p.Layers {
		for position := range p.Positions {
			keys, values := b.At(layer, position)
			f(layer, position, keys, values)
		}
	}
}

func fill(p *Pool, b *Block, x float32) {
	everyRow(p, b, func(_, _ int, keys, values []float32) {
		for i := range keys {
			keys[i], values[i] = x, x
		}
	})
}

// onlyNaN fails on the first number of b that is a number. NaN is the one value
// that is not equal to itself.
func onlyNaN(t *testing.T, p *Pool, b *Block) {
	t.Helper()
	everyRow(p, b, func(layer, position int, keys, values []float32) {
		for i, x := range slices.Concat(keys, values) {
			if x == x {
				t.Fatalf("layer %d, position %d, number %d is %v, want NaN", layer, position, i, x)
			}
		}
	})
}

func TestTakeGivesOnlyNaN(t *testing.T) {
	p := small()
	onlyNaN(t, p, p.Take())
}

func TestTakeGivesOnlyNaNOnReuse(t *testing.T) {
	p := small()
	b := p.Take()
	fill(p, b, 1)
	old := &b.numbers[0]
	p.Give(b)
	again := p.Take()
	if &again.numbers[0] != old {
		t.Fatal("the given-back memory was not used again")
	}
	onlyNaN(t, p, again)
}

func TestTakeStopsAtTheLimit(t *testing.T) {
	p := small()
	a, b := p.Take(), p.Take()
	if a == nil || b == nil || a == b {
		t.Fatalf("Take gave %p and %p, want two blocks", a, b)
	}
	if c := p.Take(); c != nil {
		t.Fatal("Take gave a third block, the limit is 2")
	}
	p.Give(a)
	if p.Take() == nil {
		t.Fatal("Take gave nil after Give made room")
	}
	if c := p.Take(); c != nil {
		t.Fatal("Take gave a third block after Give, the limit is 2")
	}
}

func TestEveryRowHasItsOwnPlace(t *testing.T) {
	p := small()
	b := p.Take()
	// The second block of a row: positions 4 to 7.
	for layer := range p.Layers {
		for position := 4; position < 8; position++ {
			keys, values := b.At(layer, position)
			if len(keys) != p.Width || len(values) != p.Width {
				t.Fatalf("%d keys and %d values, want %d of each", len(keys), len(values), p.Width)
			}
			for i := range keys {
				keys[i] = float32(1000*layer + 100*position + i)
				values[i] = -keys[i]
			}
		}
	}
	everyRow(p, b, func(layer, position int, keys, values []float32) {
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
	p := small()
	b := p.Take()
	keys, values := b.At(0, 1)
	for i := range keys {
		keys[i], values[i] = 1, 2
	}
	got := b.numbers[2*p.Width : 4*p.Width]
	want := []float32{1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2}
	if !slices.Equal(got, want) {
		t.Fatalf("position 1 holds %v, want %v", got, want)
	}
}

func TestAppendStaysOutOfTheNeighbour(t *testing.T) {
	p := small()
	b := p.Take()
	fill(p, b, 1)
	keys, values := b.At(1, 2)
	_ = append(keys, 9)
	_ = append(values, 9)
	everyRow(p, b, func(layer, position int, keys, values []float32) {
		if slices.Contains(keys, 9) || slices.Contains(values, 9) {
			t.Fatalf("append wrote into layer %d, position %d", layer, position)
		}
	})
}

func TestBlockKeepsItsSize(t *testing.T) {
	if got := small().Take().Positions(); got != 4 {
		t.Fatalf("Positions() = %d, want 4", got)
	}
}

func mustPanic(t *testing.T, says string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		got := recover()
		if got == nil || !strings.Contains(fmt.Sprint(got), says) {
			t.Fatalf("panic %q, want one that says %q", got, says)
		}
	}()
	f()
}

func TestAtOutOfRangePanics(t *testing.T) {
	b := small().Take()
	mustPanic(t, "layer -1, position 0", func() { b.At(-1, 0) })
	mustPanic(t, "layer 3, position 0", func() { b.At(3, 0) })
	// In layer 1, one position back would still be inside the block's numbers.
	mustPanic(t, "layer 1, position -1", func() { b.At(1, -1) })
}

func TestGiveRefusesMistakes(t *testing.T) {
	p, other := small(), small()
	a, b := p.Take(), p.Take()
	mustPanic(t, "a nil block", func() { p.Give(nil) })
	mustPanic(t, "another pool", func() { p.Give(other.Take()) })
	mustPanic(t, "another pool", func() { p.Give(&Block{}) })
	p.Give(a)
	mustPanic(t, "twice", func() { p.Give(a) })
	// None of the refused calls may have changed what is out: a alone is free.
	if p.Take() == nil || p.Take() != nil {
		t.Fatal("after the refused calls the pool no longer counts to its limit")
	}
	p.Give(b)
}

// The next Take uses the memory again. The old block must not see it, and giving
// it back once more must not hand out a block that is in use.
func TestOldBlockStaysDeadAfterReuse(t *testing.T) {
	p := small()
	a := p.Take()
	p.Give(a)
	mustPanic(t, "At on a block that was given back", func() { a.At(0, 0) })
	c := p.Take()
	if c == a {
		t.Fatal("Take gave the old block again")
	}
	mustPanic(t, "At on a block that was given back", func() { a.At(0, 0) })
	mustPanic(t, "twice", func() { p.Give(a) })
	// c is out and one more may be taken, no more than that.
	if d := p.Take(); d == nil || p.Take() != nil {
		t.Fatal("after the refused Give the pool no longer counts to its limit")
	}
}
