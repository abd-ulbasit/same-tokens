package judge

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// What is not where it was asked for, or is there though nobody asked.
func TestMissingAndUnexpected(t *testing.T) {
	drop := func(i int) func(r *record.Record) {
		return func(r *record.Record) { r.Runs = slices.Delete(r.Runs, i, i+1) }
	}
	double := func(i int) func(r *record.Record) {
		return func(r *record.Record) { r.Runs = append(r.Runs, r.Runs[i]) }
	}
	check(t, honest, []ruleCase{
		{name: "no alone", spoil: drop(iAlone), every: Missing},
		{name: "two alone", spoil: double(iAlone), every: Missing},
		{name: "no second alone", spoil: drop(iAgain), every: Missing, control: true},
		{name: "two second alone", spoil: double(iAgain), every: Missing, control: true},
		// Which of the two is there cannot be told, so neither row is filled.
		{name: "one together", spoil: drop(iSecond), refused: map[string]Code{first: Missing, "together#2": Missing}},
		{name: "no together", spoil: func(r *record.Record) { r.Runs = slices.Delete(r.Runs, iFirst, iSecond+1) },
			refused: map[string]Code{first: Missing, "together#2": Missing}},
		{name: "three together", spoil: double(iFirst), refused: map[string]Code{first: Missing, "together#2": Missing}},
		{name: "no low memory", spoil: drop(iLow), refused: one(low, Missing)},
		{name: "two low memory", spoil: double(iLow), refused: one(low, Missing)},
		{name: "no finished run", spoil: drop(iFinished4), refused: one(finished, Missing)},
		{name: "two finished runs", spoil: double(iFinished4), refused: one(finished, Missing)},
		{name: "no kills at a cut", spoil: func(r *record.Record) { r.Kills = slices.Delete(r.Kills, 3, 6) }, refused: one(killed, Missing)},
		{name: "a question not killed", spoil: func(r *record.Record) { r.Kills = slices.Delete(r.Kills, 4, 5) }, refused: one(killed, Missing)},
		{name: "a question killed twice", spoil: func(r *record.Record) { r.Kills = append(r.Kills, *kill(r, 2)) }, refused: one(killed, Missing)},
		{name: "question 0 killed", spoil: func(r *record.Record) {
			r.Kills = append(r.Kills, record.Kill{Question: 0, Cut: 4})
		}, every: Missing, control: true},
		{name: "an unknown question killed", spoil: func(r *record.Record) {
			k := *kill(r, 2)
			k.Question, k.Start = 4, "s0"
			r.Kills = append(r.Kills, k)
		}, every: Missing, control: true},
		{name: "kills at another cut", spoil: func(r *record.Record) {
			r.Kills = append(r.Kills, record.Kill{Question: 1, Cut: 3}, record.Kill{Question: 2, Cut: 3})
		},
			every: Missing, control: true},
		{name: "a run at another cut", spoil: func(r *record.Record) {
			r.Runs = append(r.Runs, record.Run{Situation: record.Finished, Cut: 3}, record.Run{Situation: record.Finished, Cut: 3})
		}, every: Missing, control: true},
		{name: "a run of another name", spoil: func(r *record.Record) { r.Runs = append(r.Runs, record.Run{Situation: "tired"}) }, every: Missing, control: true},
		{name: "kills as a run", spoil: func(r *record.Record) { r.Runs = append(r.Runs, record.Run{Situation: record.Killed, Cut: 4}) }, every: Missing, control: true},
		{name: "alone with a cut", spoil: func(r *record.Record) { r.Runs = append(r.Runs, record.Run{Situation: record.Alone, Cut: 4}) }, every: Missing, control: true},
		// The question as sent when alone is what every other run must have sent.
		{name: "another question", spoil: func(r *record.Record) { a := &r.Runs[iFirst].Answers[1]; a.Sent = change(a.Sent, 1) }, refused: one(first, Missing)},
		{name: "another first part", spoil: func(r *record.Record) { a := &r.Runs[iFinished4].Answers[1]; a.Sent = change(a.Sent, 9) }, refused: one(finished, Missing)},
		{name: "nothing sent alone", spoil: func(r *record.Record) { r.Runs[iAlone].Answers[0].Sent = nil }, every: Missing},
		{name: "a run cut short", spoil: func(r *record.Record) {
			r.Runs[iFirst].Problem, r.Runs[iFirst].Answers = "time limit", nil
		}, refused: one(first, Stopped)},
	})
}

// A head that asks for nothing must not give a table that counts.
func TestHeadWithoutSense(t *testing.T) {
	for name, c := range map[string]struct {
		spoil func(r *record.Record)
		code  Code
	}{
		"no questions":       {func(r *record.Record) { r.Questions = 0 }, Missing},
		"fewer than none":    {func(r *record.Record) { r.Questions = -1 }, Missing},
		"too many questions": {func(r *record.Record) { r.Questions = math.MaxInt }, Missing},
		"no length": {func(r *record.Record) {
			r.Length = 0
			for i := range r.Runs[iAlone].Answers {
				r.Runs[iAlone].Answers[i].Tokens = nil
			}
		}, Missing},
		"empty": {func(r *record.Record) { *r = record.Record{} }, Missing},
	} {
		r := honest()
		c.spoil(&r)
		rows := Table(r)
		if len(rows) == 0 {
			t.Fatalf("%s: no rows", name)
		}
		for _, row := range rows {
			if row.Code != c.code {
				t.Errorf("%s: %s: %q, want %q", name, label(row), row.Code, c.code)
			}
		}
	}
}

// A file whose cuts make no sense refuses every row.
func TestCuts(t *testing.T) {
	bad := func(name string, spoil func(r *record.Record)) {
		r := honest()
		spoil(&r)
		rows := Table(r)
		if len(rows) != 4+2*len(r.Cuts) {
			t.Errorf("%s: rows %v", name, labels(rows))
		}
		for _, row := range rows {
			if row.Code != Missing || !strings.Contains(row.Refused, "the cuts must be listed once each") {
				t.Errorf("%s: %s: %q %q", name, label(row), row.Code, row.Refused)
			}
		}
	}
	with := func(cuts ...int) func(r *record.Record) {
		return func(r *record.Record) { r.Cuts = cuts }
	}
	bad("a cut at the end", with(2, 4, 6, length))
	bad("a cut of 0", with(0, 2, 4, 6))
	bad("a cut below 0", with(2, -1, 4, 6))
	bad("a cut twice", with(2, 4, 6, 4))
	// No cut at all must not be a table without the kill.
	bad("no cuts", func(r *record.Record) { r.Cuts, r.Runs, r.Kills = nil, r.Runs[:iFinished2], nil })

	check(t, honest, []ruleCase{{name: "a cut without its runs", spoil: func(r *record.Record) { r.Cuts = append(r.Cuts, length-1) },
		refused: map[string]Code{"finished by a new request@7": Missing, "killed@7": Missing}}})
	for _, cut := range []int{1, length - 1} {
		r := honest()
		r.Cuts = append(r.Cuts, cut)
		r.Runs = append(r.Runs, honestRun(&r, record.Finished, cut))
		for q := 1; q <= 3; q++ {
			k := honestKill(&r, q, cut)
			k.Received, k.Counts = k.Received[:cut], k.Counts[:cut] // at length-1, one more is all
			r.Kills = append(r.Kills, k)
		}
		if got := refusals(t, Table(r)); len(got) != 0 {
			t.Errorf("a cut of %d: %v", cut, got)
		}
	}
}

// Nothing asked and nothing answered must not look like nothing changed.
func TestNothingAsked(t *testing.T) {
	r := honest()
	r.Questions, r.Kills = 0, nil // a kill of any question would be one nobody asked for
	for i := range r.Runs {
		r.Runs[i].Answers = nil
		r.Runs[i].After = r.Runs[i].Before
	}
	for _, row := range Table(r) {
		if row.Code != Missing {
			t.Errorf("%s: %q", label(row), row.Code)
		}
	}
}
