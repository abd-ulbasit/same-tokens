package judge

import (
	"fmt"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// apartName is the name of the together rows when a step holds one token.
const apartName = "sent together, calculated apart"

// Table gives the rows for r, in the order of the table: one for every run that
// should be there, also when it is not, and then one for everything that is there
// and should not be. The first "alone" has a row only when it is refused.
//
// The first "alone" is what every answer is compared with, and "alone, again" is
// the control of that comparison. When either is refused, or the second differs,
// nothing else means anything: every row gets that code.
func Table(r record.Record) []Row {
	rows := expectedRows(r)
	base, why := judgeAlone(r)
	if why != nil {
		alone := refused(Row{Name: record.Alone, Asked: r.Questions}, why)
		return append([]Row{alone}, refuseAll(rows, why.code, "nothing to compare with: alone: "+why.words)...)
	}
	if why := base.control(); why != nil {
		return refuseAll(rows, why.code, "no row can be compared: "+why.words)
	}
	for i := range rows {
		if rows[i].Code == Counts { // a row that should not be there is refused already
			rows[i] = base.judge(rows[i])
		}
	}
	return rows
}

// expectedRows are the rows the record says there should be, not yet judged, and
// the refused rows for what it should not hold.
func expectedRows(r record.Record) []Row {
	together := record.Together
	if aloneServer(r).LargestStep == 1 {
		together = apartName
	}
	rows := []Row{{Name: record.AloneAgain}, {Name: together, Run: 1}, {Name: together, Run: 2}, {Name: record.LowMemory}}
	cuts := slices.Clone(r.Cuts)
	if len(cuts) == 0 {
		cuts = []int{0} // a table without the kill must not pass
	}
	for _, name := range []string{record.Finished, record.Killed} {
		for i, cut := range cuts {
			if slices.Index(cuts, cut) == i {
				rows = append(rows, Row{Name: name, Cut: cut})
			}
		}
	}
	for i := range rows {
		rows[i].Asked = r.Questions
		if why := badCut(r, rows[i]); why != nil {
			rows[i] = refused(rows[i], why)
		}
	}
	return append(rows, unexpectedRows(r)...)
}

// badCut refuses a cut that leaves no first part or no second part, and one that
// is listed twice.
func badCut(r record.Record, row Row) *refusal {
	if row.Name != record.Finished && row.Name != record.Killed {
		return nil
	}
	first := slices.Index(r.Cuts, row.Cut)
	if row.Cut <= 0 || row.Cut >= r.Length || slices.Contains(r.Cuts[first+1:], row.Cut) {
		return refuse(Missing, "the cuts must be listed once each, from 1 to %d: make the run again", r.Length-1)
	}
	return nil
}

// unexpectedRows refuses what no row would look at: a file that holds more than
// was asked for was not made by the run it describes.
func unexpectedRows(r record.Record) []Row {
	var rows []Row
	add := func(name string, cut int) {
		row := refused(Row{Name: name, Cut: cut, Asked: r.Questions},
			refuse(Missing, "the file holds a run that nobody asked for: make the run again"))
		if !slices.Contains(rows, row) {
			rows = append(rows, row)
		}
	}
	for _, run := range r.Runs {
		switch {
		case run.Situation == record.Finished && slices.Contains(r.Cuts, run.Cut):
		case run.Cut == 0 && slices.Contains([]string{record.Alone, record.AloneAgain, record.Together, record.LowMemory}, run.Situation):
		default:
			add(run.Situation, run.Cut)
		}
	}
	for _, k := range r.Kills {
		if !slices.Contains(r.Cuts, k.Cut) {
			add(record.Killed, k.Cut)
		}
	}
	return rows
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

// runsOf are the runs of one situation and cut.
func runsOf(r record.Record, situation string, cut int) []record.Run {
	var runs []record.Run
	for _, run := range r.Runs {
		if run.Situation == situation && run.Cut == cut {
			runs = append(runs, run)
		}
	}
	return runs
}

// onlyRuns are the runs of a row, which must be there exactly as often as asked.
// With one "together" run of two, both rows are refused: which of the two it is
// cannot be told.
func onlyRuns(r record.Record, situation string, cut, wanted int) ([]record.Run, *refusal) {
	runs := runsOf(r, situation, cut)
	if len(runs) != wanted {
		return nil, refuse(Missing, "%d runs of this situation in the file, want %d: make the run again", len(runs), wanted)
	}
	return runs, nil
}

func refuse(code Code, format string, args ...any) *refusal {
	return &refusal{code, fmt.Sprintf(format, args...)}
}
