package judge

// An honest price of the safe path, by hand: 16 rounds of 3 questions, answers
// of 8, so 24 tokens a round.

import (
	"fmt"
	"math"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// fastAt says which of the 16 rounds are of the fast path: S F F S, four times.
var fastAt = [16]bool{false, true, true, false, false, true, true, false, false, true, true, false, false, true, true, false}

// prints are the fingerprints of one answer. salt 1 is the other path's.
func prints(q, salt int) []string {
	all := make([]string, length)
	for i := range all {
		all[i] = fmt.Sprintf("%014x%02x", q*100+i, salt)
	}
	return all
}

func honestPrice() record.Price {
	a := usual()
	p := record.Price{Head: a.record().Head, Switch: "-break-rule-1"}
	p.Servers = nil // one for each round
	p.Command = []string{"engine", "-threads", "4", "-serve", "127.0.0.1:{port}"}
	for i, fast := range fastAt {
		r := record.Record{Head: p.Head}
		run := a.run(&r, record.Together, 0)
		server := &r.Servers[len(r.Servers)-1]
		salt := 0
		if fast {
			salt, server.Broken, server.Info = 1, "rule 1", server.Info+" broken=1"
		}
		for q := range run.Answers {
			run.Answers[q].Scores = prints(q, salt)
		}
		// Eight warm-up questions came before the counters were read.
		run.Before.Counted = &record.Counted{Asked: 8, Rows: 90}
		run.After.Counted.Asked += 8
		run.After.Counted.Rows += 90
		// 90 rows are 74 tokens read and 24 written, without the last of each answer.
		for _, c := range []*record.Counters{&run.Before, &run.After} {
			c.Calls, c.Read, c.Written = c.Calls+9, c.Read+74, c.Written+24
		}
		run.After.Calls = run.Before.Calls + 10 // 24 tokens in 10 steps
		run.Load, run.Seconds = 1, 6
		p.Servers = r.Servers
		p.Rounds = append(p.Rounds, record.PriceRound{Fast: fastAt[i], Run: run})
	}
	return p
}

// pathTimes sets the seconds of the two rounds of each of the eight pairs.
func pathTimes(safe, fast [8]float64) func(*record.Price) {
	return func(p *record.Price) {
		for i := range p.Rounds {
			p.Rounds[i].Run.Seconds = safe[i/2]
			if fastAt[i] {
				p.Rounds[i].Run.Seconds = fast[i/2]
			}
		}
	}
}

// eight is x for every pair, and y for the one at place 5.
func eight(x, y float64) [8]float64 { return [8]float64{x, x, x, x, x, y, x, x} }

// wantPaths checks the code, and that a refused price has no number.
func wantPaths(t *testing.T, name string, p record.Price, code Code) {
	t.Helper()
	got := PathPrice(p)
	if code == Counts {
		if got.Code != Counts || got.Refused != "" || got.Safe == 0 || got.Ratio.Middle == 0 {
			t.Errorf("%s: %+v, want a price", name, got)
		}
		return
	}
	if want := (Paths{Code: code, Refused: got.Refused}); got != want || got.Refused == "" {
		t.Errorf("%s: %+v, want %q and no numbers", name, got, code)
	}
}

// The eight ratios and the speeds are all different, so that another pairing,
// the ratio the other way up or another middle gives another number.
func TestPathsNumbers(t *testing.T) {
	safe := [8]float64{100, 101, 102, 103, 104, 105, 106, 107} // tokens a second
	ratio := [8]float64{0.80, 0.81, 0.82, 0.83, 0.85, 0.86, 0.87, 0.88}
	var s, f [8]float64
	for i := range safe {
		s[i], f[i] = 24/safe[i], 24/(safe[i]*ratio[i])
	}
	p := honestPrice()
	pathTimes(s, f)(&p)
	got := PathPrice(p)
	if got.Code != Counts {
		t.Fatalf("%+v", got)
	}
	for _, c := range []struct {
		name      string
		got, want float64
	}{
		{"safe", got.Safe, 103.5},
		{"fast", got.Fast, (103*0.83 + 104*0.85) / 2},
		{"middle", got.Ratio.Middle, 0.84},
		{"low", got.Ratio.Low, 0.80},
		{"high", got.Ratio.High, 0.88},
	} {
		if math.Abs(c.got-c.want) > 1e-5 {
			t.Errorf("%s: %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestTells(t *testing.T) {
	for _, c := range []struct {
		low, high float64
		want      bool
	}{
		{0.8, 0.9, true}, {1.1, 1.2, true}, {0.9, 1.1, false},
		{1, 1.1, false}, {0.9, 1, false}, {1, 1, false},
		{1.000001, 1.1, true}, {0.9, 0.999999, true},
		{0, 0, false}, // a refused price
	} {
		if got := (Ratio{Low: c.low, High: c.high}).Tells(); got != c.want {
			t.Errorf("%v to %v: %v", c.low, c.high, got)
		}
	}
}

func TestPathsNoise(t *testing.T) {
	for _, c := range []struct {
		name       string
		safe, fast [8]float64
		code       Code
	}{
		{"everything exactly 1.2", eight(6, 6), eight(6, 5), Counts},
		{"one nanosecond over", eight(6, 6), eight(6, 4.999999999), TooNoisy},
		{"a ratio of 1.21", eight(12.1, 12.1), eight(12.1, 10), TooNoisy},
		// Both paths move by 1.1, against each other.
		{"the ratios alone", eight(6, 6.6), eight(6.6, 6), TooNoisy},
		{"the safe speeds at 1.2", eight(5, 6), eight(5, 5.5), Counts},
		{"the safe speeds over", eight(5, 6.000000001), eight(5, 5.5), TooNoisy},
		{"the fast speeds at 1.2", eight(5, 5.5), eight(5, 6), Counts},
		{"the fast speeds over", eight(5, 5.5), eight(5, 6.000000001), TooNoisy},
		// A neighbour from round 9 on: every ratio stays 1.
		{"all slower from round 9", [8]float64{10, 10, 10, 10, 12.1, 12.1, 12.1, 12.1},
			[8]float64{10, 10, 10, 10, 12.1, 12.1, 12.1, 12.1}, TooNoisy},
	} {
		p := honestPrice()
		pathTimes(c.safe, c.fast)(&p)
		wantPaths(t, c.name, p, c.code)
	}
}

func TestPathsLoad(t *testing.T) {
	for _, c := range []struct {
		name    string
		threads string
		round   int
		load    float64
		code    Code
	}{
		{"just under 2 before all", "4", 1, 1.999999, Counts},
		{"2 before all", "4", 1, 2, TooBusy},
		{"2 before round 2", "4", 2, 2, Counts},
		{"threads + 2 before round 2", "4", 2, 6, Counts},
		{"over it before round 2", "4", 2, 6.000001, TooBusy},
		{"over it before the last round", "4", 16, 6.000001, TooBusy},
		{"one thread, at", "1", 9, 3, Counts},
		{"one thread, over", "1", 9, 3.000001, TooBusy},
		{"not a number before all", "4", 1, math.NaN(), TooBusy},
		{"not a number later", "4", 7, math.NaN(), TooBusy},
	} {
		p := honestPrice()
		p.Command[2] = c.threads
		p.Rounds[c.round-1].Run.Load = c.load
		wantPaths(t, c.name, p, c.code)
	}
}

func TestPathsThreads(t *testing.T) {
	for _, command := range [][]string{
		nil, {"engine"}, {"engine", "-threads"}, {"engine", "-threads", "0"}, {"engine", "-threads", "-1"},
		{"engine", "-threads", "four"}, {"engine", "-threads=4"}, {"engine", "--threads", "4"},
		{"engine", "-threads", "010"}, {"engine", "-threads", "+4"}, {"engine", "-threads", "04"},
		{"engine", "-threads", "4", "-threads", "4"}, {"engine", "-threads", "4", "-threads=99"},
		{"engine", "-threads", "4", "--threads=99"}, {"engine", "-threads", "4", "--threads", "99"},
	} {
		p := honestPrice()
		p.Command = command
		wantPaths(t, fmt.Sprint(command), p, NoSettings)
	}
}
