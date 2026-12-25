package fake

// The books of the fake against those of package schedule: the same questions,
// arriving at the same steps, must give the same plan at every step. This is
// where steps, rows and push-outs can be compared exactly: over HTTP they depend
// on when a request arrives.

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/schedule"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// arrival is one question and the step before which it joins.
type arrival struct {
	step, length int
	question     []int
}

// someArrivals gives questions that share beginnings of one to three blocks, or
// all of each other, so that blocks are found, waited for and pushed out. Their
// tokens differ before any token of an answer is in a block, so what is found
// never depends on what the two models write.
func someArrivals(r *rand.Rand) (all []arrival) {
	for range 2 + r.IntN(9) {
		a := arrival{step: r.IntN(12), length: 1 + r.IntN(30)}
		for i := range []int{15, 16, 17, 32, 40}[r.IntN(5)] + r.IntN(2) {
			a.question = append(a.question, (i*7)%engine.Tiny.Vocabulary)
		}
		for i := r.IntN(len(a.question)); r.IntN(3) > 0 && i < len(a.question); i++ {
			a.question[i] = r.IntN(engine.Tiny.Vocabulary)
		}
		all = append(all, a)
	}
	slices.SortStableFunc(all, func(a, b arrival) int { return a.step - b.step })
	return all
}

func TestEnginePlansAsTheRealOne(t *testing.T) {
	model, err := engine.Load("../../reference/tiny/model.safetensors", engine.Tiny)
	if err != nil {
		t.Fatal(err)
	}
	pushedInAll, foundInAll := 0, 0
	for seed := range uint64(60) {
		r := rand.New(rand.NewPCG(seed, 5))
		arrivals := someArrivals(r)
		together, blocks := 1+r.IntN(5), 5+r.IntN(20)
		model.Steps, model.Rows = 0, 0
		s := engine.Tiny
		line := schedule.New(model, memory.NewPool(s.Layers, s.Keys*s.HeadWidth, blockSize, blocks),
			schedule.Settings{Together: together, Threads: 1})
		ours := newEngineLine(together, blocks)
		cells := 0 // rows if every token were calculated once
		for step, next := 0, 0; next < len(arrivals) || line.Len() > 0; step++ {
			for ; next < len(arrivals) && arrivals[next].step <= step; next++ {
				a := arrivals[next]
				if err := line.Add(schedule.Request{ID: next + 1, Question: a.question, Length: a.length}); err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
				ours.add(&engineRequest{known: slices.Clone(a.question), question: len(a.question),
					want: len(a.question) + a.length, out: make(chan wire.Token, a.length)})
				cells += len(a.question) + a.length - 1
			}
			if line.Len() == 0 {
				continue
			}
			_, parts, err := line.Step()
			if err != nil {
				t.Fatalf("seed %d, step %d: %v", seed, step, err)
			}
			planned := planOf(ours)
			ours.step()
			if !slices.Equal(planned, parts) || ours.said.Pushed != line.Pushed ||
				ours.said.Rows != model.Rows || ours.said.Steps != model.Steps {
				t.Fatalf("seed %d, step %d, together %d, blocks %d:\nfake %v, %+v\nreal %v, pushed %d, rows %d, steps %d",
					seed, step, together, blocks, planned, ours.said, parts, line.Pushed, model.Rows, model.Steps)
			}
		}
		pushedInAll += ours.said.Pushed
		if ours.said.Pushed == 0 {
			foundInAll += cells - ours.said.Rows
		}
	}
	// Else the runs did not try what they are for.
	if pushedInAll < 20 || foundInAll < 16*blockSize {
		t.Errorf("%d push-outs and %d rows found in all", pushedInAll, foundInAll)
	}
}

// planOf is the plan of the next step, worked out on a copy of the books.
func planOf(l *engineLine) (parts []schedule.Part) {
	copied, blockOf := *l, map[*engineBlock]*engineBlock{}
	clone := func(b *engineBlock) *engineBlock {
		if blockOf[b] == nil {
			c := *b
			blockOf[b] = &c
		}
		return blockOf[b]
	}
	copied.blocks, copied.free, copied.line = nil, nil, nil
	for _, b := range l.blocks {
		copied.blocks = append(copied.blocks, clone(b))
	}
	for _, b := range l.free {
		copied.free = append(copied.free, clone(b))
	}
	for _, r := range l.line {
		c := *r
		c.held = nil
		for _, b := range r.held {
			c.held = append(c.held, clone(b))
		}
		copied.line = append(copied.line, &c)
	}
	for _, p := range copied.plan() {
		parts = append(parts, schedule.Part{ID: p.r.id, Position: p.r.next, Rows: p.rows})
	}
	return parts
}

func TestEngineSizesAreTheRealOnes(t *testing.T) {
	if s := engine.SmolLM2; enginePositions != s.Positions || engineVocabulary != s.Vocabulary || blockSize != 16 {
		t.Errorf("%d positions and %d tokens, the model has %d and %d", enginePositions, engineVocabulary, s.Positions, s.Vocabulary)
	}
}
