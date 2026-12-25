package judge

// What keeps the two paths of a price apart, and the rounds in like company.

import (
	"math"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The switch is the engine's one argument for the fast path, and the command of
// the safe path holds it in no spelling: else both paths could be one.
func TestPathsSwitch(t *testing.T) {
	for _, other := range []string{"", "-threads=8", "--break-rule-1", "-break-rule-1=true", "-break-rule-4", "-break-rule-1 "} {
		p := honestPrice()
		p.Switch = other
		wantPaths(t, "switch "+other, p, WrongPath)
	}
	for _, word := range []string{"-break-rule-1", "--break-rule-1", "-break-rule-1=true", "--break-rule-1=false"} {
		p := honestPrice()
		p.Command = append(p.Command, word)
		wantPaths(t, "command with "+word, p, WrongPath)
	}
	p := honestPrice()
	p.Command = append([]string{"-break-rule-1"}, p.Command...)
	wantPaths(t, "the switch as the command's start", p, WrongPath)
}

// What the engine says about itself in two places must agree.
func TestPathsConditions(t *testing.T) {
	for _, c := range []struct {
		name  string
		round int
		info  string
		code  Code
	}{
		{"a safe engine with broken=1", 3, "conditions program=x system=y broken=1", WrongPath},
		{"a fast engine without it", 1, "conditions program=x system=y", WrongPath},
		{"broken=4 beside rule 1", 1, "conditions program=x system=y broken=4", NoSettings},
		{"broken=1 not at the end", 1, "conditions program=x system=y broken=1 more", NoSettings},
		{"both words", 1, "conditions program=x system=y broken=4 broken=1", NoSettings},
		{"a safe engine with broken=4", 0, "conditions program=x system=y broken=4", NoSettings},
	} {
		p := honestPrice()
		p.Servers[c.round].Info = c.info
		wantPaths(t, c.name, p, c.code)
	}
	// Every engine alike, so that only the word itself can be the reason.
	p := honestPrice()
	for i := range p.Servers {
		p.Servers[i].Info = "conditions program=x system=y broken=4"
		if fastAt[i] {
			p.Servers[i].Info += " broken=1"
		}
	}
	wantPaths(t, "every engine with broken=4", p, WrongPath)
	p = honestPrice()
	for i := range p.Servers {
		p.Servers[i].Build = "program=OTHER system=y"
	}
	wantPaths(t, "a program that no conditions name", p, WrongPath)
}

// Sixteen rounds, sixteen engines, in the order they were started.
func TestPathsServers(t *testing.T) {
	p := honestPrice()
	p.Rounds[0].Run, p.Rounds[3].Run = p.Rounds[3].Run, p.Rounds[0].Run
	wantPaths(t, "two safe rounds swapped", p, Rounds)
	p = honestPrice()
	spare := p.Servers[0]
	spare.Start = "nobody"
	p.Servers = append(p.Servers, spare)
	wantPaths(t, "a 17th engine", p, Rounds)
	p = honestPrice()
	p.Servers = p.Servers[:15]
	wantPaths(t, "15 engines", p, Rounds)
}

// The shortest answers there are: one token, in one step.
func TestPathsAnswersOfOneToken(t *testing.T) {
	p := honestPrice()
	p.Length = 1
	for i := range p.Rounds {
		x := &p.Rounds[i].Run
		for q := range x.Answers {
			x.Answers[q].Tokens, x.Answers[q].Scores = x.Answers[q].Tokens[:1], x.Answers[q].Scores[:1]
		}
		// 76 tokens read and 3 written, so 76 rows.
		x.After.Written, x.After.Calls = x.Before.Written+3, x.Before.Calls+1
		x.After.Counted.Rows = x.Before.Counted.Rows + 76
	}
	wantPaths(t, "answers of one token", p, Counts)
}

// steps sets how many steps each round took for its 24 tokens: one number for
// each pair and path.
func steps(safe, fast [8]int64) func(*record.Price) {
	return func(p *record.Price) {
		for i := range p.Rounds {
			x := &p.Rounds[i].Run
			n := safe[i/2]
			if fastAt[i] {
				n = fast[i/2]
			}
			x.After.Calls = x.Before.Calls + n
		}
	}
}

func every(n int64) [8]int64 { return [8]int64{n, n, n, n, n, n, n, n} }

func TestPathsCompany(t *testing.T) {
	one := func(n, other int64) [8]int64 { all := every(n); all[5] = other; return all }
	for _, c := range []struct {
		name       string
		safe, fast [8]int64
		code       Code
	}{
		{"exactly 1.2, between the paths", every(12), every(10), Counts},
		{"exactly 1.2, within a path", one(10, 12), every(10), Counts},
		{"safe at 2 a step, fast at 3", every(12), every(8), TooNoisy},
		{"one safe round over", one(9, 11), every(10), TooNoisy},
		{"one fast round over", every(10), one(11, 9), TooNoisy},
	} {
		p := honestPrice()
		steps(c.safe, c.fast)(&p)
		wantPaths(t, c.name, p, c.code)
	}
	p := honestPrice()
	steps([8]int64{10, 10, 10, 10, 11, 11, 11, 11}, [8]int64{11, 11, 11, 11, 11, 11, 11, 12})(&p)
	got := PathPrice(p)
	if safe, fast := (2.4+24.0/11)/2, 24.0/11; math.Abs(got.SafePerStep-safe) > 1e-12 || math.Abs(got.FastPerStep-fast) > 1e-12 {
		t.Errorf("tokens a step: %+v, want %v and %v", got, safe, fast)
	}
}

// The price has its own words for a time that was not measured.
func TestPathsTimeWords(t *testing.T) {
	p := honestPrice()
	p.Rounds[1].Run.Seconds = 0
	want := "round 2: 0 seconds is not a time that was measured: measure the price again"
	if got := PathPrice(p).Refused; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
