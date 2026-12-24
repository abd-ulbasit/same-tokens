// The real pool as TestStories handles it: how a step of the model is made on
// it, what must hold after it, and how the pool reads in the words of the map.
package memory

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// world is the real pool with the three requests of the model.
type world struct {
	pool    *Pool
	named   [3]*Block // the model's blocks 1, 2 and 3
	holders [3]Holder
}

func newWorld() *world {
	w := &world{pool: NewPool(1, 1, 2, 3)}
	copy(w.named[:], w.pool.blocks)
	return w
}

// do makes the step. It gives the panic of this package if the code refuses it.
func (w *world) do(m move) (refusal string) {
	defer func() {
		if r := recover(); r != nil {
			says, ok := r.(string)
			if !ok || !strings.HasPrefix(says, "memory: ") {
				panic(r)
			}
			refusal = says
		}
	}()
	r := slices.Index(requests[:], m.request)
	h := &w.holders[r]
	next := prompts[r][:min(len(h.Blocks)+1, len(prompts[r]))]
	switch m.what {
	case "share":
		w.pool.Share(h, w.named[m.block-1], tokensOf(next))
	case "take":
		w.pool.Take(h, w.named[m.block-1], tokensOf(next))
		// The name passes to the new block.
		w.named[m.block-1] = h.Blocks[len(h.Blocks)-1]
	case "fill":
		if h.filling {
			last := h.Blocks[len(h.Blocks)-1]
			for position := range 2 {
				keys, values := last.At(0, position)
				keys[0] = numberOf[prompts[r][:len(h.Blocks)]]
				values[0] = keys[0]
			}
		}
		w.pool.Fill(h)
	case "stop":
		w.pool.Stop(h)
	}
	return ""
}

// step makes a step the model allows, and looks at what must hold after any step.
func (w *world) step(m move) error {
	var before *Block
	if m.what == "take" {
		before = w.named[m.block-1]
	}
	if refusal := w.do(m); refusal != "" {
		return fmt.Errorf("the model allows %v, the code refuses: %s", m, refusal)
	}
	if err := w.pool.Check([]*Holder{&w.holders[0], &w.holders[1], &w.holders[2]}); err != nil {
		return fmt.Errorf("after %v: %w", m, err)
	}
	if before != nil && !panicsAtAt(before) {
		return fmt.Errorf("after %v: the block from before still works", m)
	}
	return nil
}

func panicsAtAt(b *Block) (panics bool) {
	defer func() { panics = recover() != nil }()
	b.At(0, 0)
	return false
}

// numbers gives what the block holds, as the beginning it names. "NaN" and
// "mixed" are never in the map.
func numbers(b *Block) string {
	var all []float32
	for position := range 2 {
		keys, values := b.At(0, position)
		all = append(all, keys[0], values[0])
	}
	if !slices.ContainsFunc(all, func(x float32) bool { return !math.IsNaN(float64(x)) }) {
		return "NaN"
	}
	for beginning, x := range numberOf {
		if !slices.ContainsFunc(all, func(y float32) bool { return y != x }) {
			return beginning
		}
	}
	return "mixed"
}

// describe gives the pool in the words of the map. Of data it can say something
// only for a block that has a label and that nobody fills. For the others it
// repeats the model's, but a block being filled must still hold only NaN.
func (w *world) describe(model string) string {
	data := strings.Fields(strings.Split(model, " | ")[1])
	var label, users []string
	free := ""
	for i, b := range w.named {
		name := "-"
		for beginning := range numberOf {
			if slices.Equal(b.label, tokensOf(beginning)) {
				name = beginning
			}
		}
		if name == "-" && b.label != nil {
			name = fmt.Sprint(b.label)
		}
		switch {
		case b.filling && numbers(b) != "NaN":
			data[i] = "written:" + numbers(b)
		case !b.filling && b.label != nil:
			data[i] = numbers(b)
		}
		label, users = append(label, name), append(users, fmt.Sprint(b.users))
		if slices.Contains(w.pool.free, b) {
			free += fmt.Sprint(i + 1)
		}
	}
	held, filling := w.requestColumns()
	join := func(x []string) string { return strings.Join(x, " ") }
	return strings.Join([]string{join(label), join(data), join(users), orDash(free), join(held), orDash(filling)}, " | ")
}

func (w *world) requestColumns() (held []string, filling string) {
	for r, h := range w.holders {
		blocks := ""
		for _, b := range h.Blocks {
			blocks += fmt.Sprint(slices.Index(w.named[:], b) + 1)
		}
		held = append(held, orDash(blocks))
		if h.filling {
			filling += fmt.Sprint(r + 1)
		}
	}
	return held, filling
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// blockState is all that a block holds. The numbers are kept as bits: NaN is not
// equal to itself.
type blockState struct {
	label         [4]int
	length, users int
	labelled      bool
	filling, full bool
	bits          [4]uint32
}

// poolState is all that a step could change, the order of the free list and of
// the pool's blocks included. Two of them can be compared with ==.
type poolState struct {
	pooled, free, named [3]*Block
	blocks              [3]blockState
	held                [3][2]*Block
	lengths             [5]int // of the blocks, the free list and what each holds
	filling             [3]bool
}

func (w *world) everything() poolState {
	s := poolState{named: w.named, lengths: [5]int{len(w.pool.blocks), len(w.pool.free)}}
	copy(s.pooled[:], w.pool.blocks)
	copy(s.free[:], w.pool.free)
	for i, b := range w.named {
		one := blockState{length: len(b.label), users: b.users, labelled: b.label != nil, filling: b.filling, full: b.full}
		copy(one.label[:], b.label)
		for n, x := range b.numbers {
			one.bits[n] = math.Float32bits(x)
		}
		s.blocks[i] = one
	}
	for r, h := range w.holders {
		copy(s.held[r][:], h.Blocks)
		s.lengths[2+r], s.filling[r] = len(h.Blocks), h.filling
	}
	return s
}
