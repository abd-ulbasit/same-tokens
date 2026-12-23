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
type seen struct{ calls, steps, read, written, pushed, lost, busy int }

// drive makes calls until nothing is left, and checks every one of them. It
// returns how many requests the steps held, added up.
func drive(t *testing.T, c *core, count *seen) (inSteps int) {
	t.Helper()
	for turns := 0; c.hasWork(); turns++ {
		if turns > 100000 {
			t.Fatal("the scheduler does not finish")
		}
		_, n := step(t, c, count)
		inSteps += n
	}
	return inSteps
}

// step makes one call. It returns the requests that got a token, and how many
// requests each step of the call held, added up.
func step(t *testing.T, c *core, count *seen) (got []*request, inSteps int) {
	t.Helper()
	// Who holds a slot during the call, oldest first.
	free := min(c.slots-len(c.running), len(c.waiting))
	slots := slices.Concat(c.running, c.waiting[:free])
	held := map[*request]int{}
	for _, r := range slots {
		held[r] = r.inMemory
	}
	got = c.turn()
	// A call takes one token of each that holds memory, then all of the others.
	var holders, readers []*request
	total := 0
	for i, r := range slots {
		now, before := r.inMemory, held[r]
		if now < before {
			if i == 0 {
				t.Fatal("the oldest request was pushed out")
			}
			count.pushed, count.lost = count.pushed+1, count.lost+before
			continue
		}
		if r.done() && slices.Contains(got, r) { // it has left, and its memory with it
			now = len(r.tokens) - 1
			count.written += r.want
		} else {
			total += now
		}
		switch {
		case now == before:
		case before > 0:
			holders = append(holders, r)
		default:
			for range now {
				readers = append(readers, r)
			}
		}
	}
	if batch := append(holders, readers...); len(batch) > 0 {
		count.calls++
		count.busy += len(slots)
		for one := range slices.Chunk(batch, c.limit) {
			count.steps++
			inSteps += len(slices.Compact(slices.Clone(one)))
		}
	}
	if total > c.memory || len(c.running) > c.slots {
		t.Fatalf("%d tokens in a memory of %d, %d requests in %d slots", total, c.memory, len(c.running), c.slots)
	}
	return got, inSteps
}

// atLeast is the tool's bound on requests per step, which it works out from the
// counters alone. It must never be above what the steps really held.
func atLeast(t *testing.T, c *core, inSteps int) {
	t.Helper()
	if c.calls == 0 {
		return
	}
	bound := float64(c.written) / (float64(c.calls) + float64(c.read+c.written+c.lost)/float64(c.limit))
	if truth := float64(inSteps) / float64(c.steps); bound > truth {
		t.Errorf("at least %.3f requests per step, but there were %.3f", bound, truth)
	}
}

func check(t *testing.T, c *core, count seen) {
	t.Helper()
	got := seen{c.calls, c.steps, c.read, c.written, c.pushed, c.lost, c.busy}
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
			atLeast(t, c, drive(t, c, &count))
			check(t, c, count)
			// llama.cpp counts every request that has a slot, a paused one too.
			i := slices.IndexFunc(c.metrics(), func(m metric) bool { return m.name == "n_busy_slots_per_decode" })
			if want := float64(count.busy) / float64(count.calls); c.metrics()[i].value != want {
				t.Errorf("busy slots %v, want %v", c.metrics()[i].value, want)
			}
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
		inSteps := 0
		dropped := map[*request]int{} // how long the answer was
		peak := map[*request]int{}    // most of each question ever calculated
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
				dropped[r] = len(r.answer())
				live = slices.Delete(live, i, i+1)
			}
			before := slices.Clone(c.running)
			left, n := step(t, c, &count) // left: also one that came and went in one call
			inSteps += n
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
		atLeast(t, c, inSteps)
		for r, n := range dropped {
			if len(r.answer()) != n {
				t.Errorf("a dropped request went from %d tokens to %d", n, len(r.answer()))
			}
		}
		if t.Failed() {
			t.Fatalf("round %d", round)
		}
	}
}

// A request that is dropped before it has a slot never gets one.
func TestDropWhileWaiting(t *testing.T) {
	c := &core{slots: 1, memory: 100, limit: 8}
	first, second, third := newRequest([]int{1}, 4), newRequest([]int{2}, 4), newRequest([]int{3}, 4)
	for _, r := range []*request{first, second, third} {
		c.add(r)
	}
	c.turn()
	c.drop(second)
	for c.hasWork() {
		c.turn()
	}
	if len(first.answer()) != 4 || len(second.answer()) != 0 || len(third.answer()) != 4 {
		t.Errorf("answers of %d, %d and %d tokens", len(first.answer()), len(second.answer()), len(third.answer()))
	}
}

// A younger question does not go ahead of an older one that is waiting for room,
// also when the younger one would fit. The older one could wait for ever.
func TestNoOvertaking(t *testing.T) {
	c := &core{slots: 3, memory: 13, limit: 8}
	first := newRequest([]int{1}, 10)
	long := newRequest(make([]int, 12), 1) // it needs 13, and 12 are free beside first
	short := newRequest([]int{2}, 2)
	for _, r := range []*request{first, long, short} {
		c.add(r)
	}
	for c.hasWork() {
		c.turn()
		if len(short.answer()) > 0 && len(long.answer()) == 0 {
			t.Fatal("the younger question went ahead")
		}
	}
	if len(long.answer()) != 1 || len(short.answer()) != 2 {
		t.Errorf("answers of %d and %d tokens", len(long.answer()), len(short.answer()))
	}
}

// Two answers of 4 tokens to questions of 1 hold 8 tokens at their largest.
func TestMemoryThatIsJustEnough(t *testing.T) {
	for memory, pushes := range map[int]bool{8: false, 7: true} {
		c := &core{slots: 2, memory: memory, limit: 8}
		c.add(newRequest([]int{1}, 4))
		c.add(newRequest([]int{2}, 4))
		for c.hasWork() {
			c.turn()
		}
		if (c.pushed > 0) != pushes {
			t.Errorf("memory %d: pushed %d", memory, c.pushed)
		}
	}
}
