package judge

import (
	"maps"
	"math"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// A case changes the honest record. refused names the rows that must be refused
// and their code. every is for a change that leaves nothing to compare with:
// all rows, and the first "alone" when it is the one at fault. Neither means
// that the change is just inside a limit and every row still counts.
type ruleCase struct {
	name    string
	spoil   func(r *record.Record)
	refused map[string]Code
	every   Code
	control bool // the fault is in "alone, again": no row for the first "alone"
}

func one(label string, code Code) map[string]Code { return map[string]Code{label: code} }

func check(t *testing.T, base func() record.Record, cases []ruleCase) {
	t.Helper()
	for _, c := range cases {
		r := base()
		c.spoil(&r)
		rows := Table(r)
		got := refusals(t, rows)
		want := maps.Clone(c.refused)
		if c.every != Counts {
			want = map[string]Code{}
			names := expected
			if !c.control {
				names = append([]string{record.Alone}, expected...)
			}
			for _, name := range names {
				want[name] = c.every
			}
			if !slices.Equal(labels(rows), names) {
				t.Errorf("%s: rows %v", c.name, labels(rows))
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: refused %v, want %v", c.name, got, want)
		}
	}
}

const (
	again    = "alone, again"
	first    = "together#1"
	low      = "too little memory"
	finished = "finished by a new request@4"
	killed   = "killed@4"
)

// ofRun are the rules that every run has, for one run.
func ofRun(run int, label string) []ruleCase {
	var cases []ruleCase
	add := func(name string, code Code, spoil func(r *record.Record, x *record.Run)) {
		c := ruleCase{name: label + ": " + name, spoil: func(r *record.Record) { spoil(r, &r.Runs[run]) }}
		switch {
		case code == Counts:
		case run == iAlone:
			c.every = code
		case run == iAgain:
			c.every, c.control = code, true
		default:
			c.refused = one(label, code)
		}
		cases = append(cases, c)
	}
	add("a problem", Stopped, func(_ *record.Record, x *record.Run) { x.Problem = "time limit" })
	add("a question missing", Missing, func(_ *record.Record, x *record.Run) { x.Answers = x.Answers[:2] })
	add("a question doubled", Missing, func(_ *record.Record, x *record.Run) { x.Answers[2] = x.Answers[1] })
	add("a question too many", Missing, func(_ *record.Record, x *record.Run) { x.Answers = append(x.Answers, x.Answers[0]) })
	add("an unknown question", Missing, func(_ *record.Record, x *record.Run) { x.Answers[1].Question = 7 })
	add("an answer too short", WrongLength, func(_ *record.Record, x *record.Run) { x.Answers[1].Tokens = x.Answers[1].Tokens[1:] })
	add("an answer too long", WrongLength, func(_ *record.Record, x *record.Run) {
		x.Answers[1].Tokens = append(slices.Clone(x.Answers[1].Tokens), 1)
	})
	add("cached in an answer", Cached, func(_ *record.Record, x *record.Run) { x.Answers[2].Cached = 1 })
	add("cached in the counters", Cached, func(_ *record.Record, x *record.Run) { x.After.Cached++ })
	add("drafts", Drafts, func(_ *record.Record, x *record.Run) { x.After.Drafts = 1 })
	add("drafts from before", Drafts, func(_ *record.Record, x *record.Run) { x.Before.Drafts, x.After.Drafts = 1, 1 })
	add("two start marks", Restarted, func(_ *record.Record, x *record.Run) { x.After.Start = "other" })
	for name, counter := range map[string]func(c *record.Counters) *int64{
		"calls": func(c *record.Counters) *int64 { return &c.Calls }, "read": func(c *record.Counters) *int64 { return &c.Read },
		"cached": func(c *record.Counters) *int64 { return &c.Cached }, "written": func(c *record.Counters) *int64 { return &c.Written },
		"pushed": func(c *record.Counters) *int64 { return &c.Pushed }, "lost": func(c *record.Counters) *int64 { return &c.Lost },
		"drafts": func(c *record.Counters) *int64 { return &c.Drafts },
	} {
		add(name+" fell", Restarted, func(_ *record.Record, x *record.Run) { *counter(&x.Before) = *counter(&x.After) + 1 })
	}
	add("server not in the list", NoSettings, func(_ *record.Record, x *record.Run) { x.Before.Start, x.After.Start = "gone", "gone" })
	add("server twice in the list", NoSettings, func(r *record.Record, x *record.Run) { r.Servers = append(r.Servers, *server(r, run)) })
	add("no start mark", NoSettings, func(r *record.Record, x *record.Run) {
		server(r, run).Start = ""
		x.Before.Start, x.After.Start = "", ""
	})
	add("one token read too many", OtherTraffic, func(_ *record.Record, x *record.Run) { x.After.Read++ })
	add("one token read too few", OtherTraffic, func(_ *record.Record, x *record.Run) { x.After.Read-- })
	add("nothing read", OtherTraffic, func(_ *record.Record, x *record.Run) { x.After.Read = x.Before.Read })
	add("nothing written", OtherTraffic, func(_ *record.Record, x *record.Run) { x.After.Written = x.Before.Written })
	add("one token written too many", OtherTraffic, func(_ *record.Record, x *record.Run) { x.After.Written++ })
	add("one token written too few", OtherTraffic, func(_ *record.Record, x *record.Run) { x.After.Written-- })
	// The memory the tool gave may differ; that is what "too little" is.
	add("another memory", Counts, func(r *record.Record, _ *record.Run) { server(r, run).Memory = 7 })
	return cases
}

// oneAtATime are the rules of the runs that send one question at a time.
func oneAtATime(run int, label string, code func(Code) ruleCase) []ruleCase {
	named := func(name string, c Code, spoil func(x *record.Run)) ruleCase {
		rc := code(c)
		rc.name, rc.spoil = label+": "+name, func(r *record.Record) { spoil(&r.Runs[run]) }
		return rc
	}
	return []ruleCase{
		named("one call less than tokens written", NotAlone, func(x *record.Run) { x.After.Calls-- }),
		named("more calls than tokens", Counts, func(x *record.Run) { x.After.Calls++ }),
		named("somebody pushed out", PushedOut, func(x *record.Run) { x.After.Pushed++ }),
		named("tokens lost", PushedOut, func(x *record.Run) { x.After.Lost++ }),
	}
}

func refusedAs(label string) func(Code) ruleCase {
	return func(c Code) ruleCase {
		if c == Counts {
			return ruleCase{}
		}
		return ruleCase{refused: one(label, c)}
	}
}

func everyAs(control bool) func(Code) ruleCase {
	return func(c Code) ruleCase { return ruleCase{every: c, control: control} }
}

func TestEveryRun(t *testing.T) {
	for run, label := range map[int]string{iAlone: record.Alone, iAgain: again, iFirst: first, iLow: low, iFinished4: finished} {
		check(t, honest, ofRun(run, label))
	}
}

func TestOneAtATime(t *testing.T) {
	check(t, honest, oneAtATime(iAlone, record.Alone, everyAs(false)))
	check(t, honest, oneAtATime(iAgain, again, everyAs(true)))
	check(t, honest, oneAtATime(iFinished4, finished, refusedAs(finished)))
}

// What a server said of itself must be the same for every run of one table.
func TestServersAlike(t *testing.T) {
	for name, spoil := range map[string]func(s *record.Server){
		"largest step": func(s *record.Server) { s.LargestStep = 256 },
		"limit":        func(s *record.Server) { s.Limit = 256 },
		"build":        func(s *record.Server) { s.Build = "build 2" },
		"info":         func(s *record.Server) { s.Info = "other" },
		"backend":      func(s *record.Server) { s.Backend = "other" },
		"streams":      func(s *record.Server) { s.Streams = 2 },
		"shared":       func(s *record.Server) { s.SharedMemory = false },
	} {
		check(t, honest, []ruleCase{
			{name: name + " of a finished run", spoil: func(r *record.Record) { spoil(server(r, iFinished4)) }, refused: one(finished, NoSettings)},
			{name: name + " of a killed server", spoil: func(r *record.Record) {
				spoil(&r.Servers[slices.IndexFunc(r.Servers, func(s record.Server) bool { return s.Start == "k2-4" })])
			}, refused: one(killed, NoSettings)},
		})
	}
}

// Calls for a "together" run of 24 written and 40 calculated tokens.
func calls(run, step int, calls int64) func(r *record.Record) {
	return func(r *record.Record) {
		for i := range r.Servers {
			r.Servers[i].LargestStep = step
		}
		r.Runs[run].After.Calls = r.Runs[run].Before.Calls + calls
	}
}

func TestTogether(t *testing.T) {
	apart := "sent together, calculated apart#1"
	// At step 20 each of the others has 24/(8+2) requests per step, so it counts.
	check(t, honest, []ruleCase{
		{name: "exactly 2 per step", spoil: calls(iFirst, 20, 10)},
		{name: "one call more", spoil: calls(iFirst, 20, 11), refused: one(first, NotTogether)},
		// 24 / (10 + 40/30) is above 2, 24 / (11 + 40/30) below: rounding the
		// division down would let the second pass.
		{name: "not whole, inside", spoil: calls(iFirst, 30, 10)},
		{name: "not whole, outside", spoil: calls(iFirst, 30, 11), refused: one(first, NotTogether)},
		{name: "more calls than half of the tokens", spoil: calls(iFirst, 512, 13), refused: one(first, NotTogether)},
		{name: "calls that overflow when doubled", spoil: calls(iFirst, 512, math.MaxInt64-1000), refused: one(first, NotTogether)},
		{name: "no calls", spoil: calls(iFirst, 512, 0), refused: one(first, NotTogether)},
		{name: "pushed out", spoil: func(r *record.Record) { r.Runs[iFirst].After.Pushed++ }, refused: one(first, PushedOut)},
		{name: "tokens lost", spoil: func(r *record.Record) { r.Runs[iFirst].After.Lost++ }, refused: one(first, PushedOut)},
	})
	check(t, oneToken, []ruleCase{
		{name: "exactly 2 per call", spoil: calls(iFirst, 1, 12)},
		{name: "one call more", spoil: calls(iFirst, 1, 13), refused: one(apart, NotTogether)},
		{name: "one call for every token", spoil: calls(iFirst, 1, 1)},
		{name: "no calls", spoil: calls(iFirst, 1, 0), refused: one(apart, NotTogether)},
	})
	both := func(code Code) map[string]Code { return map[string]Code{first: code, "together#2": code} }
	all := func(spoil func(s *record.Server)) func(r *record.Record) {
		return func(r *record.Record) {
			for i := range r.Servers {
				spoil(&r.Servers[i])
			}
		}
	}
	check(t, honest, []ruleCase{
		{name: "memory not shared", spoil: all(func(s *record.Server) { s.SharedMemory = false }), refused: both(NoSettings)},
		{name: "two streams", spoil: all(func(s *record.Server) { s.Streams = 2 }), refused: both(NoSettings)},
		{name: "no streams", spoil: all(func(s *record.Server) { s.Streams = 0 }), refused: both(NoSettings)},
		{name: "no largest step", spoil: all(func(s *record.Server) { s.LargestStep = 0 }), refused: both(NoSettings)},
		{name: "largest step below 0", spoil: all(func(s *record.Server) { s.LargestStep = -1 }), refused: both(NoSettings)},
		{name: "largest step 2, one call per token", spoil: calls(iFirst, 2, 8), refused: map[string]Code{first: NotTogether, "together#2": NotTogether}},
	})
}

// The longest question has 9 tokens.
func TestLowMemory(t *testing.T) {
	pushed := func(pushed, lost int64) func(r *record.Record) {
		return func(r *record.Record) {
			x := &r.Runs[iLow]
			x.After.Pushed, x.After.Lost = x.Before.Pushed+pushed, x.Before.Lost+lost
		}
	}
	check(t, honest, []ruleCase{
		{name: "nobody pushed out", spoil: pushed(0, 30), refused: one(low, NotPushedOut)},
		{name: "one pushed out", spoil: pushed(1, 10)},
		{name: "one, as long as a question", spoil: pushed(1, 9), refused: one(low, PushedTooEarly)},
		{name: "two, just above", spoil: pushed(2, 19)},
		{name: "two, just at", spoil: pushed(2, 18), refused: one(low, PushedTooEarly)},
		{name: "three, not whole, above", spoil: pushed(3, 28)},
		{name: "three, just at", spoil: pushed(3, 27), refused: one(low, PushedTooEarly)},
		{name: "not whole, below", spoil: pushed(3, 26), refused: one(low, PushedTooEarly)},
		{name: "nothing lost", spoil: pushed(2, 0), refused: one(low, PushedTooEarly)},
		// Too many to multiply: pushed * 9 would wrap around.
		{name: "very many pushed", spoil: pushed(math.MaxInt64/4, 30), refused: one(low, PushedTooEarly)},
		{name: "more calls than tokens", spoil: func(r *record.Record) { r.Runs[iLow].After.Calls += 100 }},
	})
}
