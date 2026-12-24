package main

// How TestEveryLie holds one run of the command against its entry.

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// runLie runs the built command against the fake server with one lie, in a
// folder of its own: state, logs and results file. The limits for an honest
// server are far above what one takes, also on a busy machine.
func runLie(t *testing.T, verb, name, limit string, e entry) (bench, result) {
	t.Helper()
	b := newBench(t)
	more := append([]string{"-limit", limit, "-start-limit", "2m", "-answer-limit", "2m"}, e.flags...)
	if e.oneCut {
		more = append(more, "-cuts", strconv.Itoa(firstCut))
	}
	if e.three {
		b.write("three.json", firstThree(t))
		more = append(more, "-questions", b.path("three.json"))
	}
	// The ghosts of the lie survives are outside what the tool can kill.
	t.Cleanup(func() {
		endGhosts(b)
		noneWithItsFolder(t, b)
	})
	// The logs go with the folder, and a server that ended by itself says why
	// only there.
	t.Cleanup(func() {
		if t.Failed() {
			serversSaid(t, b)
		}
	})
	return b, b.call(append(b.args(verb, "out.json", more...), "-lie", name)...)
}

// firstThree is the file of questions with its first three only.
func firstThree(t *testing.T) string {
	before, _, found := strings.Cut(six, ",\n    {\"number\": 4,")
	if !found {
		t.Fatal("the questions have no number 4 to cut before")
	}
	return before + "\n  ]\n}\n"
}

// serversSaid prints what the fake servers said when they could not go on.
func serversSaid(t *testing.T, b bench) {
	logs, _ := filepath.Glob(b.path("logs/*.log"))
	for _, log := range logs {
		text, _ := os.ReadFile(log)
		for line := range strings.Lines(string(text)) {
			if strings.HasPrefix(line, "fakeserver:") || strings.HasPrefix(line, "panic:") {
				t.Logf("%s: %s", filepath.Base(log), strings.TrimSpace(line))
			}
		}
	}
}

// endGhosts ends the processes that the lie survives leaves outside the server's
// process group. Each server names its own in its log. Most have ended by
// themselves when the test gets here, and their numbers may be another
// program's by then, so only one that still is a fake server on this folder is
// killed, whatever its other flags.
func endGhosts(b bench) {
	logs, _ := filepath.Glob(b.path("logs/*.log"))
	for _, log := range logs {
		text, _ := os.ReadFile(log)
		if _, rest, found := strings.Cut(string(text), "holds the port, pid "); found {
			id, _, _ := strings.Cut(rest, "\n")
			pid, err := strconv.Atoi(id)
			if err != nil || pid <= 1 {
				continue
			}
			// ps fails for a number that nobody has.
			command, _ := exec.Command("ps", "-p", id, "-o", "command=").Output()
			if line := string(command); strings.HasPrefix(line, fakeserver+" ") && strings.Contains(line, b.folder) {
				_ = syscall.Kill(pid, syscall.SIGKILL) // it may have ended
			}
		}
	}
}

// noneWithItsFolder fails when a process that was given the folder of b is still
// there: every server and ghost has it in its flags, and nothing else does. It
// does not look where endGhosts looks, so it notices when that one misses.
func noneWithItsFolder(t *testing.T, b bench) {
	t.Helper()
	// A killed process is listed until the system has collected it.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		out, err := exec.Command("ps", "-A", "-ww", "-o", "pid=,command=").Output()
		if err != nil {
			t.Errorf("listing the processes: %v", err)
			return
		}
		var left []string
		for line := range strings.Lines(string(out)) {
			if strings.Contains(line, b.folder) {
				left = append(left, strings.TrimSpace(line))
			}
		}
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Errorf("left running:\n%s", strings.Join(left, "\n"))
			return
		}
	}
}

// expected are the rows the entry asks for, in the order of the table.
func (e entry) expected(limit string) []judge.Row {
	together := "together"
	if e.apart || limit == "1" {
		together = "sent together, calculated apart"
	}
	all := []judge.Row{{Name: record.AloneAgain}, {Name: together, Run: 1}, {Name: together, Run: 2}, {Name: record.LowMemory}}
	for _, name := range []string{record.Finished, record.Killed} {
		all = append(all, judge.Row{Name: name, Cut: firstCut})
		if !e.oneCut {
			all = append(all, judge.Row{Name: name, Cut: secondCut})
		}
	}
	if e.alone != judge.Counts {
		all = append([]judge.Row{{Name: record.Alone}}, all...)
	}
	for i := range all {
		r := &all[i]
		r.Asked = 6
		if e.three {
			r.Asked = 3
		}
		want := e.rowFor(*r)
		r.Code, r.Changed = want.code, want.changed
		if want.at == afterCut {
			want.at = r.Cut + 1
		}
		r.First, r.Last = want.at, want.at
	}
	return all
}

func (e entry) rowFor(r judge.Row) row {
	switch {
	case e.alone != judge.Counts:
		return refused(e.alone)
	case e.all != judge.Counts:
		return refused(e.all)
	}
	situation := r.Name
	switch r.Name {
	case "sent together, calculated apart":
		situation = record.Together
	case record.Finished:
		situation = "finished"
	}
	if want, found := e.rows[fmt.Sprintf("%s, run %d", situation, r.Run)]; found {
		return want
	}
	return e.rows[situation]
}

// rowName is the name as the table prints it.
func rowName(r judge.Row) string {
	name := r.Name
	if r.Cut != 0 {
		name += ", cut " + strconv.Itoa(r.Cut)
	}
	if r.Run != 0 {
		name += ", run " + strconv.Itoa(r.Run)
	}
	return name
}

// checkRun judges the file that "run" wrote and holds the rows, the exit code
// and the printed table against the entry.
func checkRun(t *testing.T, name string, e entry, limit string) {
	t.Helper()
	b, got := runLie(t, "run", name, limit, e)
	if got.stdout == "" {
		t.Fatalf("limit %s: no table, code %d\n%s", limit, got.code, got.stderr)
	}
	rows := judge.Table(readRecord(t, b, "out.json"))
	want := e.expected(limit)
	if len(rows) != len(want) {
		t.Fatalf("limit %s: %d rows, want %d:\n%s", limit, len(rows), len(want), got.stdout)
	}
	code := 0
	for i, w := range want {
		r := rows[i]
		if w.Code != judge.Counts {
			code = exitRefused
		}
		if w.First == anywhere && r.First > 0 && r.First == r.Last {
			w.First, w.Last = r.First, r.Last
		}
		if rowName(r) != rowName(w) || r.Code != w.Code || r.Asked != w.Asked && r.Code == judge.Counts ||
			r.Changed != w.Changed || r.First != w.First || r.Last != w.Last {
			t.Errorf("limit %s, row %q: code %q, %d of %d changed, first %d to %d (%s)\nwant %q: code %q, %d changed, first %d",
				limit, rowName(r), r.Code, r.Changed, r.Asked, r.First, r.Last, r.Refused,
				rowName(w), w.Code, w.Changed, w.First)
		}
		if e.text != "" && !strings.Contains(r.Refused, e.text) {
			t.Errorf("limit %s, row %q: the refusal does not say %q: %s", limit, rowName(r), e.text, r.Refused)
		}
		printed(t, got.stdout, w)
	}
	if got.code != code {
		t.Errorf("limit %s: exit code %d, want %d\n%s", limit, got.code, code, got.stderr)
	}
	const note = "Killed rows: the first half of a kill is checked less."
	if e.note && !strings.Contains(got.stdout, note) {
		t.Errorf("limit %s: the note about killed rows is not under the table:\n%s", limit, got.stdout)
	}
}

// printed fails unless the table has this row once, with the same verdict and,
// for a row that counts, the same "changed at".
func printed(t *testing.T, table string, w judge.Row) {
	t.Helper()
	verdict := "REFUSED "
	if w.Code == judge.Counts {
		at := "-"
		if w.First != 0 {
			at = strconv.Itoa(w.First)
		}
		if w.First != w.Last {
			at += " to " + strconv.Itoa(w.Last)
		}
		verdict = fmt.Sprintf("%d of %d %s ", w.Changed, w.Asked, at)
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

// checkSpeed is checkRun for "speed".
func checkSpeed(t *testing.T, name string, e entry) {
	t.Helper()
	b, got := runLie(t, "speed", name, normalLimit, e)
	s, err := record.ReadSpeed(bytes.NewReader(b.read("out.json")))
	if err != nil {
		t.Fatalf("%v\n%s", err, got.stderr)
	}
	price := judge.Speed(s)
	code, line := 0, fmt.Sprintf("speed with 1 token per step: normal is %.2f times as fast", price.Ratio)
	if e.speed.code != judge.Counts {
		code, line = exitRefused, ""
		// A refusal is printed as that of a row is.
		printed(t, got.stdout, judge.Row{Name: "speed with 1 token per step", Code: e.speed.code})
	}
	if price.Code != e.speed.code {
		t.Errorf("code %q (%s), want %q", price.Code, price.Refused, e.speed.code)
	}
	if e.speed.code == judge.Counts && !(price.Ratio >= e.speed.low && price.Ratio <= e.speed.high) {
		t.Errorf("normal is %v times as fast, want %v to %v", math.Round(price.Ratio*100)/100, e.speed.low, e.speed.high)
	}
	if got.code != code || !strings.Contains(got.stdout, line) {
		t.Errorf("code %d, want %d, and %q in\n%s%s", got.code, code, line, got.stdout, got.stderr)
	}
}
