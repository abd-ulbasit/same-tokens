package judge

import (
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// onServerOf moves a run to the server of an earlier one. Its counters go on
// from where that one stopped, less "back" calls.
func onServerOf(r *record.Record, run, of int, back int64) {
	x, before := &r.Runs[run], r.Runs[of].After
	work := x.After
	work.Calls, work.Read, work.Cached = work.Calls-x.Before.Calls, work.Read-x.Before.Read, work.Cached-x.Before.Cached
	work.Written, work.Pushed, work.Lost = work.Written-x.Before.Written, work.Pushed-x.Before.Pushed, work.Lost-x.Before.Lost
	x.Before, x.After = before, before
	x.Before.Calls -= back
	x.After.Calls += work.Calls - back
	x.After.Read, x.After.Written = before.Read+work.Read, before.Written+work.Written
}

func TestTwoRunsThatOverlap(t *testing.T) {
	check(t, honest, []ruleCase{
		{name: "one together run stored twice", spoil: func(r *record.Record) { r.Runs[iSecond] = r.Runs[iFirst] }, refused: one("together#2", Missing)},
		{name: "the same server, one after the other", spoil: func(r *record.Record) { onServerOf(r, iSecond, iFirst, 0) }},
		{name: "one call before the other ended", spoil: func(r *record.Record) { onServerOf(r, iSecond, iFirst, 1) }, refused: one("together#2", Missing)},
	})
	r := honest()
	r.Runs[iSecond] = r.Runs[iFirst]
	if words := Table(r)[2].Refused; !strings.Contains(words, "overlap") || !strings.Contains(words, `run 3 of the file, "together"`) {
		t.Errorf("words %q", words)
	}
}

// Each counter on its own shows that two runs overlap.
func TestEveryCounterShowsAnOverlap(t *testing.T) {
	for name, counter := range map[string]func(c *record.Counters) *int64{
		"calls": func(c *record.Counters) *int64 { return &c.Calls }, "read": func(c *record.Counters) *int64 { return &c.Read },
		"cached": func(c *record.Counters) *int64 { return &c.Cached }, "written": func(c *record.Counters) *int64 { return &c.Written },
		"pushed": func(c *record.Counters) *int64 { return &c.Pushed }, "lost": func(c *record.Counters) *int64 { return &c.Lost },
		"drafts": func(c *record.Counters) *int64 { return &c.Drafts },
	} {
		r := honest()
		onServerOf(&r, iSecond, iFirst, 0)
		*counter(&r.Runs[iFirst].After)++
		if row := Table(r)[2]; row.Code != Missing || !strings.Contains(row.Refused, "overlap") {
			t.Errorf("%s: %q %q", name, row.Code, row.Refused)
		}
	}
}

// Only "missing" stands before compare. Should it ever let a list through that
// is not one answer for each question, that must not read as 0 changed.
func TestCompareRefusesWhatItCannotCompare(t *testing.T) {
	alone := honest().Runs[iAlone].Answers
	var row Row
	why := base{alone: alone}.compare(&row, alone[:2], 0)
	if why == nil || why.code != Missing || why.words != "not one answer for each question: make the run again" {
		t.Errorf("got %+v", why)
	}
}

// A request writes at most one token in a call, and answers have 8.
func TestCallsThatCannotBe(t *testing.T) {
	apart := "sent together, calculated apart#1"
	check(t, honest, []ruleCase{
		{name: "as many calls as an answer has tokens", spoil: calls(iFirst, 512, 8)},
		{name: "one call less", spoil: calls(iFirst, 512, 7), refused: one(first, NotTogether)},
		{name: "one call for everything", spoil: calls(iFirst, 512, 1), refused: one(first, NotTogether)},
	})
	check(t, oneToken, []ruleCase{
		{name: "as many calls as an answer has tokens", spoil: calls(iFirst, 1, 8)},
		{name: "one call less", spoil: calls(iFirst, 1, 7), refused: one(apart, NotTogether)},
	})
}

// After a restart every counter is lower, and what it then holds says nothing.
func TestARestartIsNotCalledDraftsOrCache(t *testing.T) {
	check(t, honest, []ruleCase{{name: "every counter fell", spoil: func(r *record.Record) {
		x := &r.Runs[iFirst]
		x.Before = record.Counters{Start: x.Before.Start, Calls: 5000, Read: 5000, Cached: 5000, Written: 5000, Pushed: 5000, Lost: 5000, Drafts: 5000}
		x.After = record.Counters{Start: x.Before.Start, Calls: 8, Read: 16, Cached: 1, Written: 24, Drafts: 1}
		x.Answers[0].Cached = 1
	}, refused: one(first, Restarted)}})
}

// An incomplete character: the count runs ahead of what arrives, and the answer
// ends before the cut is reached.
func TestALostTokenIsNotCalledTooLate(t *testing.T) {
	lost := func(counts ...int) func(r *record.Record) {
		return func(r *record.Record) {
			k := kill(r, 2)
			arrived(k, len(counts))
			k.Counts, k.Final = counts, true
		}
	}
	check(t, honest, []ruleCase{
		{name: "half arrive", spoil: lost(2, 4, 6, 8), refused: one(killed, LostToken)},
		{name: "one arrives", spoil: lost(8), refused: one(killed, LostToken)},
		{name: "a third arrive", spoil: lost(3, 6, 8), refused: one(killed, LostToken)},
		{name: "one too few", spoil: lost(1, 2, 3, 4, 5, 6, 8), refused: one(killed, LostToken)},
		{name: "all arrive", spoil: lost(1, 2, 3, 4, 5, 6, 7, 8), refused: one(killed, KilledTooLate)},
	})
}

func TestNotKilledSaysWhatWasSeen(t *testing.T) {
	for signal, want := range map[int]string{
		-1: "question 2: the server ended by itself, no signal ended it: see its log. The run noted: no answer in 10 minutes",
		0:  "question 2: the server was never killed, Kill did not run: see its log. The run noted: no answer in 10 minutes",
		15: "question 2: signal 15 ended the server, not our kill: see its log. The run noted: no answer in 10 minutes",
	} {
		r := honest()
		kill(&r, 2).Signal, kill(&r, 2).Problem = signal, "no answer in 10 minutes"
		if got := Table(r)[8].Refused; got != want {
			t.Errorf("signal %d: %q", signal, got)
		}
	}
}

func TestSecondHalfFromADeadServer(t *testing.T) {
	answeredBy := func(k *record.Kill, start string) { k.Before.Start, k.After.Start = start, start }
	check(t, honest, []ruleCase{
		{name: "killed for an earlier question", spoil: func(r *record.Record) { answeredBy(kill(r, 2), kill(r, 1).Start) }, refused: one(killed, SameStart)},
		{name: "killed at an earlier cut", spoil: func(r *record.Record) { answeredBy(kill(r, 2), r.Kills[0].Start) }, refused: one(killed, SameStart)},
		{name: "a later question, at an earlier cut", spoil: func(r *record.Record) { answeredBy(kill(r, 2), r.Kills[2].Start) }, refused: one(killed, SameStart)},
		{name: "a later question, earlier in the file", spoil: func(r *record.Record) {
			answeredBy(kill(r, 2), kill(r, 3).Start)
			*kill(r, 2), *kill(r, 3) = *kill(r, 3), *kill(r, 2)
		}, refused: one(killed, SameStart)},
		{name: "an earlier question, later in the file", spoil: func(r *record.Record) {
			answeredBy(kill(r, 2), kill(r, 1).Start)
			*kill(r, 1), *kill(r, 2) = *kill(r, 2), *kill(r, 1)
		}, refused: one(killed, SameStart)},
	})
}
