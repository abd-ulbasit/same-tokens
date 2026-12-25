package schedule

// The thorough random test of the line of requests.
//
// For the owner: it makes up rounds of a few questions that begin alike (some go
// on where another one's answer did, take that answer up, or ask the same
// again), gives each a temperature and a seed, lets them arrive at random times,
// and answers them on the small made-up model with too little memory for
// everyone, so that they wait, share blocks and push each other out. It shows
// that in these rounds every token and every fingerprint is the one the question
// gets when it is asked alone at its temperature and with its seed, one row at a
// time and not through the line; that a request made of an earlier question and
// the start of its answer gets the rest of that answer; that the numbers it has
// stored are those of alone, after every step and bit for bit; that a finished
// block keeps its numbers, bit for bit, while somebody holds it; that nobody
// calculates in a block that another holds; that the judge of the log accepts
// what the line says it did, with counts that agree with what the test saw for
// itself; and that Line.Pushed is exactly the times somebody lost blocks. It
// also fails if nothing happened.
//
// What it does not show: anything about the real model, or about another type
// of processor. It tries the orders it drew, not every order. The judge's counts
// are compared, the judge itself is not tested here. It does not try requests
// that are refused: the lines by hand do.
//
// Both sides, alone and the line, calculate with engine.Step, the sums, the
// memory blocks and answer's choice of token and fingerprint. A mistake in one
// of those is on both sides and is not seen here. The engine is held against the
// outside reference by TestLayerValues in internal/engine; the blocks and the
// choice have the tests of internal/memory and internal/answer.

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/report"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

var seed = flag.Uint64("schedule-seed", 0, "the seed of the random lines, 0 for a new one")

// The numbers of the note on J6 in docs/milestones/3-interfaces.md.
const (
	rounds          = 50
	mostRounds      = 200
	countRounds     = 5
	mostCountRounds = 50
	longestAsked    = 64
	longestReply    = 20
	lastArrival     = 29
	mostTogether    = 8
	mostRows        = 40
	mostThreads     = 4
	earlyTokens     = 20 // the one changed token is among so many of the first
	continued       = 4  // one question in so many goes on where another one's answer did
)

type round struct {
	positions, blocks int
	settings          Settings
	requests          []Request // the ID is the number of the question, from 1
	arrives           []int     // the step before which each joins the line
	alone             []lone    // what each gives when it is asked alone
	from              []int     // whose answer each takes up, -1 for most
}

func randomRound(t *testing.T, m *engine.Model, rng *rand.Rand) round {
	r := round{positions: []int{1, 3, 8, 16}[rng.IntN(4)]}
	common := make([]int, longestAsked)
	for i := range common {
		common[i] = rng.IntN(engine.Tiny.Vocabulary)
	}
	largest, all := 0, 0
	requests := 2 + rng.IntN(7) // drawn once: 2 to 8, each as often
	for id := 1; id <= requests; id++ {
		q := Request{ID: id, Question: randomQuestion(rng, common, r.positions), Length: 1 + rng.IntN(longestReply),
			Temperature: temperature(rng), Seed: rng.Uint64()}
		// 0 is a seed like any other, and a draw of 64 bits never gives it.
		if rng.IntN(8) == 0 {
			q.Seed = 0
		}
		r.from = append(r.from, related(rng, r, id-1, &q))
		r.alone = append(r.alone, aloneKept(t, m, q))
		need := (len(q.Question) + q.Length - 1 + r.positions - 1) / r.positions
		largest, all = max(largest, need), all+need
		r.requests = append(r.requests, q)
		r.arrives = append(r.arrives, rng.IntN(lastArrival+1))
	}
	// Between what the largest needs and what all need, more often near the first:
	// with a draw that is even over the whole range, a run of all rounds could see
	// no push-out in an answer, and fail though nothing is wrong.
	r.blocks = largest + rng.IntN((all-largest)/(1+rng.IntN(4))+1)
	r.settings = Settings{Together: 1 + rng.IntN(mostTogether), Rows: rng.IntN(mostRows + 1), // 0: no limit
		Threads: 1 + rng.IntN(mostThreads)}
	return r
}

// randomQuestion begins like the others of its round: it is the common beginning
// cut somewhere, or leaves it at some place, or differs from it in one early
// token. One in three is a whole number of blocks long.
func randomQuestion(rng *rand.Rand, common []int, positions int) []int {
	n := 1 + rng.IntN(longestAsked)
	if rng.IntN(3) == 0 {
		n = positions * (1 + rng.IntN(longestAsked/positions))
	}
	q := slices.Clone(common[:n])
	other := func(token int) int {
		return (token + 1 + rng.IntN(engine.Tiny.Vocabulary-1)) % engine.Tiny.Vocabulary
	}
	switch rng.IntN(3) {
	case 0:
		for i := rng.IntN(n); i < n; i++ {
			q[i] = other(q[i])
		}
	case 1:
		i := rng.IntN(min(n, earlyTokens))
		q[i] = other(q[i])
	}
	return q
}

// goingOn is an earlier question of the round with the start of its answer, and
// sometimes one token more: the next turn of a talk. It reads tokens that the
// earlier one may be writing at that moment, or has left in free blocks.
func goingOn(rng *rand.Rand, r round) []int {
	j := rng.IntN(len(r.requests))
	answer := r.alone[j].tokens
	q := append(slices.Clone(r.requests[j].Question), answer[:rng.IntN(len(answer)+1)]...)
	if rng.IntN(2) == 0 {
		q = append(q, rng.IntN(engine.Tiny.Vocabulary))
	}
	return q[:min(len(q), longestAsked)]
}

// seededRounds gives the numbers to draw from. The seed is logged, so every
// failure shows how to run the same rounds again.
func seededRounds(t *testing.T) (*rand.Rand, uint64) {
	s := *seed
	if s == 0 {
		s = rand.Uint64()
	}
	t.Logf("to run the same again: go test ./internal/schedule -run '^%s$' -args -schedule-seed=%d", t.Name(), s)
	return rand.New(rand.NewPCG(s, 0)), s
}

// A test that fails now and then without a mistake is a bug. A seed can draw
// rounds in which something this test wants to see never happens, so after the
// rounds of the design it goes on until it has seen all of it. Every round is
// compared in full, so more rounds never hide a failure. The pull request that
// added this test says how often the rounds of the design alone missed something.
func TestRandomLine(t *testing.T) {
	rng, s := seededRounds(t)
	m := tiny(t)
	var total happened
	n := 0
	for ; n < rounds || (n < mostRounds && len(total.missing()) > 0); n++ {
		r := randomRound(t, m, rng)
		where := fmt.Sprintf("seed %d, round %d (%d blocks of %d, %+v)", s, n, r.blocks, r.positions, r.settings)
		got := play(t, m, r, where)
		sameAsAlone(t, r, got, where)
		got.carried = carriedOn(t, r, got, where)
		got.apart = apart(r, got)
		got.seedZero = seedZero(r)
		judged(t, r, got, where)
		total.add(got.happened)
	}
	t.Logf("%d rounds: %+v", n, total)
	for _, what := range total.missing() {
		t.Errorf("seed %d: in %d rounds there was no %s: too little was tested", s, n, what)
	}
}

// happened is what was seen from outside, of one round or of many.
type happened struct {
	steps, rows, again, crowded int // as in verdict.Seen; steps are those with rows
	shared, found               int // blocks jumped over: never calculated by it, or its own
	pushed, pushedInAnswer      int
	waits                       int // a request that runs, in a step with room, for a block that is being filled
	cut                         int // parts that the row limit ended
	sharedAfterPush             int
	pushedByChance              int // push-outs in an answer at a temperature above 0
	// Worked out after a round, by apart and carriedOn.
	apart, carried, seedZero int
}

func (h *happened) add(o happened) {
	h.steps, h.rows = h.steps+o.steps, h.rows+o.rows
	h.again, h.crowded = h.again+o.again, h.crowded+o.crowded
	h.shared, h.found = h.shared+o.shared, h.found+o.found
	h.pushed, h.pushedInAnswer = h.pushed+o.pushed, h.pushedInAnswer+o.pushedInAnswer
	h.waits, h.cut = h.waits+o.waits, h.cut+o.cut
	h.sharedAfterPush += o.sharedAfterPush
	h.pushedByChance += o.pushedByChance
	h.apart, h.carried = h.apart+o.apart, h.carried+o.carried
	h.seedZero += o.seedZero
}

// missing names what has to happen in a run of TestRandomLine and has not.
func (h happened) missing() (out []string) {
	for _, seen := range []struct {
		times int
		what  string
	}{
		{h.pushedInAnswer, "push-out in an answer"}, {h.shared, "shared block"},
		{h.waits, "wait for a block that another fills"}, {h.cut, "part cut by the row limit"},
		{h.sharedAfterPush, "block shared after a push-out"},
		{h.pushedByChance, "push-out of a request at a temperature above 0 after its first new token"},
		{h.apart, "two requests with shared blocks and different seeds that chose different tokens"},
		{h.carried, "answer carried on at a temperature above 0"},
		{h.seedZero, "request with seed 0 at a temperature above 0"},
	} {
		if seen.times == 0 {
			out = append(out, seen.what)
		}
	}
	return out
}

func sameAsAlone(t *testing.T, r round, got played, where string) {
	t.Helper()
	for i, q := range r.requests {
		want, a := r.alone[i], got.run.Answers[i]
		if !slices.Equal(a.Tokens, want.tokens) || !slices.Equal(a.Fingerprints, want.fingerprints) {
			t.Fatalf("%s: question %d: tokens %v, fingerprints %v; alone %v, %v",
				where, q.ID, a.Tokens, a.Fingerprints, want.tokens, want.fingerprints)
		}
	}
}

// judged gives the log to the judge, and holds what it works out against what
// was seen from outside. The judge can miss a push-out, and then also what was
// jumped over after it, so those counts may be lower, never higher.
func judged(t *testing.T, r round, got played, where string) {
	t.Helper()
	asked := verdict.Asked{Arrives: r.arrives, Positions: r.positions}
	for _, q := range r.requests {
		asked.Questions = append(asked.Questions, q.Question)
		asked.Lengths = append(asked.Lengths, q.Length)
	}
	seen, err := verdict.Steps(asked, got.run)
	if err != nil {
		t.Fatalf("%s: the judge refuses the log: %v", where, err)
	}
	h := got.happened
	exact := [][2]int{{seen.Steps, h.steps}, {seen.Rows, h.rows}, {seen.Again, h.again}, {seen.Crowded, h.crowded}}
	atMost := [][2]int{{seen.Pushed, h.pushed}, {seen.PushedInAnswer, h.pushedInAnswer},
		{seen.Shared, h.shared}, {seen.Found, h.found}}
	for _, pair := range atMost {
		if pair[0] > pair[1] || (seen.Pushed == h.pushed && pair[0] != pair[1]) {
			t.Fatalf("%s: the judge works out %+v, seen from outside %+v", where, seen, h)
		}
	}
	for _, pair := range exact {
		if pair[0] != pair[1] {
			t.Fatalf("%s: the judge works out %+v, seen from outside %+v", where, seen, h)
		}
	}
}

// The engine counts its own calls and rows. They must be those of the log: a
// line that gives each request a call of its own answers everything right, and
// only these counts show it.
func TestCountsAreTrue(t *testing.T) {
	rng, s := seededRounds(t)
	m := tiny(t)
	several := 0
	// Also here more rounds until there was what the test is about.
	for n := 0; n < countRounds || (n < mostCountRounds && several == 0); n++ {
		where := fmt.Sprintf("seed %d, round %d", s, n)
		got := play(t, m, randomRound(t, m, rng), where)
		var want report.Counted
		for _, parts := range got.run.Steps {
			if len(parts) > 0 {
				want.Steps++
			}
			if len(parts) > 1 {
				several++
			}
			for _, part := range parts {
				want.Rows += part[2]
			}
		}
		if got.run.Counted != want {
			t.Fatalf("%s: the engine counted %+v, the log has %+v", where, got.run.Counted, want)
		}
	}
	if several == 0 {
		t.Fatalf("seed %d: no step with two requests: nothing was tested", s)
	}
}
