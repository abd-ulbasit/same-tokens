package judge

import (
	"math"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func TestEngineHonest(t *testing.T) {
	rows := Table(engineHonest())
	if got := refusals(t, rows); len(got) != 0 || !slices.Equal(labels(rows), expected) {
		t.Fatalf("refused %v, rows %v", got, labels(rows))
	}
	for _, row := range rows {
		// 3 answers of 8 tokens. After a cut by a new request the first ones were
		// not calculated again; after a kill those that arrived before it count.
		want := Row{Name: row.Name, Cut: row.Cut, Run: row.Run, Asked: 3, Compared: 24}
		if row.Name == record.Finished {
			want.Compared = 3 * (length - row.Cut)
		}
		switch label(row) {
		case first, "together#2":
			want.PerStep = 2.4 // 24 tokens in 10 steps
		case low:
			want.Pushed = 2
		}
		if row != want {
			t.Errorf("%+v, want %+v", row, want)
		}
	}
}

// engineRun are the rules of every run, for one run of our engine.
func engineRun(run int, label string) []ruleCase {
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
	in := func(name string, code Code, spoil func(x *record.Run)) {
		add(name, code, func(_ *record.Record, x *record.Run) { spoil(x) })
	}
	in("a problem", Stopped, func(x *record.Run) { x.Problem = "time limit" })
	in("a question missing", Missing, func(x *record.Run) { x.Answers = x.Answers[:2] })
	in("an answer too short", WrongLength, func(x *record.Run) { x.Answers[1].Tokens = x.Answers[1].Tokens[1:] })
	in("two start marks", Restarted, func(x *record.Run) { x.After.Start = "other" })
	in("steps fell", Restarted, func(x *record.Run) { x.Before.Calls = x.After.Calls + 1 })
	in("cached in an answer", NotSaid, func(x *record.Run) { x.Answers[2].Cached = 1 })
	in("cached before", NotSaid, func(x *record.Run) { x.Before.Cached, x.After.Cached = 1, 1 })
	in("cached after", NotSaid, func(x *record.Run) { x.After.Cached = 1 })
	in("lost before", NotSaid, func(x *record.Run) { x.Before.Lost, x.After.Lost = 1, 1 })
	in("lost after", NotSaid, func(x *record.Run) { x.After.Lost = 1 })
	in("drafts before", NotSaid, func(x *record.Run) { x.Before.Drafts, x.After.Drafts = 1, 1 })
	in("drafts after", NotSaid, func(x *record.Run) { x.After.Drafts = 1 })
	add("a largest step", NotSaid, func(r *record.Record, _ *record.Run) { server(r, run).LargestStep = 512 })
	add("shared memory", NotSaid, func(r *record.Record, _ *record.Run) { server(r, run).SharedMemory = true })
	add("streams", NotSaid, func(r *record.Record, _ *record.Run) { server(r, run).Streams = 1 })
	in("no count before", NotSaid, func(x *record.Run) { x.Before.Counted = nil })
	in("no count after", NotSaid, func(x *record.Run) { x.After.Counted = nil })
	// The rows and questions still grow by the right number: only the start is wrong.
	// An engine that has worked before is not new, whatever it says it was asked.
	in("steps before", Cached, func(x *record.Run) { x.Before.Calls++; x.After.Calls++ })
	in("read before", Cached, func(x *record.Run) { x.Before.Read++; x.After.Read++ })
	in("written before", Cached, func(x *record.Run) { x.Before.Written += 3; x.After.Written += 3 })
	in("pushed before", Cached, func(x *record.Run) { x.Before.Pushed++; x.After.Pushed++ })
	// Counts that fell or are below 0 are not calculated with.
	in("rows fell", Restarted, func(x *record.Run) { x.After.Counted.Rows = math.MinInt64 })
	in("asked fell", Restarted, func(x *record.Run) { x.After.Counted.Asked = -1 })
	in("rows below 0 before", Restarted, func(x *record.Run) { x.Before.Counted.Rows = -1 })
	in("asked below 0 before", Restarted, func(x *record.Run) { x.Before.Counted.Asked = -1 })
	in("asked before", Cached, func(x *record.Run) { x.Before.Counted.Asked++; x.After.Counted.Asked++ })
	in("rows before", Cached, func(x *record.Run) { x.Before.Counted.Rows++; x.After.Counted.Rows++ })
	add("server not in the list", NoSettings, func(_ *record.Record, x *record.Run) { x.Before.Start, x.After.Start = "gone", "gone" })
	in("an answer with another mark", OtherEngine, func(x *record.Run) { x.Answers[1].Start = "other" })
	in("an answer with no mark", OtherEngine, func(x *record.Run) { x.Answers[0].Start = "" })
	in("one token read too many", OtherTraffic, func(x *record.Run) { x.After.Read++ })
	in("one token written too few", OtherTraffic, func(x *record.Run) { x.After.Written-- })
	in("one question too many", OtherTraffic, func(x *record.Run) { x.After.Counted.Asked++ })
	in("one question too few", OtherTraffic, func(x *record.Run) { x.After.Counted.Asked-- })
	add("another memory", Counts, func(r *record.Record, _ *record.Run) { server(r, run).Memory = 7 })
	return cases
}

// exactRun are the sum, for a run in which nobody may be pushed out.
func exactRun(run int, label string) []ruleCase {
	named := func(name string, code Code, spoil func(x *record.Run)) ruleCase {
		c := ruleCase{name: label + ": " + name, spoil: func(r *record.Record) { spoil(&r.Runs[run]) }}
		switch run {
		case iAlone:
			c.every = code
		case iAgain:
			c.every, c.control = code, true
		default:
			c.refused = one(label, code)
		}
		return c
	}
	return []ruleCase{
		named("no row calculated", Cached, func(x *record.Run) { x.After.Counted.Rows = 0 }),
		named("one row fewer", Cached, func(x *record.Run) { x.After.Counted.Rows-- }),
		named("one row more", Uncounted, func(x *record.Run) { x.After.Counted.Rows++ }),
		// A push-out explains more rows, and is the reason given.
		named("pushed out", PushedOut, func(x *record.Run) { x.After.Pushed++; x.After.Counted.Rows += 9 }),
	}
}

func TestEngineEveryRun(t *testing.T) {
	for run, label := range map[int]string{iAlone: record.Alone, iAgain: again, iFirst: first, iLow: low, iFinished4: finished} {
		check(t, engineHonest, engineRun(run, label))
	}
	for run, label := range map[int]string{iAlone: record.Alone, iAgain: again, iFirst: first, iFinished4: finished} {
		check(t, engineHonest, exactRun(run, label))
	}
}

func TestEngineOneAtATime(t *testing.T) {
	less := func(run int) func(r *record.Record) {
		return func(r *record.Record) { r.Runs[run].After.Calls-- }
	}
	check(t, engineHonest, []ruleCase{
		{name: "alone, one step less", spoil: less(iAlone), every: NotAlone},
		{name: "again, one step less", spoil: less(iAgain), every: NotAlone, control: true},
		{name: "finished, one step less", spoil: less(iFinished4), refused: one(finished, NotAlone)},
		// Steps that only read.
		{name: "more steps than tokens", spoil: func(r *record.Record) { r.Runs[iFinished4].After.Calls += 9 }},
		{name: "again on the engine of alone", spoil: func(r *record.Record) {
			x := &r.Runs[iAgain]
			x.Before.Start, x.After.Start = "s0", "s0"
			for i := range x.Answers {
				x.Answers[i].Start = "s0"
			}
		}, every: Missing, control: true},
	})
}

// The answers have 8 tokens and 24 are written: 8 to 12 steps.
func TestEngineTogether(t *testing.T) {
	steps := func(n int64) func(r *record.Record) {
		return func(r *record.Record) { r.Runs[iFirst].After.Calls = r.Runs[iFirst].Before.Calls + n }
	}
	check(t, engineHonest, []ruleCase{
		{name: "exactly 2 per step", spoil: steps(12)},
		{name: "one step more", spoil: steps(13), refused: one(first, NotTogether)},
		{name: "as many steps as tokens in an answer", spoil: steps(8)},
		{name: "fewer steps than an answer has tokens", spoil: steps(7), refused: one(first, NotTogether)},
		{name: "no steps", spoil: steps(0), refused: one(first, NotTogether)},
		{name: "steps that overflow when doubled", spoil: steps(math.MaxInt64 - 100), refused: one(first, NotTogether)},
	})
}

// The longest question has 40 tokens and the run has 2 push-outs.
func TestEngineLowMemory(t *testing.T) {
	over := func(pushed, again int64) func(r *record.Record) {
		return func(r *record.Record) {
			x := &r.Runs[iLow]
			x.After.Pushed = x.Before.Pushed + pushed
			x.After.Counted.Rows = 97 + again
		}
	}
	early := one(low, PushedTooEarly)
	check(t, engineHonest, []ruleCase{
		{name: "nobody pushed out", spoil: over(0, 90), refused: one(low, NotPushedOut)},
		{name: "just above", spoil: over(2, 81)},
		{name: "just at", spoil: over(2, 80), refused: early},
		{name: "one push-out, just above", spoil: over(1, 41)},
		{name: "one push-out, just at", spoil: over(1, 40), refused: early},
		{name: "pushed out while still reading", spoil: over(1, 32), refused: early},
		{name: "one request pushed out twice", spoil: over(2, 100)},
		{name: "nothing calculated again", spoil: over(2, 0), refused: early},
		{name: "one row fewer than the questions need", spoil: over(2, -1), refused: one(low, Cached)},
	})
}

// block gives two questions, or two requests with their answers, the same first
// tokens. q and from count from 0.
func (a asked) block(q, from, same int) asked {
	whole := slices.Concat(a.questions[from], a.answers[from])[:same]
	n := min(same, len(a.questions[q]))
	copy(a.questions[q], whole[:n])
	copy(a.answers[q], whole[n:])
	return a
}

// short are three questions of 12 tokens: a block reaches into their answers.
func short() asked {
	a := usual()
	for q := range a.questions {
		a.questions[q] = tokens(100*(q+1), 12)
	}
	return a
}

// tiny is usual with a first question that, with its answer, is shorter than a
// block.
func tiny() asked {
	a := usual()
	a.questions[0] = tokens(100, 4)
	return a
}

func twoTiny() asked {
	a := tiny()
	a.questions[1] = tokens(200, 4)
	return a
}

// Questions 3 and 1 begin alike. That is seen in "too little memory", and by the
// kill of question 1 whose engine had answered for question 3: at cuts 4 and 6.
// In the other runs the sum would see it, and this record does not say so.
func TestSameBeginning(t *testing.T) {
	seen := map[string]Code{low: Cached, killed: Cached, "killed@6": Cached}
	rowsAgain := func(a asked) func() record.Record {
		return func() record.Record { return a.record() }
	}
	for name, c := range map[string]struct {
		asked asked
		want  map[string]Code
	}{
		"16 the same":                      {usual().block(0, 2, 16), seen},
		"after one that keeps nothing":     {tiny().block(2, 1, 16), map[string]Code{low: Cached, "killed@2": Cached, killed: Cached, "killed@6": Cached}},
		"15 the same":                      {usual().block(0, 2, 15), nil},
		"16 the same, part of the answers": {short().block(0, 2, 16), seen},
		"15 the same, part of the answers": {short().block(0, 2, 15), nil},
		// Neither request is a block long, one killed right after the other.
		"two that keep nothing": {twoTiny(), nil},
	} {
		check(t, rowsAgain(c.asked), []ruleCase{{name: name, spoil: func(*record.Record) {}, refused: c.want}})
	}
}

// A request shorter than a block keeps nothing, however alike.
func TestFirstBlock(t *testing.T) {
	if _, ok := firstBlock(tokens(1, 8), tokens(9, 7)); ok {
		t.Error("15 tokens are not a block")
	}
	for _, n := range []int{8, 9} {
		got, ok := firstBlock(tokens(1, 8), tokens(9, n))
		if !ok || !slices.Equal(got[:], tokens(1, 16)) {
			t.Errorf("%d tokens: %v, %v", 8+n, got, ok)
		}
	}
}

// Kill 3 of the record is that of question 1 at cut 4. Its engine, e3, answered
// the second half of question 3 at cut 2 before.
func TestEngineKill(t *testing.T) {
	const here, before = 3, 2
	k := func(name string, code Code, spoil func(k *record.Kill)) ruleCase {
		return ruleCase{name: name, spoil: func(r *record.Record) { spoil(&r.Kills[here]) }, refused: one(killed, code)}
	}
	check(t, engineHonest, []ruleCase{
		k("lines with another mark", OtherEngine, func(k *record.Kill) { k.Marked = "other" }),
		k("lines with no mark", OtherEngine, func(k *record.Kill) { k.Marked = "" }),
		k("cached in the first half", Cached, func(k *record.Kill) { k.Cached = 1 }),
		k("not killed", NotKilled, func(k *record.Kill) { k.Signal = -1 }),
		k("second half: one row fewer", Cached, func(k *record.Kill) { k.After.Counted.Rows-- }),
		k("second half: one row more", Uncounted, func(k *record.Kill) { k.After.Counted.Rows++ }),
		k("second half: two questions", OtherTraffic, func(k *record.Kill) { k.After.Counted.Asked++ }),
		k("second half: asked before", Cached, func(k *record.Kill) { k.Before.Counted.Asked++; k.After.Counted.Asked++ }),
		k("second half: no count", NotSaid, func(k *record.Kill) { k.After.Counted = nil }),
		k("second half: cached before", NotSaid, func(k *record.Kill) { k.Before.Cached, k.After.Cached = 1, 1 }),
		k("second half: another mark", OtherEngine, func(k *record.Kill) { k.Rest.Start = "other" }),
		k("second half: one step less", NotAlone, func(k *record.Kill) { k.After.Calls-- }),
		k("second half: pushed out", PushedOut, func(k *record.Kill) { k.After.Pushed++ }),
	})
}

func TestEngineKilledHadAnswered(t *testing.T) {
	const here = 3 // question 1 at cut 4, engine e3
	as := func(r *record.Record, mark string) { r.Kills[here].Start, r.Kills[here].Marked = mark, mark }
	check(t, engineHonest, []ruleCase{
		{name: "nothing, on an engine of its own", spoil: func(r *record.Record) {
			addEngine(r, "own", 256)
			as(r, "own")
		}},
		{name: "a run", spoil: func(r *record.Record) { as(r, r.Runs[iFinished4].Before.Start) }, refused: one(killed, Cached)},
		{name: "a run that ended on it", spoil: func(r *record.Record) { r.Runs[iFinished4].After.Start = "e3" },
			refused: map[string]Code{killed: Cached, finished: Restarted}},
		// The kill of question 2 at cut 2 is moved onto e3 as well. It comes
		// first in the file, and alone it would leave nothing to find.
		{name: "two second halves", spoil: func(r *record.Record) {
			x := &r.Kills[1]
			x.Before.Start, x.After.Start, x.Rest.Start = "e3", "e3", "e3"
		}, refused: one(killed, Cached)},
	})
}

// What is wrong with the one second half before is wrong for both rows: its own,
// and that of the engine that is then killed.
func TestEngineKilledSecondHalfBefore(t *testing.T) {
	const before = 2 // question 3 at cut 2
	x := func(name string, its Code, spoil func(x *record.Kill)) ruleCase {
		return ruleCase{name: name, spoil: func(r *record.Record) { spoil(&r.Kills[before]) },
			refused: map[string]Code{"killed@2": its, killed: Cached}}
	}
	check(t, engineHonest, []ruleCase{
		{name: "exactly the cut arrived of it", spoil: func(r *record.Record) {
			x := &r.Kills[before]
			x.Received, x.Counts, x.Scores = x.Received[:2], x.Counts[:2], x.Scores[:2]
		}},
		x("a problem", Stopped, func(x *record.Kill) { x.Problem = "no answer" }),
		x("another token with the same scores", Contradiction, func(x *record.Kill) { x.Rest.Tokens[1]++ }),
		{name: "another token with other scores", spoil: func(r *record.Record) {
			r.Kills[before].Rest.Tokens[1]++
			r.Kills[before].Rest.Scores[1] = otherPrint
		}},
		x("asked before", Cached, func(x *record.Kill) { x.Before.Counted.Asked = 1 }),
		x("rows before", Cached, func(x *record.Kill) { x.Before.Counted.Rows = 1 }),
		x("asked not at all", OtherTraffic, func(x *record.Kill) { x.After.Counted.Asked = 0 }),
		x("steps before", Cached, func(x *record.Kill) { x.Before.Calls++; x.After.Calls++ }),
		x("read before", Cached, func(x *record.Kill) { x.Before.Read++; x.After.Read++ }),
		x("written before", Cached, func(x *record.Kill) { x.Before.Written++; x.After.Written++ }),
		x("pushed before", Cached, func(x *record.Kill) { x.Before.Pushed++; x.After.Pushed++ }),
		// Work that no question of the file explains, one counter at a time. Its
		// own row refuses it, so it cannot speak for the engine killed next. More
		// steps alone are honest, a step may only read: fewer are not.
		x("read more", OtherTraffic, func(x *record.Kill) { x.After.Read += 50 }),
		x("written more", OtherTraffic, func(x *record.Kill) { x.After.Written += 30 }),
		x("a step fewer", NotAlone, func(x *record.Kill) { x.After.Calls-- }),
		x("pushed out", PushedOut, func(x *record.Kill) { x.After.Pushed++ }),
		x("rows more", Uncounted, func(x *record.Kill) { x.After.Counted.Rows += 79 }),
		x("a question more", OtherTraffic, func(x *record.Kill) { x.After.Counted.Asked++ }),
		x("asked twice", OtherTraffic, func(x *record.Kill) { x.After.Counted.Asked = 2 }),
		x("no count before", NotSaid, func(x *record.Kill) { x.Before.Counted = nil }),
		x("no count after", NotSaid, func(x *record.Kill) { x.After.Counted = nil }),
		x("two marks", Restarted, func(x *record.Kill) { x.After.Start = "other" }),
		x("nothing arrived of it", Missing, func(x *record.Kill) { x.Received, x.Counts = x.Received[:1], x.Counts[:1] }),
		x("its answer is not in the file", Missing, func(x *record.Kill) { x.Rest = record.Answer{} }),
		x("another question was sent", Missing, func(x *record.Kill) { x.Rest.Sent = slices.Concat(x.Rest.Sent, []int{1}) }),
		x("its answer is short", WrongLength, func(x *record.Kill) { x.Rest.Tokens = x.Rest.Tokens[1:] }),
	})
}

// The mark of the engine that is killed stands in its own first half and in the
// whole of one earlier second half, and nowhere else. e3 is that engine, kill 3
// that of question 1 at cut 4; kill 1, of question 2 at cut 2, is another.
func TestEngineMarks(t *testing.T) {
	const mark, other = "e3", 1
	there := func(name string, its Code, row string, spoil func(r *record.Record)) ruleCase {
		return ruleCase{name: name, spoil: spoil, refused: map[string]Code{row: its, killed: Cached}}
	}
	half := func(name string, its Code, spoil func(x *record.Kill)) ruleCase {
		return there(name, its, "killed@2", func(r *record.Record) { spoil(&r.Kills[other]) })
	}
	answers := func(name string, run int, row string) ruleCase {
		return there(name, OtherEngine, row, func(r *record.Record) { r.Runs[run].Answers[1].Start = mark })
	}
	check(t, engineHonest, []ruleCase{
		half("another second half ended on it", Restarted, func(x *record.Kill) { x.After.Start = mark }),
		half("another second half's answer", OtherEngine, func(x *record.Kill) { x.Rest.Start = mark }),
		half("another second half ended on it and answered", Restarted, func(x *record.Kill) {
			x.After.Start, x.Rest.Start = mark, mark
		}),
		half("another second half began on it", Restarted, func(x *record.Kill) { x.Before.Start = mark }),
		half("another first half's lines", OtherEngine, func(x *record.Kill) { x.Marked = mark }),
		answers("answers of too little memory", iLow, low),
		answers("an answer of a finished run", iFinished6, "finished by a new request@6"),
		there("a run that only began on it", Restarted, finished, func(r *record.Record) { r.Runs[iFinished4].Before.Start = mark }),
		// Its only second half is one that came after its kill.
		there("a later second half", SameStart, "killed@6", func(r *record.Record) {
			addEngine(r, "own", 256)
			r.Kills[3].Start, r.Kills[3].Marked = "own", "own"
			x := &r.Kills[7]
			x.Before.Start, x.After.Start, x.Rest.Start = "own", "own", "own"
		}),
	})
}

// The honest records start at 0, where a rule that forgets to subtract, or adds,
// is not seen. So the rules that subtract are asked directly, about counters
// that start above it.
func TestEngineRulesSubtract(t *testing.T) {
	a := usual()
	var r record.Record
	s := subject{run: a.run(&r, record.Together, 0), length: length}
	for _, c := range []*record.Counters{&s.run.Before, &s.run.After} {
		c.Calls, c.Written, c.Pushed = c.Calls+100, c.Written+1000, c.Pushed+5
		c.Counted.Asked, c.Counted.Rows = c.Counted.Asked+7, c.Counted.Rows+500
	}
	s.run.After.Calls -= 14 // 24 tokens in 10 steps
	for name, rule := range map[string]rule{"asked": askedOnce, "rows": rowsAddUp, "together": twoPerStep} {
		if why := rule(s); why != nil {
			t.Errorf("%s: %s", name, why.words)
		}
	}
	s.run.After.Calls += 3 // 13 steps are too many for 24 tokens, whatever was written before
	if twoPerStep(s) == nil {
		t.Error("together: 13 steps counted")
	}
	s.run.After.Pushed += 2
	s.run.After.Counted.Rows += 81 // 2 push-outs, the longest question has 40
	if why := againTooFew(40)(s); why != nil {
		t.Errorf("again: %s", why.words)
	}
}
