package main

// How a run of the command on the fake of our engine is made and held against
// its entry.

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// runEngine runs the command on the test binary as the engine, in the bench's
// folder. more are the tool's flags, served the engine's.
func (b bench) runEngine(questions string, more, served []string) result {
	b.t.Helper()
	b.write("questions.json", questions)
	b.engineScript("")
	args := []string{"run", "-server", "engine", "-o", b.path("out.json"), "-questions", b.path("questions.json"),
		"-logs", b.path("logs"), "-length", strconv.Itoa(engineAnswer), "-at-once", "4", "-cuts", strconv.Itoa(engineCut),
		"-memory", strconv.Itoa(engineMemory), "-low-memory", strconv.Itoa(engineLowBlock),
		"-start-limit", "2m", "-answer-limit", "2m"}
	args = append(args, more...)
	args = append(args, "--", b.path("engine.sh"), "-state", b.folder, "-together", "8", "-blocks", "{memory}",
		"--port", "{port}", "-meet", askedTogether(strings.Count(questions, `"number"`)))
	return b.call(append(args, served...)...)
}

// askedTogether makes the first questions of the third to the fifth engine wait
// for each other: together twice, and too little memory. 4 are asked at once.
func askedTogether(questions int) string {
	return fake.Meeting{First: 3, Last: 5, Size: min(4, questions)}.String()
}

// held makes the answers that will be killed wait for the kill.
func held(length int) []string {
	return []string{"-hold-after", strconv.Itoa(enginesBefore), "-hold-length", strconv.Itoa(length)}
}

func runEngineLie(t *testing.T, name string, e engineEntry) (bench, result) {
	t.Helper()
	b := newBench(t)
	t.Cleanup(func() {
		if t.Failed() {
			serversSaid(t, b)
		}
	})
	served := []string{"-lie", name}
	if !e.free {
		served = append(served, held(engineAnswer)...)
	}
	return b, b.runEngine(three, e.flags, served)
}

// expected are the rows the entry asks for, in the order of the table.
func (e engineEntry) expected(asked int) []judge.Row {
	all := []judge.Row{{Name: record.AloneAgain}, {Name: record.Together, Run: 1}, {Name: record.Together, Run: 2},
		{Name: record.LowMemory}, {Name: record.Finished, Cut: engineCut}, {Name: record.Killed, Cut: engineCut}}
	if e.alone != judge.Counts {
		all = append([]judge.Row{{Name: record.Alone}}, all...)
	}
	for i := range all {
		r := &all[i]
		r.Asked = asked
		want := e.rowFor(*r)
		r.Code, r.Refused, r.Changed, r.OtherScores = want.code, want.says, want.changed, want.scores
		if want.changed > 0 {
			r.First, r.Last = want.at, want.at
		}
		if want.scores > 0 {
			r.ScoresFirst, r.ScoresLast = want.at, want.at
		}
	}
	return all
}

func (e engineEntry) rowFor(r judge.Row) engineRow {
	switch {
	case e.alone != judge.Counts:
		return engineRefused(e.alone, e.text)
	case e.all != judge.Counts:
		return engineRefused(e.all, e.text)
	}
	situation := r.Name
	if r.Name == record.Finished {
		situation = "finished"
	}
	if want, found := e.each[fmt.Sprintf("%s, run %d", situation, r.Run)]; found {
		return want
	}
	return e.each[situation]
}

// checkEngineRun holds the rows of the file, the exit code and the printed table
// against the entry.
func checkEngineRun(t *testing.T, b bench, got result, e engineEntry) {
	t.Helper()
	if got.stdout == "" {
		t.Fatalf("no table, code %d\n%s", got.code, got.stderr)
	}
	r := readRecord(t, b, "out.json")
	holdRows(t, got, judge.Table(r), e.expected(r.Questions))
	const note = "Killed rows: the first half of a kill is checked less."
	if e.note && !strings.Contains(got.stdout, note) {
		t.Errorf("the note about killed rows is not under the table:\n%s", got.stdout)
	}
}

// For a row that is refused, want holds words of the refusal in Refused.
func holdRows(t *testing.T, got result, rows, want []judge.Row) {
	t.Helper()
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d:\n%s", len(rows), len(want), got.stdout)
	}
	code := 0
	for i, w := range want {
		r := rows[i]
		if w.Code != judge.Counts {
			code = exitRefused
			r.Asked = w.Asked // a refused row has no numbers
		}
		if w.First == anywhere && r.First > 0 && r.First == r.Last {
			w.First, w.Last = r.First, r.Last
		}
		if w.ScoresFirst == anywhere {
			w.ScoresFirst, w.ScoresLast = w.First, w.Last
		}
		// What a row compared and how full its steps were is no verdict.
		w.Compared, w.PerStep, w.PerCall, w.Pushed = r.Compared, r.PerStep, r.PerCall, r.Pushed
		refusal, says := r.Refused, w.Refused
		r.Refused, w.Refused = "", ""
		if r != w {
			t.Errorf("row %q: %+v (%s)\nwant %+v", rowName(w), r, refusal, w)
		}
		if w.Code != judge.Counts && (says == "" || !strings.Contains(refusal, says)) {
			t.Errorf("row %q: the refusal must say %q: %s", rowName(w), says, refusal)
		}
		printedEngine(t, got.stdout, w)
	}
	if got.code != code {
		t.Errorf("exit code %d, want %d\n%s", got.code, code, got.stderr)
	}
}

// printedEngine fails unless the table has this row once, with the same verdict
// and, for a row that counts, the same four columns.
func printedEngine(t *testing.T, table string, w judge.Row) {
	t.Helper()
	columns := func(n, first, last int) string {
		at := "-"
		if first != 0 {
			at = strconv.Itoa(first)
		}
		if first != last {
			at += " to " + strconv.Itoa(last)
		}
		return fmt.Sprintf("%d of %d %s ", n, w.Asked, at)
	}
	verdict := "REFUSED "
	if w.Code == judge.Counts {
		verdict = columns(w.Changed, w.First, w.Last) + columns(w.OtherScores, w.ScoresFirst, w.ScoresLast)
	}
	var found []string
	for line := range strings.Lines(table) {
		if rest, is := strings.CutPrefix(line, rowName(w)+"  "); is {
			found = append(found, strings.Join(strings.Fields(rest), " ")+" ")
		}
	}
	if len(found) != 1 || !strings.HasPrefix(found[0], verdict) {
		t.Errorf("the printed table must have one row %q with %q:\n%s", rowName(w), strings.TrimSpace(verdict), table)
	}
}
