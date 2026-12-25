package schedule

// What chance adds to a random round: temperatures and seeds, answers that
// another request takes up, and what rule 4 says must then be true.

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// The temperatures that are neither 0 nor 0.8. At the smallest one every weight
// but the best one's is 0, at the largest every weight is 1.
var rareTemperatures = []float64{5e-324, 0.001, 0.3, 2, 100, 1e300}

// temperature is 0 for one request in three and 0.8 for one in two.
func temperature(rng *rand.Rand) float64 {
	switch n := rng.IntN(6); {
	case n < 2:
		return 0
	case n < 5:
		return 0.8
	}
	return rareTemperatures[rng.IntN(len(rareTemperatures))]
}

// related makes the request with number i of the round, counted from 0, one
// that has to do with an earlier one: it goes on where that one's answer did, or
// takes that answer up, or asks the same question again with its own seed. It
// gives the number of the request whose answer it takes up, or -1. One in eight
// also has the seed of an earlier request.
func related(rng *rand.Rand, r round, i int, q *Request) (from int) {
	from = -1
	if i == 0 {
		return from
	}
	j := rng.IntN(i)
	earlier := r.requests[j]
	switch rng.IntN(continued * 2) {
	case 0, 1:
		q.Question = goingOn(rng, r)
	case 2:
		if earlier.Length == 1 {
			break // nothing would be left to ask for
		}
		// The new request is what a router sends on: rule 4 says that the same
		// temperature and seed then give the rest of the answer.
		cut := 1 + rng.IntN(earlier.Length-1)
		q.Question = slices.Concat(earlier.Question, r.alone[j].tokens[:cut])
		q.Length, q.Temperature, q.Seed = earlier.Length-cut, earlier.Temperature, earlier.Seed
		return j
	case 3:
		q.Question, q.Temperature = earlier.Question, earlier.Temperature
	}
	if rng.IntN(8) == 0 {
		q.Seed = r.requests[rng.IntN(i)].Seed
	}
	return from
}

// carriedOn holds an answer that a request took up against the answer the line
// gave the earlier one, and not against alone: alone is worked out by this test,
// which could count the positions wrongly in the same way as the line. It gives
// how many of them were chosen by chance.
func carriedOn(t *testing.T, r round, got played, where string) (byChance int) {
	t.Helper()
	for i, j := range r.from {
		if j < 0 {
			continue
		}
		q, earlier, rest := r.requests[i], got.run.Answers[j], got.run.Answers[i]
		cut := len(q.Question) - len(r.requests[j].Question)
		if !slices.Equal(rest.Tokens, earlier.Tokens[cut:]) ||
			!slices.Equal(rest.Fingerprints, earlier.Fingerprints[cut:]) {
			t.Fatalf("%s: question %d takes up the answer to question %d after %d tokens: tokens %v, "+
				"fingerprints %v; the rest there %v, %v", where, q.ID, j+1, cut,
				rest.Tokens, rest.Fingerprints, earlier.Tokens[cut:], earlier.Fingerprints[cut:])
		}
		if q.Temperature > 0 {
			byChance++
		}
	}
	return byChance
}

// seedZero counts the requests of a round at which seed 0 decides something.
func seedZero(r round) (requests int) {
	for _, q := range r.requests {
		if q.Seed == 0 && q.Temperature > 0 {
			requests++
		}
	}
	return requests
}

// apart counts the pairs that held a block together, asked the same question at
// the same temperature above 0 with different seeds, and got different tokens:
// only the seed can have done that.
func apart(r round, got played) (pairs int) {
	for pair := range got.together {
		a, b := r.requests[pair[0]-1], r.requests[pair[1]-1]
		x, y := got.run.Answers[pair[0]-1].Tokens, got.run.Answers[pair[1]-1].Tokens
		both := min(len(x), len(y))
		if a.Temperature > 0 && a.Temperature == b.Temperature && a.Seed != b.Seed &&
			slices.Equal(a.Question, b.Question) && !slices.Equal(x[:both], y[:both]) {
			pairs++
		}
	}
	return pairs
}
