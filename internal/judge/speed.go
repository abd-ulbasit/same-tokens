package judge

import (
	"math"
	"math/big"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// stepOfOne says which of the eight rounds run with a largest step of 1. The
// order is normal, 1, 1, normal, normal, 1, 1, normal, so that a slow drift of
// the machine hits both. Each two neighbours are a pair with one of each.
var stepOfOne = [8]bool{false, true, true, false, false, true, true, false}

// warmUp is how many questions a new server answers before its round is timed.
// Each writes a token at least.
const warmUp = 8

// The most a round can take, in nanoseconds: over 11 days. It keeps the conversion
// to a whole number exact.
const longestRound = 1e15

// noisy is how far apart the four ratios may be: highest / lowest.
var noisy = big.NewRat(3, 2)

// Speed gives the price of one token per step, from eight rounds. A price with
// a Code carries no numbers.
//
// Every round is held to the rules of a run. Whether an answer differs between
// rounds is not judged here: the tables do that, with a control. A speed file
// has no "alone", so round 1 is the measure for what was sent.
func Speed(s record.Speed) Price {
	rates, why := speedRounds(s)
	if why != nil {
		return Price{Code: why.code, Refused: why.words}
	}
	return price(rates)
}

// speedRounds gives the tokens per second of each round, as exact fractions.
func speedRounds(s record.Speed) ([8]*big.Rat, *refusal) {
	var rates [8]*big.Rat
	// The price of one token per step is llama.cpp's: its counters and settings.
	if s.Speaks != "" || len(s.Unsaid) > 0 {
		return rates, refuse(NotSaid, "the judge has this price for llama.cpp alone, not for a server that speaks %q and does not say %q",
			s.Speaks, s.Unsaid)
	}
	if why := speedShape(s); why != nil {
		return rates, why
	}
	// What hold and the rules take from a record.
	b := base{record: record.Record{Head: s.Head}}
	want := byQuestion(s.Rounds[0].Run.Answers, s.Questions)
	first, _ := findServer(b.record, s.Rounds[0].Run.Before.Start)
	var earlier []record.Run
	for i, round := range s.Rounds {
		sub := b.hold(round.Run, want, 0)
		sub.earlier = earlier
		// There is no "alone" to compare the server with, so the rule of every run
		// is left to ask whether it is known, and likeRound does the comparing.
		sub.alone = sub.server
		why := firstRefusal(sub, append(everyRun(), ownServer, warmedUp, noSettings, likeRound(first, round.Limit), pushedOut, notTogether)...)
		if why == nil {
			rates[i], why = rate(round.Run, "run the speed comparison again")
		}
		if why != nil {
			return rates, refuse(why.code, "round %d: %s", i+1, why.words)
		}
		earlier = append(earlier, round.Run)
	}
	return rates, nil
}

// speedShape wants the eight rounds in their order, with one normal limit that
// is not 1, or there would be nothing to compare. Without a length, a round with
// no tokens at all would pass every rule.
func speedShape(s record.Speed) *refusal {
	if len(s.Rounds) != len(stepOfOne) {
		return refuse(Rounds, "%d rounds, want %d: run the speed comparison again", len(s.Rounds), len(stepOfOne))
	}
	normal := s.Rounds[0].Limit
	for i, round := range s.Rounds {
		want := normal
		if stepOfOne[i] {
			want = 1
		}
		if round.Limit != want || normal <= 1 {
			return refuse(Rounds, "round %d has limit %d: the order must be normal, 1, 1, normal, normal, 1, 1, normal, with one normal limit above 1",
				i+1, round.Limit)
		}
		if round.Run.Situation != record.Together || round.Run.Cut != 0 {
			return refuse(Rounds, "round %d is %q at cut %d, want %q at cut 0: run the speed comparison again",
				i+1, round.Run.Situation, round.Run.Cut, record.Together)
		}
	}
	if s.Length < 1 {
		return refuse(Missing, "%d tokens per answer: run the speed comparison again", s.Length)
	}
	return nil
}

// ownServer wants a new server for each round: a used one is not in the state
// the other rounds started from.
func ownServer(s subject) *refusal {
	for i, other := range s.earlier {
		if other.Before.Start == s.run.Before.Start {
			return refuse(SameStart, "the server is the one of round %d: start a new one for each round", i+1)
		}
	}
	return nil
}

// warmedUp refuses a round that was timed on a cold server.
func warmedUp(s subject) *refusal {
	if s.run.Before.Written < warmUp {
		return refuse(Missing, "%d tokens were written before it, %d warm-up questions write %d or more: run the speed comparison again",
			s.run.Before.Written, warmUp, warmUp)
	}
	return nil
}

// likeRound wants the server of round 1 again, with the limit and largest step
// of this round. Memory too: the tool fills in the same for every round, and
// another amount could change the speed.
func likeRound(first record.Server, limit int) rule {
	return func(s subject) *refusal {
		if s.server.LargestStep != limit {
			return refuse(NoSettings, "the log shows a largest step of %d, want %d: llama.cpp lowers it to -b or to the memory when they are smaller",
				s.server.LargestStep, limit)
		}
		like := first
		like.Limit, like.LargestStep = limit, limit
		field := differing(s.server, like)
		if field == "" && s.server.Memory != like.Memory {
			field = "memory"
		}
		if field != "" {
			return refuse(NoSettings, "the %s of this server is not that of round 1 with a limit of %d", field, limit)
		}
		return nil
	}
}

// rate is tokens written per second. The time is taken in whole nanoseconds, as
// it was measured, so that the noise limit is decided without rounding: as
// float64, 0.45 is more than 1.5 times 0.3.
func rate(run record.Run, again string) (*big.Rat, *refusal) {
	ns := math.Round(run.Seconds * 1e9)
	// Written this way round, so that "not a number" is refused too.
	if !(ns >= 1 && ns <= longestRound) {
		return nil, refuse(Missing, "%v seconds is not a time that was measured: %s", run.Seconds, again)
	}
	written := big.NewRat(run.After.Written-run.Before.Written, 1)
	return written.Mul(written, big.NewRat(1e9, int64(ns))), nil
}

// price compares the rounds in pairs that ran one after the other.
func price(rates [8]*big.Rat) Price {
	var normal, one, ratios []*big.Rat
	for i := 0; i < len(rates); i += 2 {
		n, o := rates[i], rates[i+1]
		if stepOfOne[i] {
			n, o = o, n
		}
		normal, one = append(normal, n), append(one, o)
		ratios = append(ratios, new(big.Rat).Quo(n, o))
	}
	slices.SortFunc(ratios, (*big.Rat).Cmp)
	low, high := ratios[0], ratios[len(ratios)-1]
	if high.Cmp(new(big.Rat).Mul(low, noisy)) > 0 {
		return Price{Code: TooNoisy, Refused: "the highest of the four ratios, " + high.FloatString(2) + ", is over 1.5 times the lowest, " +
			low.FloatString(2) + ": stop whatever else is running and measure again"}
	}
	return Price{Normal: number(middle(normal)), One: number(middle(one)),
		Ratio: number(middle(ratios)), Low: number(low), High: number(high)}
}

// middle of an even count of numbers is the mean of the two middle ones.
func middle(all []*big.Rat) *big.Rat {
	sorted := slices.SortedFunc(slices.Values(all), (*big.Rat).Cmp)
	half := len(sorted) / 2
	sum := new(big.Rat).Add(sorted[half-1], sorted[half])
	return sum.Quo(sum, big.NewRat(2, 1))
}

// number is the float64 nearest to a fraction, for showing.
func number(r *big.Rat) float64 {
	f, _ := r.Float64()
	return f
}
