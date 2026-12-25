package judge_test

// The mistakes a run can have, in any situation: each rule of every run of
// llama.cpp, just outside its limit and, where the honest file is not already
// there, just inside.

import (
	"fmt"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// runCase changes one run. In a table the run may be the second half of a kill,
// in a speed file it is a round.
type runCase struct {
	name     string
	want     judge.Code
	takesOut bool // changes how many answers there are
	spoil    func(d *draw, servers *[]record.Server, run *record.Run)
}

// serverAt finds the server of a run; an entry that is thrown away when none has
// the mark, which happens only after another case took it.
func serverAt(servers *[]record.Server, start string) *record.Server {
	for i := range *servers {
		if (*servers)[i].Start == start {
			return &(*servers)[i]
		}
	}
	return &record.Server{}
}

func one(d *draw, run *record.Run) *record.Answer {
	if len(run.Answers) == 0 {
		return &record.Answer{Tokens: []int{0}, Sent: []int{0}}
	}
	return &run.Answers[d.rng.IntN(len(run.Answers))]
}

func edit(name string, want judge.Code, spoil func(run *record.Run)) runCase {
	return runCase{name: name, want: want, spoil: func(_ *draw, _ *[]record.Server, run *record.Run) { spoil(run) }}
}

func ofAnswer(name string, want judge.Code, spoil func(a *record.Answer)) runCase {
	return runCase{name: name, want: want, spoil: func(d *draw, _ *[]record.Server, run *record.Run) { spoil(one(d, run)) }}
}

func ofServer(name string, want judge.Code, spoil func(s *record.Server)) runCase {
	return runCase{name: name, want: want, spoil: func(_ *draw, servers *[]record.Server, run *record.Run) {
		spoil(serverAt(servers, run.Before.Start))
	}}
}

// fallen are the seven counters, each of which may not fall.
func fallen() []runCase {
	of := []struct {
		name string
		at   func(c *record.Counters) *int64
	}{
		{"calls", func(c *record.Counters) *int64 { return &c.Calls }},
		{"read", func(c *record.Counters) *int64 { return &c.Read }},
		{"cached", func(c *record.Counters) *int64 { return &c.Cached }},
		{"written", func(c *record.Counters) *int64 { return &c.Written }},
		{"pushed", func(c *record.Counters) *int64 { return &c.Pushed }},
		{"lost", func(c *record.Counters) *int64 { return &c.Lost }},
		{"drafts", func(c *record.Counters) *int64 { return &c.Drafts }},
	}
	var all []runCase
	for _, counter := range of {
		all = append(all, edit(counter.name+" fell by 1", judge.Restarted, func(run *record.Run) {
			*counter.at(&run.Before) = max(*counter.at(&run.Before), 1)
			*counter.at(&run.After) = *counter.at(&run.Before) - 1
		}))
	}
	return all
}

// everyRunCases are those of the rules that every run has, rounds included.
func everyRunCases() []runCase {
	all := []runCase{
		edit("stopped", judge.Stopped, func(run *record.Run) { run.Problem = "time limit" }),
		ofAnswer("an answer to another question", judge.Missing, func(a *record.Answer) { a.Question += 20 }),
		ofAnswer("another token sent", judge.Missing, func(a *record.Answer) { a.Sent[len(a.Sent)-1]++ }),
		sentMore("one token more sent", 1),
		sentMore("one token less sent", -1),
		ofAnswer("one token short", judge.WrongLength, func(a *record.Answer) { a.Tokens = a.Tokens[:max(len(a.Tokens)-1, 0)] }),
		ofAnswer("one token too many", judge.WrongLength, func(a *record.Answer) { a.Tokens = append(a.Tokens, 1) }),
		edit("another start mark after", judge.Restarted, func(run *record.Run) { run.After.Start = "another" }),
		edit("one token from the cache, by the counter", judge.Cached, func(run *record.Run) { run.After.Cached = run.Before.Cached + 1 }),
		ofAnswer("one token from the cache, by the answer", judge.Cached, func(a *record.Answer) { a.Cached = 1 }),
		edit("one draft", judge.Drafts, func(run *record.Run) { run.After.Drafts = run.Before.Drafts + 1 }),
		edit("a draft before the run", judge.Drafts, func(run *record.Run) { run.Before.Drafts, run.After.Drafts = 1, 1 }),
		edit("a server that is not listed", judge.NoSettings, func(run *record.Run) { run.Before.Start, run.After.Start = "gone", "gone" }),
		{name: "a server listed twice", want: judge.NoSettings, spoil: func(_ *draw, servers *[]record.Server, run *record.Run) {
			*servers = append(*servers, *serverAt(servers, run.Before.Start))
		}},
		{name: "a server without a mark", want: judge.NoSettings, spoil: func(_ *draw, servers *[]record.Server, run *record.Run) {
			serverAt(servers, run.Before.Start).Start = ""
			run.Before.Start, run.After.Start = "", ""
		}},
		edit("one token more read", judge.OtherTraffic, func(run *record.Run) { run.After.Read++ }),
		edit("one token less read", judge.OtherTraffic, func(run *record.Run) { run.After.Read-- }),
		edit("one token more written", judge.OtherTraffic, func(run *record.Run) { run.After.Written++ }),
		edit("one token less written", judge.OtherTraffic, func(run *record.Run) { run.After.Written-- }),
		{name: "an answer left out", want: judge.Missing, takesOut: true, spoil: func(d *draw, _ *[]record.Server, run *record.Run) {
			if n := len(run.Answers); n > 0 {
				at := d.rng.IntN(n)
				run.Answers = slices.Delete(slices.Clone(run.Answers), at, at+1)
			}
		}},
		{name: "an answer twice", want: judge.Missing, spoil: func(d *draw, _ *[]record.Server, run *record.Run) {
			run.Answers = append(run.Answers, *one(d, run))
		}},
		// The order of the answers in the file says nothing.
		edit("the answers in another order", judge.Counts, func(run *record.Run) { slices.Reverse(run.Answers) }),
		// A counter that stood still did not fall.
		edit("nothing counted as read", judge.OtherTraffic, func(run *record.Run) { run.After.Read = run.Before.Read }),
		edit("nothing counted as written", judge.OtherTraffic, func(run *record.Run) { run.After.Written = run.Before.Written }),
	}
	return append(append(all, fallen()...), cachedCases()...)
}

// cachedCases are larger amounts from a cache: around the 16 tokens of a block of
// our engine, so that "a whole block may be shared" does not pass for llama.cpp.
func cachedCases() []runCase {
	var all []runCase
	for _, n := range []int{15, 16, 17, 32} {
		all = append(all,
			edit(fmt.Sprintf("%d tokens from the cache, by the counter", n), judge.Cached, func(run *record.Run) {
				run.After.Cached = run.Before.Cached + int64(n)
			}),
			ofAnswer(fmt.Sprintf("%d tokens from the cache, by the answer", n), judge.Cached, func(a *record.Answer) { a.Cached = n }))
	}
	return all
}

// sentMore sends one token more or less and counts it as read, or "alone", which
// is held to nothing but the counters, would be refused for those.
func sentMore(name string, by int) runCase {
	return runCase{name: name, want: judge.Missing, spoil: func(d *draw, _ *[]record.Server, run *record.Run) {
		a := one(d, run)
		if by > 0 {
			a.Sent = append(a.Sent, 1)
		} else {
			a.Sent = a.Sent[:max(len(a.Sent)-1, 0)]
		}
		run.After.Read += int64(by)
	}}
}
