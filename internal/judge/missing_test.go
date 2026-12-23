package judge

import (
	"maps"
	"math"
	"slices"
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
		}, refused: one(killed, Missing)},
		{name: "an unknown question killed", spoil: func(r *record.Record) {
			k := *kill(r, 2)
			k.Question, k.Start = 4, "s0"
			r.Kills = append(r.Kills, k)
		}, refused: one(killed, Missing)},
		{name: "kills at another cut", spoil: func(r *record.Record) {
			r.Kills = append(r.Kills, record.Kill{Question: 1, Cut: 3}, record.Kill{Question: 2, Cut: 3})
		},
			refused: one("killed@3", Missing)},
		{name: "a run at another cut", spoil: func(r *record.Record) {
			r.Runs = append(r.Runs, record.Run{Situation: record.Finished, Cut: 3}, record.Run{Situation: record.Finished, Cut: 3})
		}, refused: one("finished by a new request@3", Missing)},
		{name: "a run of another name", spoil: func(r *record.Record) { r.Runs = append(r.Runs, record.Run{Situation: "tired"}) }, refused: one("tired", Missing)},
		{name: "kills as a run", spoil: func(r *record.Record) { r.Runs = append(r.Runs, record.Run{Situation: record.Killed, Cut: 4}) }, refused: one(killed, Missing)},
		{name: "alone with a cut", spoil: func(r *record.Record) { r.Runs = append(r.Runs, record.Run{Situation: record.Alone, Cut: 4}) }, refused: one("alone@4", Missing)},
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
		}, WrongLength},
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

func TestCuts(t *testing.T) {
	bad := func(cut int) map[string]Code {
		return map[string]Code{label(Row{Name: record.Finished, Cut: cut}): Missing, label(Row{Name: record.Killed, Cut: cut}): Missing}
	}
	with := func(cut int) func(r *record.Record) {
		return func(r *record.Record) { r.Cuts = append(r.Cuts, cut) }
	}
	check(t, honest, []ruleCase{
		{name: "a cut at the end", spoil: with(length), refused: bad(length)},
		{name: "a cut below 0", spoil: with(-1), refused: bad(-1)},
		{name: "a cut without its runs", spoil: with(length - 1), refused: bad(length - 1)},
	})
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
	r := honest()
	r.Cuts = []int{2, 4, 6, 4}
	want := map[string]Code{finished: Missing, killed: Missing}
	rows := Table(r)
	if got := refusals(t, rows); !maps.Equal(got, want) || !slices.Equal(labels(rows), expected) {
		t.Errorf("a cut twice: %v in %v", got, labels(rows))
	}
	// No cut at all must not be a table without the kill.
	r = honest()
	r.Cuts, r.Runs, r.Kills = nil, r.Runs[:iFinished2], nil
	want = map[string]Code{record.Finished: Missing, record.Killed: Missing}
	if got := refusals(t, Table(r)); !maps.Equal(got, want) {
		t.Errorf("no cuts: %v", got)
	}
	// A cut of 0 has no first part. It gets rows that are refused.
	r = honest()
	r.Cuts = append(r.Cuts, 0)
	got := Table(r)
	if n := len(refusals(t, got)); n != 2 || len(got) != len(expected)+2 {
		t.Errorf("a cut of 0: %v", refusals(t, got))
	}
}

// Many runs nobody asked for, of one kind, make one row.
func TestOneRowForWhatWasNotAskedFor(t *testing.T) {
	r := honest()
	r.Runs = append(r.Runs, record.Run{Situation: "tired"}, record.Run{Situation: "tired"})
	r.Kills = append(r.Kills, record.Kill{Cut: 3}, record.Kill{Cut: 3})
	want := append(slices.Clone(expected), "tired", "killed@3")
	if got := labels(Table(r)); !slices.Equal(got, want) {
		t.Errorf("rows %v", got)
	}
}

// Answers of one token leave no cut, but the other rows can count.
func TestAnswersOfOneToken(t *testing.T) {
	r := honest()
	r.Length = 1
	for i := range r.Runs[:iFinished2] {
		run := &r.Runs[i]
		for q := range run.Answers {
			run.Answers[q].Tokens = run.Answers[q].Tokens[:1]
		}
		run.After.Written = run.Before.Written + 3
	}
	r.Runs[iFirst].After.Calls, r.Runs[iSecond].After.Calls = r.Runs[iFirst].Before.Calls+1, r.Runs[iSecond].Before.Calls+1
	r.Cuts, r.Runs, r.Kills = nil, r.Runs[:iFinished2], nil
	want := map[string]Code{record.Finished: Missing, record.Killed: Missing}
	if got := refusals(t, Table(r)); !maps.Equal(got, want) {
		t.Errorf("refused %v", got)
	}
}

// Nothing asked and nothing answered must not look like nothing changed.
func TestNothingAsked(t *testing.T) {
	r := honest()
	r.Questions = 0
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
