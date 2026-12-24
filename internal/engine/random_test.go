// This file holds the project's promise against the engine: a request gives the
// same bits whoever is answered beside it. Each round makes a few requests of
// random tokens, some of them nearly alike, takes every one alone, one row at a
// time, and then all of them together: in steps of random size and order, with
// random threads, with blocks from one shared pool that are thrown away and taken
// again. Every row that asks for scores must give the fingerprint it gave alone.
//
// TestSameBitsInAnyGroup asks the same of a few chosen groups. This test varies
// who is in a step, how many, in what order, on how many threads and in whose old
// blocks. If it were wrong, a mistake that shows only in some of those groups
// could pass.
//
// The seed is printed when the test fails, and with -v. To run the same requests
// and steps again:
//
//	go test ./internal/engine -run '^TestRandomGroups$' -args -seed=NUMBER
//
// -rounds=NUMBER after -args makes more rounds, or fewer: at least 20, because
// a few small ones can hold less than the test asks for.
package engine_test

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/answer"
	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

var (
	seed   = flag.Uint64("seed", 0, "seed of the random groups; 0 picks one")
	rounds = flag.Int("rounds", 30, "rounds of the random groups")
)

// A round has 4 requests of about 24 tokens on average, and compares more than
// half of the rows it reads, the ones read again too: more than 80 a round, most
// of them in a step that has two requests or more and runs on two threads or
// more. A run that compared fewer such rows than this a round on average did not
// do its work: rows compared one request or one thread at a time do not count.
const leastPerRound = 30

// request is one of the requests of a group, and how far the group has read it.
type request struct {
	tokens []int
	alone  []string // fingerprint of the scores at each position, taken alone
	blocks []*memory.Block
	read   int // positions whose keys and values are in the blocks
}

// seen counts what the rounds went through, to fail a test that tested nothing.
type seen struct {
	rows, compared  int
	inGroups        int // compared in a step of two requests or more and two threads or more
	largest         int // most rows in one step
	thrown          int // requests that gave their blocks back and started again
	together, mixed int // steps with two requests; with rows that ask and rows that do not
	newOwner        int // blocks whose memory was another request's before
}

// group is one round: its requests, their one pool, and who had which memory.
type group struct {
	file     []byte // of the model
	rng      *rand.Rand
	model    *engine.Model
	pool     *memory.Pool
	requests []*request
	owner    map[*float32]int // first number of a block's memory: the request that had it
	seen     *seen
}

func TestRandomGroups(t *testing.T) {
	file, err := os.ReadFile("../../reference/tiny/model.safetensors")
	if err != nil {
		t.Fatal(err)
	}
	m, err := engine.Load(file, engine.Tiny)
	if err != nil {
		t.Fatal(err)
	}
	from := *seed
	if from == 0 {
		from = uint64(time.Now().UnixNano())
	}
	t.Logf("seed %d", from)
	rng := rand.New(rand.NewPCG(from, 0))

	var total seen
	for round := range *rounds {
		size := []int{1, 3, 16}[rng.IntN(3)]
		g := newGroup(t, file, rng, m, size, &total)
		for step := 0; g.unfinished(); step++ {
			if problem := g.step(t, step == 0); problem != "" {
				t.Fatalf("seed %d, round %d, step %d, blocks of %d: %s", from, round, step, size, problem)
			}
		}
	}
	t.Logf("%d rounds: %+v", *rounds, total)
	if total.inGroups < leastPerRound*(*rounds) || total.thrown == 0 || total.together == 0 ||
		total.mixed == 0 || total.newOwner == 0 || total.largest <= 32 {
		t.Fatalf("seed %d: %d rounds tested too little: %+v, want at least %d compared in groups, a step over 32 rows and no 0",
			from, *rounds, total, leastPerRound*(*rounds))
	}
}

// newGroup makes the requests and takes each one alone. The pool they share has
// just enough blocks for all of them, so one that is not given back is missed.
func newGroup(t *testing.T, file []byte, rng *rand.Rand, m *engine.Model, size int, total *seen) *group {
	g := &group{file: file, rng: rng, model: m, owner: map[*float32]int{}, seen: total}
	limit := 0
	for n := range 2 + rng.IntN(5) {
		tokens := g.tokens(n)
		r := &request{tokens: tokens, alone: alone(t, file, tokens)}
		// The yardstick itself has to stand still.
		for position, again := range alone(t, file, tokens) {
			if again != r.alone[position] {
				t.Fatalf("alone, twice: position %d of %v gave %s and then %s", position, tokens, r.alone[position], again)
			}
		}
		g.requests = append(g.requests, r)
		limit += (len(tokens) + size - 1) / size
	}
	g.pool = pool(size, limit)
	return g
}

func (g *group) unfinished() bool {
	for _, r := range g.requests {
		if r.read < len(r.tokens) {
			return true
		}
	}
	return false
}

func (g *group) giveBack(r *request) {
	for _, b := range r.blocks {
		g.pool.Give(b)
	}
	r.blocks, r.read = nil, 0
}

// rows picks what goes into the next step: 0 to 8 tokens of each request, the
// requests in random order. of[i] is the request of rows[i]. The first step of a
// round takes 8 of each: left to chance, the largest groups would hardly happen,
// and a mistake that needs many rows would pass. For the same reason every row
// asks for scores in a quarter of the steps, and in half of the first ones, which
// are the large ones. In the others each row asks with a chance of one half.
func (g *group) rows(t *testing.T, first bool) (rows []engine.Row, of []*request) {
	everyRowAsks := g.rng.IntN(4) == 0 || first && g.rng.IntN(2) == 0
	// All that start again give their blocks back before anyone takes one, so
	// that they can pass to another request.
	for _, r := range g.requests {
		if r.read > 0 && r.read < len(r.tokens) && g.rng.IntN(8) == 0 {
			g.giveBack(r)
			g.seen.thrown++
		}
	}
	for _, n := range g.rng.Perm(len(g.requests)) {
		r := g.requests[n]
		if r.read == len(r.tokens) {
			continue // finished, and its blocks are back in the pool
		}
		tokens := g.rng.IntN(9)
		if first {
			tokens = 8
		}
		end := min(r.read+tokens, len(r.tokens))
		for len(r.blocks)*g.pool.Positions < end {
			g.take(t, n)
		}
		for position := r.read; position < end; position++ {
			rows = append(rows, engine.Row{Token: r.tokens[position], Position: position,
				Blocks: r.blocks, WantScores: everyRowAsks || g.rng.IntN(2) == 0})
			of = append(of, r)
		}
	}
	// Step stores every row before any row reads, so it promises the same for any
	// order, also with a request's later position before its earlier one. In half
	// of the steps every row goes to a random place.
	if g.rng.IntN(2) == 0 {
		g.rng.Shuffle(len(rows), func(i, j int) {
			rows[i], rows[j] = rows[j], rows[i]
			of[i], of[j] = of[j], of[i]
		})
	}
	return rows, of
}

func (g *group) take(t *testing.T, n int) {
	b := g.pool.Take()
	if b == nil {
		t.Fatalf("no block left of %d: one was not given back", g.pool.Limit)
	}
	keys, _ := b.At(0, 0)
	if before, ok := g.owner[&keys[0]]; ok && before != n {
		g.seen.newOwner++
	}
	g.owner[&keys[0]] = n
	g.requests[n].blocks = append(g.requests[n].blocks, b)
}

// step runs one step and compares it with the requests alone. It says what is
// wrong, or nothing.
func (g *group) step(t *testing.T, first bool) string {
	rows, of := g.rows(t, first)
	threads := 1 + g.rng.IntN(8)
	scores, err := g.model.Step(rows, threads)
	if err != nil {
		return fmt.Sprintf("%d rows on %d threads: %v", len(rows), threads, err)
	}
	two := g.count(rows, of)
	for i, row := range rows {
		where := fmt.Sprintf("row %d of %d, position %d, %d threads", i, len(rows), row.Position, threads)
		switch r := of[i]; {
		case !row.WantScores && scores[i] != nil:
			return where + ": scores for a row that did not ask"
		case !row.WantScores:
		case len(scores[i]) != engine.Tiny.Vocabulary:
			return fmt.Sprintf("%s: %d scores, want %d", where, len(scores[i]), engine.Tiny.Vocabulary)
		case answer.Fingerprint(scores[i]) != r.alone[row.Position]:
			return fmt.Sprintf("%s: fingerprint %s, alone %s, request %v",
				where, answer.Fingerprint(scores[i]), r.alone[row.Position], r.tokens)
		default:
			g.seen.compared++
			if two && threads > 1 {
				g.seen.inGroups++
			}
		}
	}
	for _, r := range g.requests {
		for _, of := range of {
			if of == r {
				r.read++
			}
		}
		if r.read == len(r.tokens) && r.blocks != nil {
			g.giveBack(r)
			r.read = len(r.tokens) // it is finished, and stays so
		}
	}
	return ""
}

// count notes what kind of step this is, and says if two requests are in it.
func (g *group) count(rows []engine.Row, of []*request) (two bool) {
	asks, not := false, false
	for i, row := range rows {
		two = two || of[i] != of[0]
		asks = asks || row.WantScores
		not = not || !row.WantScores
	}
	g.seen.rows += len(rows)
	g.seen.largest = max(g.seen.largest, len(rows))
	if two {
		g.seen.together++
	}
	if asks && not {
		g.seen.mixed++
	}
	return two
}
