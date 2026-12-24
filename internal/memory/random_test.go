// Random orders of Share, Take, Fill and Stop by several requests whose tokens
// begin alike, on a pool too small for all of them. After every operation the
// books are checked, and every finished block that somebody holds still has the
// numbers of exactly its request's beginning. It does not try what is refused.
//
// The seed is printed when the test fails, and with -v. To run the same again:
//
//	go test ./internal/memory -run '^TestRandomOrders$' -args -seed=NUMBER
package memory

import (
	"flag"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

var seed = flag.Uint64("seed", 0, "seed of the random orders; 0 picks one")

const (
	perBlock = 2
	longest  = 4 // blocks of one request
)

type asker struct {
	tokens []int
	held   Holder
}

type orders struct {
	rng                             *rand.Rand
	pool                            *Pool
	askers                          [4]asker
	shared, retaken, halfway, waits int
}

// question shares a random number of tokens with every other one.
func (o *orders) question() []int {
	out := []int{1, 2, 3, 4, 5, 6, 7, 8}
	for i := o.rng.IntN(len(out) + 1); i < len(out); i++ {
		out[i] = 10 + o.rng.IntN(2)
	}
	return out
}

// grow does what a request does to get its next block.
func (o *orders) grow(a *asker) {
	end := (len(a.held.Blocks) + 1) * perBlock
	label := a.tokens[:end]
	switch b := o.pool.Find(label); {
	case b != nil && b.Filling():
		o.waits++
	case b != nil:
		o.pool.Share(&a.held, b, label)
		o.shared++
	case o.pool.Next() != nil:
		if o.pool.Next().label != nil {
			o.retaken++
		}
		o.pool.Take(&a.held, o.pool.Next(), label)
	}
}

// move does one thing that the model allows to one request.
func (o *orders) move() {
	a := &o.askers[o.rng.IntN(len(o.askers))]
	holds := len(a.held.Blocks) > 0
	switch {
	case holds && o.rng.IntN(5) == 0:
		if a.held.filling {
			o.halfway++
		}
		o.pool.Stop(&a.held)
		if o.rng.IntN(2) == 0 {
			a.tokens = o.question()
		}
	case a.held.filling:
		// What a filled block holds names the beginning it was calculated from.
		keys, _ := a.held.Blocks[len(a.held.Blocks)-1].At(0, 0)
		for i, token := range a.tokens[:len(a.held.Blocks)*perBlock] {
			keys[i] = float32(token)
		}
		o.pool.Fill(&a.held)
	case len(a.held.Blocks) < longest:
		o.grow(a)
	}
}

// wrong says which held block does not hold its request's own beginning.
func (o *orders) wrong() (request, block int, found bool) {
	for n, a := range o.askers {
		for i, b := range a.held.Blocks {
			if a.held.filling && i == len(a.held.Blocks)-1 {
				continue
			}
			keys, _ := b.At(0, 0)
			var got []int
			for _, k := range keys[:(i+1)*perBlock] {
				got = append(got, int(k))
			}
			if !slices.Equal(got, a.tokens[:(i+1)*perBlock]) {
				return n, i, true
			}
		}
	}
	return 0, 0, false
}

func TestRandomOrders(t *testing.T) {
	from := *seed
	if from == 0 {
		from = uint64(time.Now().UnixNano())
	}
	t.Logf("seed %d", from)
	// 8 keys, one for each token of the longest label.
	o := &orders{rng: rand.New(rand.NewPCG(from, 0)), pool: NewPool(1, longest*perBlock, perBlock, 7)}
	var holders []*Holder
	for n := range o.askers {
		o.askers[n].tokens = o.question()
		holders = append(holders, &o.askers[n].held)
	}
	for step := range 20000 {
		o.move()
		if err := o.pool.Check(holders); err != nil {
			t.Fatalf("seed %d, step %d: %v", from, step, err)
		}
		if n, i, found := o.wrong(); found {
			t.Fatalf("seed %d, step %d: block %d of request %d holds another beginning", from, step, i, n)
		}
	}
	if o.shared == 0 || o.retaken == 0 || o.halfway == 0 || o.waits == 0 {
		t.Fatalf("seed %d tested too little: %d shared, %d taken from another label, %d stopped half way, %d waits",
			from, o.shared, o.retaken, o.halfway, o.waits)
	}
}
