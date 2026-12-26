package main

// How a run of the command on the fake of vLLM is made and held against what the
// design says of it.
//
// A file made off Linux, or on a processor with none of the features that choose
// vLLM's code, names no feature, and the judge refuses every row of it for that.
// So the feature is written into the file there, and the verdicts are those that
// "show" gives for it. On the machines of CI nothing is written, and the file is
// that of the run.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The numbers of every run here. Six questions of 20 to 25 tokens with answers of
// 64 need 3 blocks of 32 each, and 8 of the 9 blocks can be had: who joined
// last is pushed out, after its answer has begun.
const (
	vllmQuestions       = 6
	vllmAnswer, vllmCut = 64, 32
	vllmMemory, vllmLow = 128, 9
	vllmKills           = vllmQuestions
	playedFeatures      = "avx2"
)

// sixLonger is a file of vllmQuestions questions of 20 tokens and more.
func sixLonger(t *testing.T) string {
	t.Helper()
	var questions []map[string]any
	for i := range vllmQuestions {
		var tokens []int
		for j := range 20 + i {
			tokens = append(tokens, 1000*(i+1)+j)
		}
		questions = append(questions, map[string]any{"number": i + 1, "text": "q", "tokens": tokens})
	}
	text, err := json.Marshal(map[string]any{"model": "fake", "commit": "0", "questions": questions})
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// vllmPlan is one run: the lie, and what differs from the design's command.
type vllmPlan struct {
	lie, dtype, late, first string
	flags                   []string // for the tool
}

// vllmRun is a run that was made.
type vllmRun struct {
	bench
	got    result
	record record.Record // with a feature of the processor
	shown  result        // what "show" says of record
}

func runVLLM(t *testing.T, p vllmPlan) vllmRun {
	t.Helper()
	b := newBench(t)
	t.Cleanup(func() {
		if t.Failed() {
			serversSaid(t, b)
		}
	})
	b.write("questions.json", sixLonger(t))
	b.vllmScript(p.first)
	if p.dtype == "" {
		p.dtype = "float32"
	}
	if p.late == "" {
		p.late = "0"
	}
	args := []string{"run", "-server", "vllm", "-o", b.path("out.json"), "-questions", b.path("questions.json"),
		"-also", b.path("questions.json"), "-logs", b.path("logs"), "-length", strconv.Itoa(vllmAnswer),
		"-at-once", strconv.Itoa(vllmQuestions), "-cuts", strconv.Itoa(vllmCut),
		"-memory", strconv.Itoa(vllmMemory), "-low-memory", strconv.Itoa(vllmLow),
		"-start-limit", "2m", "-answer-limit", "2m"}
	args = append(args, p.flags...)
	args = append(args, "--", b.path("vllm.sh"), "-state", b.folder, "-lie", p.lie,
		"-questions", strconv.Itoa(vllmQuestions), "-late", p.late,
		"--host", "127.0.0.1", "--port", "{port}", "--served-model-name", "m", "--dtype", p.dtype, "--seed", "0",
		"--no-enable-prefix-caching", "--enable-logging-iteration-details", "--max-num-batched-tokens", "2048",
		"--no-async-scheduling", "--block-size", "32", "--max-model-len", "256",
		"--num-gpu-blocks-override", "{memory}")
	run := vllmRun{bench: b, got: b.call(args...)}
	if run.got.stdout == "" {
		t.Fatalf("no table, code %d\n%s", run.got.code, run.got.stderr)
	}
	// What is read back is what was printed, and the file is the one written.
	if again := b.call("show", b.path("out.json")); again.stdout != run.got.stdout || again.code != run.got.code {
		t.Errorf("show says, with code %d:\n%s\nthe run said, with code %d:\n%s",
			again.code, again.stdout, run.got.code, run.got.stdout)
	}
	run.record = readRecord(t, b, "out.json")
	if !bytes.Equal(writtenAs(t, run.record), b.read("out.json")) {
		t.Error("reading the file and writing it again gives other bytes")
	}
	features, err := featuresFor(run.record.Features, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	run.record.Features = features
	run.shown = run.show(t, "seen", run.record)
	return run
}

// featuresFor gives the features the file is judged with: what the run found, or
// the played ones where the machine has none to find. On Linux on amd64, where CI
// runs, it has: none there means that the tool lost them, and writing some here
// would hide that.
func featuresFor(found, goos, goarch string) (string, error) {
	switch {
	case found != "":
		return found, nil
	case goos == "linux" && goarch == "amd64":
		return "", errors.New("the file names no processor features, and on linux/amd64 it must")
	}
	return playedFeatures, nil
}

func TestFeaturesAreWrittenOnlyWhereThereAreNone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		found, goos, goarch, want string
		refused                   bool
	}{
		{found: "avx2 avx512f", goos: "linux", goarch: "amd64", want: "avx2 avx512f"},
		{goos: "linux", goarch: "amd64", refused: true},
		{goos: "linux", goarch: "arm64", want: playedFeatures},
		{goos: "darwin", goarch: "arm64", want: playedFeatures},
	} {
		got, err := featuresFor(c.found, c.goos, c.goarch)
		if got != c.want || (err != nil) != c.refused {
			t.Errorf("%q on %s/%s: %q, error %v", c.found, c.goos, c.goarch, got, err)
		}
	}
}

func writtenAs(t *testing.T, r record.Record) []byte {
	t.Helper()
	var text bytes.Buffer
	if err := record.Write(&text, r); err != nil {
		t.Fatal(err)
	}
	return text.Bytes()
}

func (run vllmRun) show(t *testing.T, name string, r record.Record) result {
	t.Helper()
	run.write(name+".json", string(writtenAs(t, r)))
	return run.call("show", run.path(name+".json"))
}

// vllmRefusal is a row that is refused: its code and words of the refusal.
type vllmRefusal struct {
	code judge.Code
	says string
}

// vllmVerdict is what a table must say. A row that nothing speaks of counts with
// 0 changed. all refuses "alone", and with it every row.
type vllmVerdict struct {
	all  vllmRefusal
	rows map[string]vllmRefusal // by the name of the row as printed
}

var vllmRowNames = []string{"alone, again", "together, run 1", "together, run 2", "too little memory",
	"finished by a new request, cut 32", "killed, cut 32"}

// holdVLLM holds the judge's rows of the file, the printed table and the exit
// code against the verdict: every row is there, and no other is refused.
func holdVLLM(t *testing.T, shown result, r record.Record, v vllmVerdict) {
	t.Helper()
	names := vllmRowNames
	if v.all.code != judge.Counts {
		names = append([]string{"alone"}, names...)
	}
	rows := judge.Table(r)
	var got []string
	for _, row := range rows {
		got = append(got, rowName(row))
	}
	if !slices.Equal(got, names) {
		t.Fatalf("the rows are %q, want %q:\n%s", got, names, shown.stdout)
	}
	exit := 0
	for _, row := range rows {
		want := v.rows[rowName(row)]
		if v.all.code != judge.Counts {
			want = v.all
		}
		printed := fmt.Sprintf("0 of %d - ", vllmQuestions)
		if want.code != judge.Counts {
			exit, printed = exitRefused, "REFUSED "
		}
		if row.Code != want.code || !strings.Contains(row.Refused, want.says) || (want.says == "") != (row.Refused == "") {
			t.Errorf("row %q: %q %q, want %q %q", rowName(row), row.Code, row.Refused, want.code, want.says)
		}
		if want.code == judge.Counts && (row.Changed != 0 || row.Asked != vllmQuestions) {
			t.Errorf("row %q: %d of %d changed", rowName(row), row.Changed, row.Asked)
		}
		lines := 0
		for line := range strings.Lines(shown.stdout) {
			if rest, is := strings.CutPrefix(line, rowName(row)+"  "); is {
				lines++
				if !strings.HasPrefix(strings.Join(strings.Fields(rest), " ")+" ", printed) {
					t.Errorf("row %q is printed as %q, want %q", rowName(row), rest, printed)
				}
			}
		}
		if lines != 1 {
			t.Errorf("row %q is printed %d times:\n%s", rowName(row), lines, shown.stdout)
		}
	}
	if shown.code != exit {
		t.Errorf("exit code %d, want %d\n%s", shown.code, exit, shown.stderr)
	}
}

// pushedOut is how many requests the counters say were pushed out with little
// memory, and how many more reads than questions the log has there.
func (run vllmRun) pushedOut(t *testing.T) (counted, read int64) {
	t.Helper()
	at := slices.IndexFunc(run.record.Runs, func(r record.Run) bool { return r.Situation == record.LowMemory })
	if at < 0 || run.record.Runs[at].After.Steps == nil {
		t.Fatal("no run with little memory and a log")
	}
	low := run.record.Runs[at]
	return low.After.Pushed - low.Before.Pushed, low.After.Steps.Reads - low.Before.Steps.Reads - vllmQuestions
}
