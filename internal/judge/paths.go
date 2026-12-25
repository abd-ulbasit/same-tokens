package judge

// The price of the safe path of our engine: how fast it is against the fast one,
// which is wrong on purpose. The two differ in one switch. It is the price of one
// order of the sums inside this engine, and of no other engine.

import (
	"math/big"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

const (
	pathRounds = 16
	// quietLoad is what the load must be under before the first round.
	quietLoad = 2.0
	// spare is how far the load may be above the engine's threads before a later
	// round: what is left of the rounds before is still in the 1-minute average.
	spare = 2
)

// Ratio is fast / safe, of the eight pairs of rounds.
type Ratio struct{ Middle, Low, High float64 }

// Tells says that 1 is not between Low and High. Else no difference can be told.
// A refused price has all three at 0 and tells nothing.
func (r Ratio) Tells() bool { return r.Low > 1 || r.High > 0 && r.High < 1 }

// Paths is the price of the safe path. A price with a Code carries no numbers.
type Paths struct {
	Safe, Fast float64 // tokens a second, middle of eight rounds
	Ratio      Ratio
	// Tokens written per step, middle of eight rounds, for a table to show.
	SafePerStep, FastPerStep float64
	Code                     Code
	Refused                  string
}

// PathPrice judges a price file. Every round is held to the rules of a run of our
// engine; then the load, the path each round took, the noise and the company.
func PathPrice(p record.Price) Paths {
	rates, perStep, why := pathRates(p)
	if why == nil {
		why = quietMachine(p)
	}
	if why == nil {
		why = tookItsPath(p)
	}
	if why != nil {
		return Paths{Code: why.code, Refused: why.words}
	}
	return pathNumbers(rates, perStep)
}

// pathRates gives the tokens per second and per step of each round, once all
// have passed.
func pathRates(p record.Price) (rates, perStep []*big.Rat, _ *refusal) {
	// The record refuses this too. A judge must not depend on who made the value.
	if p.Speaks != "engine" {
		return nil, nil, refuse(NotSaid, "the judge has this price for our engine alone, not for a server that speaks %q", p.Speaks)
	}
	if _, why := kindOf(p.Head); why != nil {
		return nil, nil, why
	}
	if why := pathShape(p); why != nil {
		return nil, nil, why
	}
	if why := oneSwitch(p); why != nil {
		return nil, nil, why
	}
	// What hold and the rules take from a record.
	b := base{record: record.Record{Head: p.Head}}
	first := p.Rounds[0].Run
	want := byQuestion(first.Answers, p.Questions)
	firstServer, _ := findServer(b.record, first.Before.Start)
	var earlier []record.Run
	for i, round := range p.Rounds {
		sub := b.hold(round.Run, want, 0)
		sub.earlier = earlier
		// There is no "alone": noServer asks only whether the server is known, and
		// sameEngine compares it with round 1's.
		sub.alone = sub.server
		why := firstRefusal(sub, roundRules(firstServer, first.Before.Counted, p.Servers[i].Start)...)
		var speed *big.Rat
		if why == nil {
			speed, why = rate(round.Run, "measure the price again")
		}
		if why != nil {
			return nil, nil, refuse(why.code, "round %d: %s", i+1, why.words)
		}
		rates = append(rates, speed)
		// twoPerStep has made sure of a step for each token of an answer.
		after, before := round.Run.After, round.Run.Before
		perStep = append(perStep, big.NewRat(after.Written-before.Written, after.Calls-before.Calls))
		earlier = append(earlier, round.Run)
	}
	return rates, perStep, nil
}

// roundRules are those of a "together" run of our engine, with a warm-up before
// the counters and no "alone".
func roundRules(first record.Server, warm *record.Counted, start string) []rule {
	return []rule{stopped, missing, wrongLength, restarted, ownRun, saidNothing, counted, ownServer,
		warmUpCounted(warm), noServer, onItsServer(start), ownMarks, sameEngine(first), otherTraffic, askedOnce,
		pushedOut, rowsAddUp, twoPerStep, fingerprinted}
}

// onItsServer wants the servers of the file to be those of the rounds, in the
// order they were started. Else rounds of one path could change places.
func onItsServer(start string) rule {
	return func(s subject) *refusal {
		if s.run.Before.Start != start {
			return refuse(Rounds, "the run is of the engine %q, the file has %q for this round: measure the price again",
				s.run.Before.Start, start)
		}
		return nil
	}
}

// pathShape wants the sixteen rounds as safe, fast, fast, safe, four times. Two
// neighbours are a pair with one of each, and a slow drift of the machine hits
// both paths.
func pathShape(p record.Price) *refusal {
	if len(p.Rounds) != pathRounds {
		return refuse(Rounds, "%d rounds, want %d: measure the price again", len(p.Rounds), pathRounds)
	}
	for i, round := range p.Rounds {
		if round.Fast != (i%4 == 1 || i%4 == 2) {
			return refuse(Rounds, "round %d is of the %s path: the order must be safe, fast, fast, safe, four times",
				i+1, pathName(round.Fast))
		}
		if round.Run.Situation != record.Together || round.Run.Cut != 0 {
			return refuse(Rounds, "round %d is %q at cut %d, want %q at cut 0: measure the price again",
				i+1, round.Run.Situation, round.Run.Cut, record.Together)
		}
	}
	if len(p.Servers) != pathRounds {
		return refuse(Rounds, "%d engines, want one for each of the %d rounds: measure the price again", len(p.Servers), pathRounds)
	}
	if p.Length < 1 {
		return refuse(Missing, "%d tokens per answer: measure the price again", p.Length)
	}
	return nil
}

func pathName(fast bool) string {
	if fast {
		return "fast"
	}
	return "safe"
}

// warmUpCounted wants a new engine that was asked the warm-up and nothing else,
// and did the same work for it as the engine of round 1. It comes after counted.
// first is not nil when it is read: round 1 without counts is refused by counted.
func warmUpCounted(first *record.Counted) rule {
	return func(s subject) *refusal {
		before := *s.run.Before.Counted
		switch {
		case before.Asked < warmUp:
			return refuse(Missing, "the engine had taken %d questions before the run, the warm-up asks %d: measure the price again",
				before.Asked, warmUp)
		case before.Asked > warmUp:
			return refuse(Cached, "the engine had taken %d questions before the run, the warm-up asks %d: it was not new",
				before.Asked, warmUp)
		case before.Rows != first.Rows:
			return refuse(Missing, "the warm-up took %d rows, that of round 1 %d: not the same work, measure the price again",
				before.Rows, first.Rows)
		}
		return nil
	}
}

// sameEngine wants the engine of round 1 again. The rule it breaks on purpose is
// judged by tookItsPath, and an engine that breaks one says so in its conditions
// too, so both are left out here.
func sameEngine(first record.Server) rule {
	return func(s subject) *refusal {
		mine, like := s.server, first
		mine.Info, mine.Broken = strings.TrimSuffix(mine.Info, fastMark), like.Broken
		like.Info = strings.TrimSuffix(like.Info, fastMark)
		field := differing(mine, like)
		if field == "" && mine.Memory != like.Memory {
			field = "memory"
		}
		if field != "" {
			return refuse(NoSettings, "the %s of this engine is not that of round 1", field)
		}
		return nil
	}
}

// tookItsPath wants every safe round as round 1, to the bit, and every fast round
// with another fingerprint somewhere. Else one of the two was not what its name
// says, and there is no price to take.
func tookItsPath(p record.Price) *refusal {
	first := byQuestion(p.Rounds[0].Run.Answers, p.Questions)
	for i, round := range p.Rounds {
		says := ""
		if round.Fast {
			says = "rule 1"
		}
		server, _ := findServer(record.Record{Head: p.Head}, round.Run.Before.Start)
		if server.Broken != says {
			return refuse(WrongPath, "round %d is of the %s path, but its engine says it breaks %q, want %q",
				i+1, pathName(round.Fast), server.Broken, says)
		}
		// The mark that sameEngine leaves out has to say what Broken says.
		if why := saysWrong(server); why != "" {
			return refuse(WrongPath, "round %d is of the %s path: %s", i+1, pathName(round.Fast), why)
		}
		var found Row
		contradiction := differences(&found, first, byQuestion(round.Run.Answers, p.Questions))
		switch {
		case !round.Fast && (found.Changed > 0 || found.OtherScores > 0):
			return refuse(WrongPath, "round %d is of the safe path, but its tokens or fingerprints differ from those of round 1", i+1)
		case round.Fast && found.OtherScores == 0:
			return refuse(WrongPath, "round %d is of the fast path, but no fingerprint differs from round 1: the fast path was not taken", i+1)
		case round.Fast && contradiction != nil:
			return refuse(contradiction.code, "round %d: %s", i+1, contradiction.words)
		}
	}
	return nil
}
