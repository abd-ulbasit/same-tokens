package judge

import (
	"fmt"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// apartName is the name of the together rows when a step holds one token.
const apartName = "sent together, calculated apart"

// Table gives the rows for r, in the order of the table: one for every run that
// should be there, also when it is not. The first "alone" has a row only when it
// is refused.
//
// A file with anything in it that should not be there gives refused rows only.
//
// The first "alone" is what every answer is compared with, and "alone, again" is
// the control of that comparison. When either is refused, or the second differs,
// nothing else means anything: every row gets that code.
func Table(r record.Record) []Row {
	rows := expectedRows(r)
	k, why := kindOf(r.Head)
	if why != nil {
		return refuseAll(rows, why.code, why.words)
	}
	if why := shape(r); why != nil {
		return refuseAll(rows, why.code, "the file is not that of one whole run: "+why.words)
	}
	base, why := judgeAlone(r, k)
	if why != nil {
		alone := refused(Row{Name: record.Alone, Asked: r.Questions}, why)
		return append([]Row{alone}, refuseAll(rows, why.code, "nothing to compare with: alone: "+why.words)...)
	}
	if why := base.control(); why != nil {
		return refuseAll(rows, why.code, "no row can be compared: "+why.words)
	}
	for i := range rows {
		rows[i] = base.judge(rows[i])
	}
	return rows
}

// expectedRows are the rows the record says there should be, not yet judged.
func expectedRows(r record.Record) []Row {
	rows := []Row{{Name: record.AloneAgain}, {Name: togetherName(r, 1), Run: 1}, {Name: togetherName(r, 2), Run: 2}, {Name: record.LowMemory}}
	for _, name := range []string{record.Finished, record.Killed} {
		for _, cut := range r.Cuts {
			rows = append(rows, Row{Name: name, Cut: cut})
		}
	}
	for i := range rows {
		rows[i].Asked = r.Questions
	}
	return rows
}

// togetherName is the one place the name of a "together" row is chosen. A step
// of one token, alone or in that run, is never called together.
func togetherName(r record.Record, run int) string {
	steps := []int{aloneServer(r).LargestStep}
	if runs := runsOf(r, record.Together, 0); len(runs) == 2 {
		s, _ := findServer(r, r.Runs[runs[run-1]].Before.Start)
		steps = append(steps, s.LargestStep)
	}
	if slices.Contains(steps, 1) {
		return apartName
	}
	return record.Together
}

// shape refuses a file that does not list its cuts once each, or holds a run or
// a kill nobody asked for. Such a file was not made by the run it describes, so
// no row of it can be trusted. It comes before every other rule.
func shape(r record.Record) *refusal {
	if why := cutsShape(r); why != nil {
		return why
	}
	for _, run := range r.Runs {
		asked := run.Situation == record.Finished && slices.Contains(r.Cuts, run.Cut) ||
			run.Cut == 0 && slices.Contains([]string{record.Alone, record.AloneAgain, record.Together, record.LowMemory}, run.Situation)
		if !asked {
			return refuse(Missing, "a run of %q at cut %d, which was not asked for: make the run again", run.Situation, run.Cut)
		}
	}
	for _, k := range r.Kills {
		if !slices.Contains(r.Cuts, k.Cut) || k.Question < 1 || k.Question > r.Questions {
			return refuse(Missing, "a kill of question %d at cut %d, which was not asked for: make the run again", k.Question, k.Cut)
		}
	}
	return nil
}

// cutsShape wants at least one cut, each once, each leaving a first and a second
// part. Without a cut the table would lack the kill and still pass.
func cutsShape(r record.Record) *refusal {
	bad := len(r.Cuts) == 0
	for i, cut := range r.Cuts {
		bad = bad || cut <= 0 || cut >= r.Length || slices.Contains(r.Cuts[i+1:], cut)
	}
	if bad {
		return refuse(Missing, "the cuts must be listed once each, from 1 to %d, and there must be one: make the run again", r.Length-1)
	}
	return nil
}

func refused(row Row, why *refusal) Row {
	return Row{Name: row.Name, Cut: row.Cut, Run: row.Run, Asked: row.Asked, Code: why.code, Refused: why.words}
}

func refuseAll(rows []Row, code Code, words string) []Row {
	for i := range rows {
		rows[i] = refused(rows[i], &refusal{code, words})
	}
	return rows
}

// runsOf says where in the file the runs of one situation and cut are.
func runsOf(r record.Record, situation string, cut int) []int {
	var at []int
	for i, run := range r.Runs {
		if run.Situation == situation && run.Cut == cut {
			at = append(at, i)
		}
	}
	return at
}

// onlyRuns are the runs of a row, which must be there exactly as often as asked.
// With one "together" run of two, both rows are refused: which of the two it is
// cannot be told.
func onlyRuns(r record.Record, situation string, cut, wanted int) ([]int, *refusal) {
	at := runsOf(r, situation, cut)
	if len(at) != wanted {
		return nil, refuse(Missing, "%d runs of this situation in the file, want %d: make the run again", len(at), wanted)
	}
	return at, nil
}

func refuse(code Code, format string, args ...any) *refusal {
	return &refusal{code, fmt.Sprintf(format, args...)}
}
