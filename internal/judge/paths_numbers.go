package judge

// The numbers of the price, from the sixteen rounds that passed the rules, in
// exact fractions so that each limit is decided without rounding.

import (
	"math/big"
	"slices"
)

// apart is how far apart may be: the eight ratios, and the eight speeds of one
// path. A neighbour that starts half way slows both paths alike, which only the
// speeds show. The same limit holds the tokens per step of all sixteen rounds.
var apart = big.NewRat(6, 5)

// byPath parts the values of the sixteen rounds into those of each path, pair
// by pair: the safe round of pair 1 at place 0 of safe, the fast one of fast.
func byPath(rounds []*big.Rat) (safe, fast []*big.Rat) {
	for i := 0; i < len(rounds); i += 2 {
		s, f := rounds[i], rounds[i+1]
		if i%4 == 2 { // fast before safe
			s, f = f, s
		}
		safe, fast = append(safe, s), append(fast, f)
	}
	return safe, fast
}

// pathNumbers compares the rounds in pairs that ran one after the other, and
// refuses them when they are too far apart.
func pathNumbers(rates, perStep []*big.Rat) Paths {
	safe, fast := byPath(rates)
	var ratios []*big.Rat
	for i := range safe {
		ratios = append(ratios, new(big.Rat).Quo(fast[i], safe[i]))
	}
	for _, c := range []struct {
		what string
		all  []*big.Rat
	}{{"ratios", ratios}, {"speeds of the safe path", safe}, {"speeds of the fast path", fast}} {
		low, high := ends(c.all)
		if high.Cmp(new(big.Rat).Mul(low, apart)) > 0 {
			return Paths{Code: TooNoisy, Refused: "the highest of the eight " + c.what + ", " + high.FloatString(2) +
				", is over 1.2 times the lowest, " + low.FloatString(2) + ": stop whatever else is running and measure again"}
		}
	}
	// Fewer requests in a step make a token dearer on either path. The ratio would
	// then be the price of less company, not of the order of the sums.
	if low, high := ends(perStep); high.Cmp(new(big.Rat).Mul(low, apart)) > 0 {
		return Paths{Code: TooNoisy, Refused: "the most tokens written per step in a round, " + high.FloatString(2) +
			", is over 1.2 times the fewest, " + low.FloatString(2) + ": the rounds did not have the same company, measure the price again"}
	}
	safeSteps, fastSteps := byPath(perStep)
	low, high := ends(ratios)
	return Paths{Safe: number(middle(safe)), Fast: number(middle(fast)),
		SafePerStep: number(middle(safeSteps)), FastPerStep: number(middle(fastSteps)),
		Ratio: Ratio{Middle: number(middle(ratios)), Low: number(low), High: number(high)}}
}

// ends are the lowest and the highest.
func ends(all []*big.Rat) (low, high *big.Rat) {
	return slices.MinFunc(all, (*big.Rat).Cmp), slices.MaxFunc(all, (*big.Rat).Cmp)
}
