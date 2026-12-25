package engine

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

func pool(width, positions int) *memory.Pool {
	return memory.NewPool(Tiny.Layers, width, positions, 100)
}

// Take gives h one more block, without a label: nothing here is shared. Fill at
// once only lets the next one be taken. It is exported for the tests beside this
// package.
func Take(p *memory.Pool, h *memory.Holder) *memory.Block {
	p.Take(h, p.Next(), nil)
	p.Fill(h)
	return h.Blocks[len(h.Blocks)-1]
}

func TestStepRefuses(t *testing.T) {
	m := tinyModel(t)
	sixteen, three := pool(32, 16), pool(32, 3)
	a, b := Take(sixteen, &memory.Holder{}), Take(sixteen, &memory.Holder{})
	good := Row{Token: 1, Position: 0, Blocks: []*memory.Block{a}}
	with := func(change func(*Row)) []Row {
		row := good
		change(&row)
		return []Row{row}
	}
	cases := map[string]struct {
		rows []Row
		says string
	}{
		"token below 0":     {with(func(r *Row) { r.Token = -1 }), "token -1"},
		"token too high":    {with(func(r *Row) { r.Token = 64 }), "token 64"},
		"position below 0":  {with(func(r *Row) { r.Position = -1 }), "position -1"},
		"position too high": {with(func(r *Row) { r.Position = 256 }), "position 256"},
		"no blocks":         {with(func(r *Row) { r.Blocks = nil }), "0 blocks"},
		"too few blocks":    {with(func(r *Row) { r.Position = 16 }), "1 blocks"},
		"a missing block":   {with(func(r *Row) { r.Position = 16; r.Blocks = []*memory.Block{nil, b} }), "block 0 is nil"},
		"two sizes":         {with(func(r *Row) { r.Blocks = []*memory.Block{a, Take(three, &memory.Holder{})} }), "3 positions"},
		"blocks of nothing": {with(func(r *Row) { r.Blocks = []*memory.Block{Take(pool(32, 0), &memory.Holder{})} }), "0 positions"},
		"another width":     {with(func(r *Row) { r.Blocks = []*memory.Block{Take(pool(16, 16), &memory.Holder{})} }), "16 numbers"},
		"the same block twice": {with(func(r *Row) { r.Position = 16; r.Blocks = []*memory.Block{a, a} }),
			"block 1 is block 0 again"},
		"the same place twice": {[]Row{good, good}, "same position of the same block as row 0"},
		"the same place under two names": {[]Row{good, {Position: 16, Blocks: []*memory.Block{b, a}}},
			"same position of the same block as row 0"},
	}
	for what, c := range cases {
		scores, err := m.Step(c.rows, 1)
		if err == nil || scores != nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: Step gave %v, want an error with %q", what, err, c.says)
		}
	}
	if _, err := m.Step([]Row{good}, 0); err == nil {
		t.Error("0 threads were taken")
	}
	// A refused step has written nothing.
	if keys, _ := a.At(0, 0); !math.IsNaN(float64(keys[0])) {
		t.Error("a refused step wrote into a block")
	}
}

// A block of a pool with too few layers is not found by an error but by At's
// panic. It has to come before the step has written anything.
func TestStepStopsBeforeWritingOnTooFewLayers(t *testing.T) {
	m := tinyModel(t)
	a := Take(pool(32, 16), &memory.Holder{})
	shallow := Take(memory.NewPool(Tiny.Layers-1, 32, 16, 1), &memory.Holder{})
	rows := []Row{{Token: 1, Blocks: []*memory.Block{a}}, {Token: 2, Blocks: []*memory.Block{shallow}}}
	defer func() {
		if recover() == nil {
			t.Error("a block with too few layers was taken")
		}
		if keys, _ := a.At(0, 0); !math.IsNaN(float64(keys[0])) {
			t.Error("the step wrote into a block before it stopped")
		}
	}()
	_, _ = m.Step(rows, 1)
}

// Position 1 reads position 0, which was never written: the block holds NaN.
func TestStepRefusesScoresThatAreNotFinite(t *testing.T) {
	m := tinyModel(t)
	row := Row{Token: 1, Position: 1, Blocks: []*memory.Block{Take(pool(32, 16), &memory.Holder{})}, WantScores: true}
	scores, err := m.Step([]Row{row}, 1)
	if err == nil || scores != nil || !strings.Contains(err.Error(), "row 0: score of token 0 is NaN") {
		t.Fatalf("Step gave %v, want an error about a score that is NaN", err)
	}
	// Nobody asked, so there is nothing to refuse. The NaN stays in the block.
	row.WantScores = false
	if _, err := m.Step([]Row{row}, 1); err != nil {
		t.Fatal(err)
	}
}

// The calculation above gives NaN. The infinities are put in by hand, where the
// scores are shown before they are looked at.
func TestStepRefusesInfiniteScores(t *testing.T) {
	m := tinyModel(t)
	for _, bad := range []float64{math.Inf(1), math.Inf(-1)} {
		row := Row{Token: 1, Blocks: []*memory.Block{Take(pool(32, 16), &memory.Holder{})}, WantScores: true}
		row.Watch = func(part string, _ int, numbers []float32) {
			if part == "scores" {
				numbers[3] = float32(bad)
			}
		}
		scores, err := m.Step([]Row{row}, 1)
		want := fmt.Sprintf("row 0: score of token 3 is %v", bad)
		if err == nil || scores != nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Step gave %v, want an error with %q", err, want)
		}
	}
}

func TestStepOfNoRows(t *testing.T) {
	scores, err := tinyModel(t).Step(nil, 4)
	if err != nil || len(scores) != 0 {
		t.Fatalf("%d scores, %v", len(scores), err)
	}
}
