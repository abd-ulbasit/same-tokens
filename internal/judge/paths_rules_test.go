package judge

import (
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func TestPathsOrder(t *testing.T) {
	spoils := map[string]func(*record.Price){
		"15 rounds": func(p *record.Price) { p.Rounds = p.Rounds[:15] },
		"17 rounds": func(p *record.Price) { p.Rounds = append(p.Rounds, p.Rounds[0]) },
		"8 rounds":  func(p *record.Price) { p.Rounds = p.Rounds[:8] },
		"none":      func(p *record.Price) { p.Rounds = nil },
		"S and F exchanged": func(p *record.Price) {
			for i := range p.Rounds {
				p.Rounds[i].Fast = !p.Rounds[i].Fast
			}
		},
		"S F S F":           func(p *record.Price) { p.Rounds[2].Fast, p.Rounds[3].Fast = false, true },
		"the last one":      func(p *record.Price) { p.Rounds[15].Fast = true },
		"another situation": func(p *record.Price) { p.Rounds[15].Run.Situation = record.Alone },
		"a cut":             func(p *record.Price) { p.Rounds[4].Run.Cut = 2 },
	}
	for name, spoil := range spoils {
		p := honestPrice()
		spoil(&p)
		wantPaths(t, name, p, Rounds)
	}
	p := honestPrice()
	p.Length = 0
	wantPaths(t, "no length", p, Missing)
	for name, spoil := range map[string]func(*record.Price){
		"llama.cpp":      func(p *record.Price) { p.Speaks, p.Unsaid = "", nil },
		"vllm":           func(p *record.Price) { p.Speaks = "vllm" },
		"another unsaid": func(p *record.Price) { p.Unsaid = p.Unsaid[1:] },
	} {
		p := honestPrice()
		spoil(&p)
		wantPaths(t, name, p, NotSaid)
	}
}

// Each is made to a safe round and to a fast one, neither of them the first.
func TestPathsRoundRules(t *testing.T) {
	type spoil = func(x *record.Run, server *record.Server)
	for _, c := range []struct {
		name  string
		code  Code
		spoil spoil
	}{
		{"a problem", Stopped, func(x *record.Run, _ *record.Server) { x.Problem = "time limit" }},
		{"an answer missing", Missing, func(x *record.Run, _ *record.Server) { x.Answers = x.Answers[1:] }},
		{"another question", Missing, func(x *record.Run, _ *record.Server) { x.Answers[1].Sent[0]++ }},
		{"a short answer", WrongLength, func(x *record.Run, _ *record.Server) { x.Answers[1].Tokens = x.Answers[1].Tokens[1:] }},
		{"a restart", Restarted, func(x *record.Run, _ *record.Server) { x.After.Start = "other" }},
		{"a number nobody says", NotSaid, func(x *record.Run, _ *record.Server) { x.After.Lost = 1 }},
		{"no counts", NotSaid, func(x *record.Run, _ *record.Server) { x.After.Counted = nil }},
		{"no warm-up", Missing, func(x *record.Run, _ *record.Server) { x.Before.Counted.Asked = 0 }},
		{"one warm-up short", Missing, func(x *record.Run, _ *record.Server) { x.Before.Counted.Asked, x.After.Counted.Asked = 7, 10 }},
		{"asked before", Cached, func(x *record.Run, _ *record.Server) { x.Before.Counted.Asked, x.After.Counted.Asked = 9, 12 }},
		{"another warm-up", Missing, func(x *record.Run, _ *record.Server) { x.Before.Counted.Rows++; x.After.Counted.Rows++ }},
		{"fewer warm-up rows", Missing, func(x *record.Run, _ *record.Server) { x.Before.Counted.Rows--; x.After.Counted.Rows-- }},
		{"server not listed", NoSettings, func(_ *record.Run, s *record.Server) { s.Start = "gone" }},
		{"another mark", OtherEngine, func(x *record.Run, _ *record.Server) { x.Answers[2].Start = "other" }},
		{"another build", NoSettings, func(_ *record.Run, s *record.Server) { s.Build = "program=z" }},
		{"other conditions", NoSettings, func(_ *record.Run, s *record.Server) { s.Info = "x" + s.Info }},
		{"another backend", NoSettings, func(_ *record.Run, s *record.Server) { s.Backend = "x" }},
		{"another limit", NoSettings, func(_ *record.Run, s *record.Server) { s.Limit = 1 }},
		{"other memory", NoSettings, func(_ *record.Run, s *record.Server) { s.Memory++ }},
		{"other traffic", OtherTraffic, func(x *record.Run, _ *record.Server) { x.After.Read++ }},
		{"asked once more", OtherTraffic, func(x *record.Run, _ *record.Server) { x.After.Counted.Asked++ }},
		{"pushed out", PushedOut, func(x *record.Run, _ *record.Server) { x.After.Pushed++ }},
		{"a row fewer", Cached, func(x *record.Run, _ *record.Server) { x.After.Counted.Rows-- }},
		{"a row more", Uncounted, func(x *record.Run, _ *record.Server) { x.After.Counted.Rows++ }},
		{"2 a step", Counts, func(x *record.Run, _ *record.Server) { x.After.Calls = x.Before.Calls + 12 }},
		{"under 2 a step", NotTogether, func(x *record.Run, _ *record.Server) { x.After.Calls = x.Before.Calls + 13 }},
		{"no time", Missing, func(x *record.Run, _ *record.Server) { x.Seconds = 0 }},
		{"no fingerprints", NoScores, func(x *record.Run, _ *record.Server) { x.Answers[1].Scores = nil }},
		{"one short", NoScores, func(x *record.Run, _ *record.Server) { x.Answers[1].Scores = x.Answers[1].Scores[1:] }},
		{"15 digits", NoScores, func(x *record.Run, _ *record.Server) { x.Answers[1].Scores[7] = "000000000000000" }},
		{"17 digits", NoScores, func(x *record.Run, _ *record.Server) { x.Answers[1].Scores[0] = "00000000000000000" }},
		{"a capital", NoScores, func(x *record.Run, _ *record.Server) { x.Answers[1].Scores[0] = "000000000000000A" }},
		{"no digit", NoScores, func(x *record.Run, _ *record.Server) { x.Answers[1].Scores[0] = "000000000000000g" }},
	} {
		for _, round := range []int{4, 6} { // safe, fast
			p := honestPrice()
			c.spoil(&p.Rounds[round].Run, &p.Servers[round])
			wantPaths(t, c.name+" in round "+string(rune('1'+round)), p, c.code)
		}
	}
	// One engine for two rounds.
	p := honestPrice()
	p.Rounds[3].Run = p.Rounds[0].Run
	wantPaths(t, "the run of round 1 again", p, Missing)
	p = honestPrice()
	x := &p.Rounds[3].Run
	x.Before, x.After = p.Rounds[0].Run.After, p.Rounds[0].Run.After
	x.Before.Counted, x.After.Counted = p.Rounds[1].Run.Before.Counted, p.Rounds[1].Run.After.Counted
	x.After.Calls, x.After.Read, x.After.Written = x.Before.Calls+10, x.Before.Read+76, x.Before.Written+24
	for q := range x.Answers {
		x.Answers[q].Start = x.Before.Start
	}
	wantPaths(t, "the engine of round 1 again", p, SameStart)
}

func TestPathsTaken(t *testing.T) {
	other := "ffffffffffffffff"
	type spoil = func(p *record.Price)
	broken := func(i int, rule string) spoil { return func(p *record.Price) { p.Servers[i].Broken = rule } }
	score := func(round int) spoil {
		return func(p *record.Price) { p.Rounds[round].Run.Answers[2].Scores[7] = other }
	}
	for _, c := range []struct {
		name  string
		code  Code
		spoil spoil
	}{
		{"round 1 is of a broken engine", WrongPath, func(p *record.Price) {
			p.Servers[0].Broken, p.Servers[0].Info = "rule 1", p.Servers[0].Info+" broken=1"
		}},
		{"a safe round says broken", WrongPath, broken(3, "rule 1")},
		{"round 1 says broken", WrongPath, broken(0, "rule 1")},
		{"a fast round says nothing", WrongPath, broken(14, "")},
		{"a fast round says another rule", WrongPath, broken(1, "rule 4")},
		{"one score of a safe round", WrongPath, score(3)},
		{"one score of the last round", WrongPath, score(15)},
		{"one token of a safe round", WrongPath, func(p *record.Price) { p.Rounds[4].Run.Answers[0].Tokens[5]++ }},
		{"a fast round like round 1", WrongPath, func(p *record.Price) {
			for q := range p.Rounds[10].Run.Answers {
				p.Rounds[10].Run.Answers[q].Scores = prints(q, 0)
			}
		}},
		{"one score of a fast round is enough", Counts, func(p *record.Price) {
			for q := range p.Rounds[10].Run.Answers {
				p.Rounds[10].Run.Answers[q].Scores = prints(q, 0)
			}
			score(10)(p)
		}},
		{"the answers of a safe round in another order", Counts, func(p *record.Price) {
			slices.Reverse(p.Rounds[3].Run.Answers)
		}},
		{"a fast round with another token", Counts, func(p *record.Price) { p.Rounds[1].Run.Answers[0].Tokens[5]++ }},
		// The only other fingerprint is in the third answer, the other token in
		// the first: something else than the scores chose it.
		{"a fast round whose other token has no other score", Contradiction, func(p *record.Price) {
			x := &p.Rounds[1].Run
			for q := range x.Answers {
				x.Answers[q].Scores = prints(q, 0)
			}
			x.Answers[2].Scores[0] = other
			x.Answers[0].Tokens[5]++
		}},
		{"its other score at the token", Counts, func(p *record.Price) {
			x := &p.Rounds[1].Run
			for q := range x.Answers {
				x.Answers[q].Scores = prints(q, 0)
			}
			x.Answers[0].Scores[5] = other
			x.Answers[0].Tokens[5]++
		}},
		{"its other score one before the token", Contradiction, func(p *record.Price) {
			x := &p.Rounds[1].Run
			for q := range x.Answers {
				x.Answers[q].Scores = prints(q, 0)
			}
			x.Answers[0].Scores[4] = other
			x.Answers[0].Tokens[5]++
		}},
		{"a second token without another score", Contradiction, func(p *record.Price) {
			x := &p.Rounds[1].Run
			for q := range x.Answers {
				x.Answers[q].Scores = prints(q, 0)
			}
			x.Answers[0].Scores[3] = other
			x.Answers[0].Tokens[3]++
			x.Answers[0].Tokens[5]++
		}},
		{"its other score after the token", Contradiction, func(p *record.Price) {
			x := &p.Rounds[14].Run
			for q := range x.Answers {
				x.Answers[q].Scores = prints(q, 0)
			}
			x.Answers[0].Scores[6] = other
			x.Answers[0].Tokens[5]++
		}},
	} {
		p := honestPrice()
		c.spoil(&p)
		wantPaths(t, c.name, p, c.code)
	}
}

// Each refusal is a sentence a person acts on, so the price's own are pinned.
func TestPathsWords(t *testing.T) {
	for _, c := range []struct {
		spoil func(*record.Price)
		want  string
	}{
		{func(p *record.Price) { p.Speaks = "vllm" },
			`the judge has this price for our engine alone, not for a server that speaks "vllm"`},
		{func(p *record.Price) { p.Rounds = p.Rounds[:8] }, "8 rounds, want 16: measure the price again"},
		{func(p *record.Price) { p.Rounds[1].Fast = false },
			"round 2 is of the safe path: the order must be safe, fast, fast, safe, four times"},
		{func(p *record.Price) { p.Command = nil },
			`the command must hold "-threads" with a number of 1 or more exactly once, or the load cannot be judged`},
		{func(p *record.Price) { p.Rounds[2].Run.Before.Counted.Asked = 7 },
			"round 3: the engine had taken 7 questions before the run, the warm-up asks 8: measure the price again"},
		{func(p *record.Price) { p.Rounds[2].Run.Before.Counted.Asked = 9 },
			"round 3: the engine had taken 9 questions before the run, the warm-up asks 8: it was not new"},
		{func(p *record.Price) { p.Rounds[0].Run.Load = 2 },
			"round 1: the load was 2.00 before all rounds, it must be under 2: stop whatever else is running and measure again"},
		{func(p *record.Price) { p.Rounds[1].Run.Load = 7 },
			"round 2: the load was 7.00, over the 4 threads of the engine + 2: stop whatever else is running and measure again"},
		{func(p *record.Price) { p.Servers[2].Broken = "" },
			`round 3 is of the fast path, but its engine says it breaks "", want "rule 1"`},
		{func(p *record.Price) { p.Rounds[3].Run.Answers[0].Scores[1] = "0000000000000000" },
			"round 4 is of the safe path, but its tokens or fingerprints differ from those of round 1"},
		{func(p *record.Price) {
			for q := range p.Rounds[1].Run.Answers {
				p.Rounds[1].Run.Answers[q].Scores = prints(q, 0)
			}
		}, "round 2 is of the fast path, but no fingerprint differs from round 1: the fast path was not taken"},
		{func(p *record.Price) {
			p.Rounds[1].Run.Answers[2].Tokens[0]++
			p.Rounds[1].Run.Answers[2].Scores = prints(2, 0)
		}, "round 2: question 3: another token at position 1, and the same fingerprint there: the tokens or the fingerprints are wrong"},
		{pathTimes(eight(6, 6), eight(6, 4)),
			"the highest of the eight ratios, 1.50, is over 1.2 times the lowest, 1.00: stop whatever else is running and measure again"},
		{pathTimes(eight(5, 6.5), eight(5, 5.5)),
			"the highest of the eight speeds of the safe path, 4.80, is over 1.2 times the lowest, 3.69: stop whatever else is running and measure again"},
		{func(p *record.Price) { p.Length = 0 }, "0 tokens per answer: measure the price again"},
		{func(p *record.Price) { p.Rounds[2].Run.Cut = 3 },
			`round 3 is "together" at cut 3, want "together" at cut 0: measure the price again`},
		{func(p *record.Price) { p.Rounds[2].Run.Before.Counted.Rows--; p.Rounds[2].Run.After.Counted.Rows-- },
			"round 3: the warm-up took 89 rows, that of round 1 90: not the same work, measure the price again"},
		{func(p *record.Price) { p.Servers[2].Memory++ }, "round 3: the memory of this engine is not that of round 1"},
		{func(p *record.Price) { p.Rounds[2].Run.Answers[0].Scores = nil },
			"round 3: question 1: not one fingerprint of 16 small hex digits for each token"},
		{pathTimes(eight(5, 5.5), eight(5, 6.5)),
			"the highest of the eight speeds of the fast path, 4.80, is over 1.2 times the lowest, 3.69: stop whatever else is running and measure again"},
		{func(p *record.Price) { p.Switch = "" },
			`the switch of the fast rounds is "", it must be "-break-rule-1", the engine's argument for the fast path`},
		{func(p *record.Price) { p.Command = append(p.Command, "--break-rule-1") },
			`the command holds "--break-rule-1": the safe rounds would take the fast path too`},
		{func(p *record.Price) { p.Servers[1].Info = "conditions program=x system=y" },
			`round 2 is of the fast path: the engine says it breaks "rule 1" and its conditions are "conditions program=x system=y", the two must say the same`},
		{func(p *record.Price) { p.Servers = p.Servers[:15] }, "15 engines, want one for each of the 16 rounds: measure the price again"},
		{func(p *record.Price) { p.Rounds[0].Run, p.Rounds[3].Run = p.Rounds[3].Run, p.Rounds[0].Run },
			`round 1: the run is of the engine "s3", the file has "s0" for this round: measure the price again`},
		// Round 1 is the measure, also when it is the odd one.
		{func(p *record.Price) { p.Servers[0].Memory++ }, "round 2: the memory of this engine is not that of round 1"},
		{steps(every(12), every(8)),
			"the most tokens written per step in a round, 3.00, is over 1.2 times the fewest, 2.00: the rounds did not have the same company, measure the price again"},
	} {
		p := honestPrice()
		c.spoil(&p)
		if got := PathPrice(p).Refused; got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
