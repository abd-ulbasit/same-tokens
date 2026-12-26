package main

// The real engine program with the tiny model of reference/, run through the
// whole command on both paths. The fake server and the judge could share a
// mistake; this engine was not written for either of them.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

const (
	tinyAnswer = 240
	tinyCut    = 8 // early: the whole answer must not be sent before the kill
)

// tinyQuestions are 12 questions of 4 to 15 tokens of which no two begin alike.
// All are shorter than a block, so none finds another's.
func tinyQuestions(t *testing.T) string {
	t.Helper()
	var all []map[string]any
	for i := range 12 {
		tokens := make([]int, 4+i)
		for j := range tokens {
			tokens[j] = 1 + (5*i+11*j)%63 // the tiny model knows 64 tokens
		}
		all = append(all, map[string]any{"number": i + 1, "text": "q", "tokens": tokens})
	}
	text, err := json.Marshal(map[string]any{"model": "tiny", "commit": "0", "questions": all})
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// tinyScript writes tiny.sh, which starts the engine at program. The engines that
// are asked at once, the third to the fifth of a run (both "together" and "too
// little memory"), get the test binary in front: see front_test.go.
func (b bench) tinyScript(program string) string {
	b.t.Helper()
	b.write("tiny.sh", fmt.Sprintf("#!/bin/sh\ncd '%s'\necho $$ >>pids\ncase $(($(wc -l <pids))) in\n"+
		"3 | 4 | 5) %s='%s' exec '%s' \"$@\" ;;\nesac\nexec '%s' \"$@\"\n",
		b.folder, asFront, program, os.Args[0], program))
	return b.path("tiny.sh")
}

// tinyRun puts the engine at program through a whole run.
func tinyRun(b bench, program string, more ...string) (record.Record, result) {
	b.t.Helper()
	model, err := filepath.Abs("../../reference/tiny/model.safetensors")
	if err != nil {
		b.t.Fatal(err)
	}
	got := b.call(append([]string{"run", "-server", "engine", "-o", b.path("out.json"), "-questions", b.path("q.json"),
		"-logs", b.path("logs"), "-length", strconv.Itoa(tinyAnswer), "-cuts", strconv.Itoa(tinyCut),
		"-memory", "256", "-low-memory", "40",
		// A front that lost a question makes three rows wait this long: less than the minute
		// that a plant has, so that the test says what is wrong.
		"-answer-limit", "15s", "--", b.tinyScript(program), "-serve", "127.0.0.1:{port}",
		"-model", model, "-sizes", "tiny", "-together", "8", "-blocks", "{memory}"},
		more...)...)
	if got.stdout == "" {
		b.t.Fatalf("no table, code %d\n%s", got.code, got.stderr)
	}
	return readRecord(b.t, b, "out.json"), got
}

func TestTinyEngine(t *testing.T) {
	t.Parallel()
	program := t.TempDir() + "/engine"
	if said, err := exec.Command("go", "build", "-o", program, "../engine").CombinedOutput(); err != nil {
		t.Fatalf("building the engine: %v: %s", err, said)
	}
	for _, path := range []struct {
		name string
		more []string
		fast bool
	}{{"safe", nil, false}, {"fast", []string{"-break-rule-1"}, true}} {
		t.Run(path.name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			b.write("q.json", tinyQuestions(t))
			r, got := tinyRun(b, program, path.more...)
			checkTiny(t, r, got, path.fast)
			// Without this the run could again depend on who is faster.
			if batches := strings.Fields(string(b.read("batches"))); !slices.Equal(batches, []string{"8", "8", "8"}) {
				t.Errorf("the batches held %q, want 8 questions three times", batches)
			}
		})
	}
}

// checkTiny holds every row. On the safe path nothing differs. On the fast one
// the two "together" rows must show other scores: without that the safe table
// would prove nothing. What the other rows say there is not asked.
func checkTiny(t *testing.T, r record.Record, got result, fast bool) {
	t.Helper()
	rows := judge.Table(r)
	var names []string
	code := 0
	for _, row := range rows {
		names = append(names, row.Name)
		// The one row that may end in two ways. The tiny engine is so quick that
		// it can have sent all 240 tokens before the signal arrives, also at a
		// cut of 8. That is seldom and not never, and it depends on who is faster,
		// which no test may. That a kill counts is held with the fake, which
		// waits before its last token.
		if row.Name == record.Killed && row.Code == judge.KilledTooLate {
			code = exitRefused
			continue
		}
		together := row.Name == record.Together
		differs := row.Changed != 0 || row.OtherScores != 0
		if row.Code != judge.Counts || row.Asked != 12 || !fast && differs || fast && together && row.OtherScores == 0 {
			t.Errorf("row %q: %+v", rowName(row), row)
		}
	}
	want := []string{record.AloneAgain, record.Together, record.Together, record.LowMemory, record.Finished, record.Killed}
	if !slices.Equal(names, want) || got.code != code {
		t.Errorf("rows %q, code %d, want %q, %d\n%s%s", names, got.code, want, code, got.stdout, got.stderr)
	}
	if path := map[bool]string{false: "\nPath: safe: ", true: "rule 1"}[fast]; !strings.Contains(got.stdout, path) {
		t.Errorf("the table does not say %q:\n%s", path, got.stdout)
	}
}
