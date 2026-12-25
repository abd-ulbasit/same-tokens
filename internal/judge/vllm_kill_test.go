package judge

import (
	"math"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// chained is the honest record with the kills as the tool makes them: the server
// that answers one second half is the next one killed, so its log is not empty
// when its question is sent.
func chained() record.Record {
	r := vllmHonest()
	for i := 1; i < len(r.Kills); i++ {
		before, k := r.Kills[i-1], &r.Kills[i]
		k.Start, k.First.Before = before.Before.Start, *before.After.Steps
		k.First.After.Lines += k.First.Before.Lines
		k.First.After.Reads += k.First.Before.Reads
		k.First.After.Context += k.First.Before.Context
		k.First.After.Next += k.First.Before.Next
	}
	return r
}

// The kill of question 1 at cut 4: its question has 2 tokens and 5 arrived.
func TestVLLMFirstHalf(t *testing.T) {
	x := func(name string, code Code, spoil func(k *record.Kill)) ruleCase {
		c := ruleCase{name: name, spoil: func(r *record.Record) { spoil(kill(r, 1)) }}
		if code != Counts {
			c.refused = one(killed, code)
		}
		return c
	}
	after := func(name string, code Code, spoil func(s *record.Steps)) ruleCase {
		return x(name, code, func(k *record.Kill) { spoil(&k.First.After) })
	}
	cases := []ruleCase{
		x("no log at all", LogDiffers, func(k *record.Kill) { k.First = nil }),
		after("two reads", LogDiffers, func(s *record.Steps) { s.Reads++ }),
		after("no read", LogDiffers, func(s *record.Steps) { s.Reads-- }),
		after("one context token fewer", Cached, func(s *record.Steps) { s.Context-- }),
		after("one context token more", Uncounted, func(s *record.Steps) { s.Context++ }),
		after("a step without a token", LogDiffers, func(s *record.Steps) { s.Lines++ }),
		after("a token without a step", LogDiffers, func(s *record.Steps) { s.Next++ }),
		after("a line for each token that arrived", Counts, func(s *record.Steps) {}),
		after("a line fewer than tokens arrived", LogDiffers, func(s *record.Steps) { s.Lines, s.Next = s.Lines-1, s.Next-1 }),
		after("lines after the last token that arrived", Counts, func(s *record.Steps) { s.Lines, s.Next = s.Lines+3, s.Next+3 }),
		after("an odd line", LogDiffers, func(s *record.Steps) { s.Odd = 1 }),
		after("lines far below", LogDiffers, func(s *record.Steps) { s.Lines = math.MinInt64 }),
		after("reads far below", LogDiffers, func(s *record.Steps) { s.Reads = math.MinInt64 }),
		after("context far below", LogDiffers, func(s *record.Steps) { s.Context = math.MinInt64 }),
		after("next far below", LogDiffers, func(s *record.Steps) { s.Next = math.MinInt64 }),
		x("the reading before is made up", LogDiffers, func(k *record.Kill) { k.First.Before.Lines = 1 }),
		// The rules of every kill come first.
		x("cached in an event", Cached, func(k *record.Kill) { k.Cached = 1 }),
		// The second half is held to the rules of a run.
		x("a line lacking in the second half", LogDiffers, func(k *record.Kill) { k.After.Steps.Lines-- }),
		x("a cache in the second half", Cached, func(k *record.Kill) { k.After.Steps.Context-- }),
		x("cached counted in the second half", Cached, func(k *record.Kill) { k.After.Cached = 1 }),
		x("cached in its answer", NotSaid, func(k *record.Kill) { k.Rest.Cached = 1 }),
	}
	check(t, vllmHonest, cases)
}

// First.Before must be known from the file. The kill of question 1 at cut 4 is
// the fourth; the server it kills answered the second half of the third.
func TestVLLMKilledServerKnown(t *testing.T) {
	if got := refusals(t, Table(chained())); len(got) != 0 {
		t.Fatalf("the tool's order: refused %v", got)
	}
	const here = 3
	var cases []ruleCase
	for name, field := range map[string]func(s *record.Steps) *int64{
		"lines": func(s *record.Steps) *int64 { return &s.Lines }, "odd": func(s *record.Steps) *int64 { return &s.Odd },
		"reads": func(s *record.Steps) *int64 { return &s.Reads }, "context": func(s *record.Steps) *int64 { return &s.Context },
		"next": func(s *record.Steps) *int64 { return &s.Next },
	} {
		for by, change := range map[string]int64{" one more": 1, " one less": -1} {
			cases = append(cases, ruleCase{name: name + by, spoil: func(r *record.Record) {
				*field(&r.Kills[here].First.Before) += change
			}, refused: one(killed, LogDiffers)})
		}
	}
	cases = append(cases,
		ruleCase{name: "asked between the second half and the kill", spoil: func(r *record.Record) {
			k := r.Kills[here].First
			for _, s := range []*record.Steps{&k.Before, &k.After} {
				s.Lines, s.Reads, s.Context, s.Next = s.Lines+8, s.Reads+1, s.Context+5, s.Next+7
			}
		}, refused: one(killed, LogDiffers)},
		ruleCase{name: "its mark in a later kill's second half", spoil: func(r *record.Record) {
			r.Kills[len(r.Kills)-1].After.Start = r.Kills[here].Start
		}, refused: map[string]Code{killed: LogDiffers, "killed@6": Restarted}},
		// Its own row is refused as it is, and this one with it.
		ruleCase{name: "the second half before is of two servers", spoil: func(r *record.Record) {
			r.Kills[here-1].After.Start = "other"
		}, refused: map[string]Code{"killed@2": Restarted, killed: LogDiffers}},
		ruleCase{name: "the second half before began on another", spoil: func(r *record.Record) {
			r.Kills[here-1].Before.Start = "other"
		}, refused: map[string]Code{"killed@2": Restarted, killed: LogDiffers}},
		ruleCase{name: "the second half before has no log", spoil: func(r *record.Record) {
			r.Kills[here-1].After.Steps = nil
		}, refused: map[string]Code{"killed@2": LogDiffers, killed: LogDiffers}},
	)
	check(t, chained, cases)
}

// In no other place of the file may the mark of the killed server stand, and a
// server that answered nothing before has read nothing.
func TestVLLMKilledServerElsewhere(t *testing.T) {
	check(t, vllmHonest, []ruleCase{
		{name: "it had answered a run", spoil: func(r *record.Record) {
			kill(r, 1).Start = r.Runs[iFinished4].Before.Start
		}, refused: one(killed, LogDiffers)},
		// That later kill's second half is then answered by a killed server.
		{name: "it answers a later second half", spoil: func(r *record.Record) {
			kill(r, 1).Start = r.Kills[len(r.Kills)-1].Before.Start
		}, refused: map[string]Code{killed: LogDiffers, "killed@6": SameStart}},
	})
	check(t, vllmHonest, []ruleCase{{name: "two second halves before", spoil: func(r *record.Record) {
		for _, i := range []int{1, 2} {
			r.Kills[i].Before.Start, r.Kills[i].After.Start = kill(r, 1).Start, kill(r, 1).Start
		}
		// Each of the two looks like a server that had answered nothing.
	}, refused: one(killed, LogDiffers)}})
}
