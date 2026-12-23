package fake

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// ruleAnswer is the right answer, worked out without any scheduler.
func ruleAnswer(question []int, length int) []int {
	all := slices.Clone(question)
	for range length {
		all = append(all, next(all))
	}
	return all[len(question):]
}

// questions returns n different questions of 1 to longest tokens.
func questions(n, longest int) [][]int {
	var all [][]int
	for i := range n {
		var q []int
		for j := range 1 + (i*3)%longest {
			q = append(q, (i*101+j*7+1)%vocabulary)
		}
		all = append(all, q)
	}
	return all
}

// seen is what a test counted for itself by looking at the scheduler between calls.
type seen struct{ calls, steps, read, written, pushed, lost int }

// drive makes calls until nothing is left, and checks every one of them.
func drive(t *testing.T, c *core, count *seen) {
	t.Helper()
	for turns := 0; len(c.waiting)+len(c.running) > 0; turns++ {
		if turns > 100000 {
			t.Fatal("the scheduler does not finish")
		}
		step(t, c, count)
	}
}

func step(t *testing.T, c *core, count *seen) []*request {
	t.Helper()
	held := map[*request]int{}
	for _, r := range c.running {
		held[r] = r.inMemory
	}
	got := c.turn()
	calculated, total := 0, 0
	for _, r := range c.running {
		if r.inMemory < held[r] {
			count.pushed, count.lost = count.pushed+1, count.lost+held[r]
		}
		calculated += max(0, r.inMemory-held[r])
		total += r.inMemory
	}
	for _, r := range got {
		if r.done() { // it has left, and its memory with it
			calculated += len(r.tokens) - 1 - held[r]
			count.written += r.want
		}
	}
	if calculated > 0 {
		count.calls++
		count.steps += (calculated + c.limit - 1) / c.limit
	}
	if total > c.memory || len(c.running) > c.slots {
		t.Fatalf("%d tokens in a memory of %d, %d requests in %d slots", total, c.memory, len(c.running), c.slots)
	}
	return got
}

func check(t *testing.T, c *core, count seen) {
	t.Helper()
	got := seen{c.calls, c.steps, c.read, c.written, c.pushed, c.lost}
	if got != count {
		t.Errorf("the scheduler counted %+v, the test counted %+v", got, count)
	}
}

func TestScheduler(t *testing.T) {
	const length = 40
	asked := questions(8, 5)
	read := 0
	for _, q := range asked {
		read += len(q)
	}
	cases := []struct {
		name                 string
		slots, memory, limit int
		calls                int // 0: not known in advance
		pushes               bool
	}{
		{"together", 8, 4096, 512, length, false},
		{"one token in each step", 8, 4096, 1, length, false},
		{"steps of three", 8, 4096, 3, length, false},
		{"two slots", 2, 4096, 512, 4 * length, false},
		{"alone", 1, 4096, 512, 8 * length, false},
		{"little memory", 8, 200, 512, 0, true},
		{"little memory, one token in each step", 8, 200, 1, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &core{slots: tc.slots, memory: tc.memory, limit: tc.limit}
			var all []*request
			for _, q := range asked {
				all = append(all, newRequest(q, length))
				c.add(all[len(all)-1])
			}
			count := seen{read: read}
			drive(t, c, &count)
			check(t, c, count)
			for i, r := range all {
				if !slices.Equal(r.answer(), ruleAnswer(asked[i], length)) {
					t.Errorf("question %d: got %v", i, r.answer())
				}
			}
			if tc.calls != 0 && c.calls != tc.calls {
				t.Errorf("%d calls, want %d", c.calls, tc.calls)
			}
			if (c.pushed > 0) != tc.pushes || tc.pushes && c.lost <= 5*c.pushed {
				t.Errorf("pushed %d, lost %d", c.pushed, c.lost)
			}
		})
	}
}

// Requests that arrive and leave at any moment must not break the sums.
func TestSchedulerRandomOrders(t *testing.T) {
	seed := rand.Uint64()
	t.Logf("seed %d", seed)
	for round := range 400 {
		rng := rand.New(rand.NewPCG(seed, uint64(round)))
		c := &core{slots: 1 + rng.IntN(5), memory: 30 + rng.IntN(100), limit: 1 + rng.IntN(8)}
		asked := questions(2+rng.IntN(8), 6)
		var all, live []*request
		var count seen
		peak := map[*request]int{} // most of each question ever calculated
		for len(all) < len(asked) || len(c.waiting)+len(c.running) > 0 {
			if len(all) < len(asked) && rng.IntN(5) == 0 {
				r := newRequest(asked[len(all)], 1+rng.IntN(20))
				all, live = append(all, r), append(live, r)
				c.add(r)
			}
			if len(live) > 0 && rng.IntN(40) == 0 {
				i := rng.IntN(len(live))
				r := live[i]
				if !r.done() { // count what a leaving request had written
					count.written += len(r.answer())
				}
				c.drop(r)
				live = slices.Delete(live, i, i+1)
			}
			before := slices.Clone(c.running)
			left := step(t, c, &count) // one that came and went in one call
			for _, r := range slices.Concat(before, c.running, left) {
				peak[r] = max(peak[r], min(r.inMemory, r.question))
			}
		}
		count.read = 0
		for _, r := range all {
			count.read += peak[r]
			if !slices.Equal(r.answer(), ruleAnswer(r.tokens[:r.question], len(r.answer()))) {
				t.Fatalf("round %d: wrong answer %v", round, r.answer())
			}
		}
		check(t, c, count)
		if t.Failed() {
			t.Fatalf("round %d", round)
		}
	}
}
