package schedule

import (
	"flag"
	"math/rand/v2"
	"testing"
)

var seed = flag.Uint64("schedule-seed", 0, "the seed of TestSomeRandomLines, 0 for a new one")

// A few random lines, all there from the start. The thorough random test, with
// arrivals and the log's rules, is TestRandomLine; this one also has steps with
// no limit of rows.
func TestSomeRandomLines(t *testing.T) {
	s := *seed
	if s == 0 {
		s = rand.Uint64()
	}
	t.Logf("-schedule-seed=%d", s)
	rng, m := rand.New(rand.NewPCG(s, 0)), tiny(t)
	for range 15 {
		size := []int{1, 3, 8, 16}[rng.IntN(4)]
		var all []Request
		need := 0
		for id := range 2 + rng.IntN(5) {
			// A common beginning, cut somewhere, and now and then one other token.
			q := tokens(5, 1+rng.IntN(40))
			if rng.IntN(3) == 0 {
				q[rng.IntN(len(q))] = rng.IntN(64)
			}
			r := Request{ID: id, Question: q, Length: 1 + rng.IntN(12)}
			all = append(all, r)
			need = max(need, (len(q)+r.Length-1+size-1)/size)
		}
		settings := Settings{Together: 1 + rng.IntN(8), Rows: rng.IntN(30), Threads: 1 + rng.IntN(2)}
		blocks := need + rng.IntN(need+1)
		run(t, m, pool(size, blocks), settings, all)
		if t.Failed() {
			t.Fatalf("size %d, %d blocks, %+v", size, blocks, settings)
		}
	}
}
