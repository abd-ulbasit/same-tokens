package judge

import (
	"maps"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/own"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// Which rules hold for each kind of server. Each line breaks one rule in one run
// of an honest record of each kind and says what the judge must then answer:
// Counts where that kind has no such rule. A rule that falls out of a kind's
// lists, or gets into them, changes an answer here.
func TestWhichRulesHold(t *testing.T) {
	// The finished run at cut 4, the first "together", "too little memory" and
	// the kill of question 1 at cut 4 are in the same places in both records.
	const run, together, lowRun, killOf = iFinished4, iFirst, iLow, 3
	x := func(spoil func(x *record.Run)) func(r *record.Record) {
		return func(r *record.Record) { spoil(&r.Runs[run]) }
	}
	k := func(spoil func(k *record.Kill)) func(r *record.Record) {
		return func(r *record.Record) { spoil(&r.Kills[killOf]) }
	}
	for name, c := range map[string]struct {
		row           string
		spoil         func(r *record.Record)
		llama, engine Code
	}{
		"stopped":      {finished, x(func(x *record.Run) { x.Problem = "p" }), Stopped, Stopped},
		"missing":      {finished, x(func(x *record.Run) { x.Answers = nil }), Missing, Missing},
		"wrong length": {finished, x(func(x *record.Run) { x.Answers[0].Tokens = nil }), WrongLength, WrongLength},
		"restarted":    {finished, x(func(x *record.Run) { x.After.Start = "o" }), Restarted, Restarted},
		"own run": {finished, func(r *record.Record) {
			// Both cuts' runs on one server, the second starting where the first began.
			r.Runs[run].Before, r.Runs[run].After = r.Runs[run-1].Before, r.Runs[run-1].After
			for i := range r.Runs[run].Answers {
				r.Runs[run].Answers[i].Start = r.Runs[run].Before.Start
			}
		}, Missing, Missing},
		"cached":             {finished, x(func(x *record.Run) { x.After.Cached++ }), Cached, NotSaid},
		"drafts":             {finished, x(func(x *record.Run) { x.After.Drafts = 1 }), Drafts, NotSaid},
		"no server":          {finished, x(func(x *record.Run) { x.Before.Start, x.After.Start = "g", "g" }), NoSettings, NoSettings},
		"other traffic":      {finished, x(func(x *record.Run) { x.After.Read++ }), OtherTraffic, OtherTraffic},
		"not alone":          {finished, x(func(x *record.Run) { x.After.Calls = x.Before.Calls }), NotAlone, NotAlone},
		"pushed out":         {finished, x(func(x *record.Run) { x.After.Pushed++ }), PushedOut, PushedOut},
		"mark":               {finished, x(func(x *record.Run) { x.Answers[0].Start = "o" }), Counts, OtherEngine},
		"counted":            {finished, x(func(x *record.Run) { x.Before.Counted = nil }), Counts, NotSaid},
		"new engine":         {finished, x(func(x *record.Run) { grow(x, 1, 0) }), Counts, Cached},
		"asked":              {finished, x(func(x *record.Run) { grow(x, 0, 1) }), Counts, OtherTraffic},
		"not together":       {first, func(r *record.Record) { r.Runs[together].After.Calls += 100 }, NotTogether, NotTogether},
		"no settings":        {first, func(r *record.Record) { server(r, together).SharedMemory = false }, NoSettings, Counts},
		"not pushed out":     {low, func(r *record.Record) { r.Runs[lowRun].After.Pushed = r.Runs[lowRun].Before.Pushed }, NotPushedOut, NotPushedOut},
		"no rows again":      {low, func(r *record.Record) { r.Runs[lowRun].After.Counted = r.Runs[iAlone].After.Counted }, Counts, PushedTooEarly},
		"no tokens lost":     {low, func(r *record.Record) { r.Runs[lowRun].After.Lost = r.Runs[lowRun].Before.Lost }, PushedTooEarly, Counts},
		"never answered":     {killed, k(func(k *record.Kill) { k.Received, k.Problem = nil, "p" }), Stopped, Stopped},
		"not killed":         {killed, k(func(k *record.Kill) { k.Signal = 0 }), NotKilled, NotKilled},
		"still answers":      {killed, k(func(k *record.Kill) { k.PortClosed = false }), StillAnswers, StillAnswers},
		"stopped kill":       {killed, k(func(k *record.Kill) { k.Problem = "p" }), Stopped, Stopped},
		"cached kill":        {killed, k(func(k *record.Kill) { k.Cached = 1 }), Cached, Cached},
		"too late":           {killed, k(func(k *record.Kill) { k.Final = true }), KilledTooLate, KilledTooLate},
		"lost token":         {killed, k(func(k *record.Kill) { k.Counts = k.Counts[1:] }), LostToken, LostToken},
		"first part":         {killed, k(func(k *record.Kill) { k.Received, k.Counts = k.Received[:3], k.Counts[:3] }), Missing, Missing},
		"same start":         {killed, k(func(k *record.Kill) { k.Before.Start, k.After.Start, k.Rest.Start = k.Start, k.Start, k.Start }), SameStart, SameStart},
		"killed server":      {killed, k(func(k *record.Kill) { k.Start, k.Marked = "g", "g" }), NoSettings, NoSettings},
		"mark of kill":       {killed, k(func(k *record.Kill) { k.Marked = "o" }), Counts, OtherEngine},
		"no fingerprints":    {finished, x(func(x *record.Run) { x.Answers[0].Scores = nil }), Counts, NoScores},
		"none before a kill": {killed, k(func(k *record.Kill) { k.Scores = nil }), Counts, NoScores},
		"a killed run's": {killed, func(r *record.Record) {
			r.Kills[killOf].Start, r.Kills[killOf].Marked = r.Runs[0].Before.Start, r.Runs[0].Before.Start
		}, Counts, Cached},
	} {
		for speaks, kind := range map[string]struct {
			honest func() record.Record
			want   Code
		}{"": {honest, c.llama}, "engine": {engineHonest, c.engine}} {
			r := kind.honest()
			c.spoil(&r)
			want := map[string]Code{}
			if kind.want != Counts {
				want[c.row] = kind.want
			}
			if got := refusals(t, Table(r)); !maps.Equal(got, want) {
				t.Errorf("%s, speaks %q: refused %v, want %v", name, speaks, got, want)
			}
		}
	}
}

// grow raises the rows and the questions of a run of our engine: at its start,
// and by the other number only at its end. In a record of llama.cpp there are
// none.
func grow(x *record.Run, before, more int64) {
	if x.Before.Counted == nil {
		return
	}
	x.Before.Counted.Asked += before
	x.After.Counted.Asked += before + more
}

// The judge's kinds are llama.cpp, our engine and vLLM, and it asks of the
// engine's file the very list that the tool writes. vLLM's rules have tests of
// their own, in vllm_test.go. A kind added later needs its column above, or
// tests of its own.
func TestKinds(t *testing.T) {
	if got := slices.Sorted(maps.Keys(kinds)); !slices.Equal(got, []string{"", own.Kind.Name, "vllm"}) {
		t.Errorf("kinds %q", got)
	}
	if got := kinds[own.Kind.Name].unsaid; !slices.Equal(got, own.Kind.Unsaid) {
		t.Errorf("unsaid %q, the tool writes %q", got, own.Kind.Unsaid)
	}
}

func TestUnknownKind(t *testing.T) {
	said := func(speaks string, unsaid ...string) ruleCase {
		return ruleCase{name: speaks, spoil: func(r *record.Record) { r.Speaks, r.Unsaid = speaks, unsaid },
			every: NotSaid, control: true}
	}
	all := own.Kind.Unsaid
	check(t, engineHonest, []ruleCase{
		said("vllm", all...), said("Engine", all...), said("llama.cpp"),
		said("", all...), said("engine"), said("engine", all[1:]...), said("engine", all[:5]...),
		said("engine", append(slices.Clone(all), "Read")...),
		said("engine", "Lost", "Cached", "Drafts", "LargestStep", "SharedMemory", "Streams"),
	})
	check(t, honest, []ruleCase{said("", "Cached")})
}

// A file of llama.cpp that says it is our engine's lacks what is asked of one.
func TestLlamaUnderTheEnginesName(t *testing.T) {
	check(t, honest, []ruleCase{{name: "its own file renamed", spoil: func(r *record.Record) {
		r.Speaks, r.Unsaid = "engine", own.Kind.Unsaid
	}, every: NotSaid}})
}

func TestBrokenAlike(t *testing.T) {
	broken := func(run int) func(r *record.Record) {
		return func(r *record.Record) { server(r, run).Broken = "rule 1" }
	}
	check(t, engineHonest, []ruleCase{
		{name: "a finished run on the fast path", spoil: broken(iFinished4), refused: one(finished, NoSettings)},
		{name: "again on the fast path", spoil: broken(iAgain), every: NoSettings, control: true},
		{name: "every server on the fast path", spoil: func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Broken, r.Servers[i].Info = "rule 1", r.Servers[i].Info+" broken=1"
			}
		}},
	})
}

// The price of one token per step is llama.cpp's alone.
func TestSpeedOfAnotherKind(t *testing.T) {
	for name, head := range map[string]record.Head{
		"engine": {Speaks: "engine", Unsaid: own.Kind.Unsaid}, "its name alone": {Speaks: "engine"},
		"a list alone": {Unsaid: []string{"Cached"}},
	} {
		s := honestSpeed()
		s.Speaks, s.Unsaid = head.Speaks, head.Unsaid
		got := Speed(s)
		if got != (Price{Code: NotSaid, Refused: got.Refused}) || got.Refused == "" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
