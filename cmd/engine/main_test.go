package main

// These tests run the built command on the tiny model, as a script would: what
// matters is the exit code, what goes to which stream and what is left on disk.

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

const tiny = "../../reference/tiny/"

// tool is the built command. Run with -count=1: "go test" does not see the
// sources of what is built here.
var tool string

func TestMain(m *testing.M) {
	// A test starts this binary again to run the whole command on a model that
	// no size of the command names.
	if sum := os.Getenv(asCommand); sum != "" {
		engine.Tiny.File = sum
		os.Exit(run(os.Args[1:], os.Stderr))
	}
	folder, err := os.MkdirTemp("", "engine-test")
	if err != nil {
		panic(err)
	}
	tool = filepath.Join(folder, "engine")
	if said, err := exec.Command("go", "build", "-o", tool, ".").CombinedOutput(); err != nil {
		panic(fmt.Sprintf("building the command: %v: %s", err, said))
	}
	code := m.Run()
	os.RemoveAll(folder)
	os.Exit(code)
}

// engineRun runs the built command and gives its exit code and both streams.
func engineRun(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errs strings.Builder
	command := exec.Command(tool, args...)
	// -threads above GOMAXPROCS is refused, and a small runner has 2 processors.
	command.Env = append(command.Environ(), "GOMAXPROCS=4")
	command.Stdout, command.Stderr = &out, &errs
	var exit *exec.ExitError
	if err := command.Run(); errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return code, out.String(), errs.String()
}

func readJSON(t *testing.T, path string, into any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		t.Fatal(err)
	}
}

type reference struct {
	SHA256    string
	Questions []struct{ Prompt, Answer []int }
}

type layerValues struct {
	Tolerance float64
	Values    []report.Values
}

// tinyAsk writes what the tiny model is asked: the reference's questions without
// their answers, and the places the reference has layer values of.
func tinyAsk(t *testing.T) (string, reference, layerValues) {
	t.Helper()
	var want reference
	var values layerValues
	readJSON(t, tiny+"tokens.json", &want)
	readJSON(t, tiny+"values.json", &values)
	ask := report.Ask{Length: len(want.Questions[0].Answer)}
	for _, q := range want.Questions {
		ask.Questions = append(ask.Questions, q.Prompt)
	}
	for _, v := range values.Values {
		place := report.Place{Question: v.Question, Position: v.Position}
		if !slices.Contains(ask.Watch, place) {
			ask.Watch = append(ask.Watch, place)
		}
	}
	return writeAsk(t, ask), want, values
}

func writeAsk(t *testing.T, ask report.Ask) string {
	t.Helper()
	var text strings.Builder
	if err := report.WriteAsk(&text, ask); err != nil {
		t.Fatal(err)
	}
	return writeFile(t, "ask.json", []byte(text.String()))
}

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// runTiny answers the ask and gives the run that was written.
func runTiny(t *testing.T, ask string, more ...string) report.Run {
	t.Helper()
	out := filepath.Join(t.TempDir(), "run.json")
	args := []string{"-model", tiny + "model.safetensors", "-sizes", "tiny", "-ask", ask, "-out", out}
	code, stdout, stderr := engineRun(t, append(args, more...)...)
	if code != 0 || stdout != "" {
		t.Fatalf("%v: exit %d, standard output %q, errors:\n%s", more, code, stdout, stderr)
	}
	if stderr != "" {
		t.Errorf("%v: a run that went well says:\n%s", more, stderr)
	}
	file, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	run, err := report.ReadRun(file)
	if err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(out + "*"); len(left) != 1 {
		t.Errorf("files left beside the run: %v", left)
	}
	return run
}

func TestTinyQuestions(t *testing.T) {
	ask, want, values := tinyAsk(t)
	model, err := os.ReadFile(tiny + "model.safetensors")
	if err != nil {
		t.Fatal(err)
	}
	var whole report.Run
	if values.Tolerance != 0.000005 {
		t.Fatalf("the reference allows %g, want 0.000005", values.Tolerance)
	}
	for _, c := range []struct {
		args          []string
		threads, step int
	}{
		{nil, 1, 16}, // the longest question has 40 tokens, read a block at a time
		{[]string{"-threads", "4", "-piece", "7"}, 4, 7},
	} {
		run := runTiny(t, ask, c.args...)
		if run.SHA256 != fmt.Sprintf("%x", sha256.Sum256(model)) || run.SHA256 != want.SHA256 {
			t.Errorf("%v: sha256 %s", c.args, run.SHA256)
		}
		if run.Threads != c.threads || run.LargestStep != c.step {
			t.Errorf("%v: threads %d and largest step %d, want %d and %d",
				c.args, run.Threads, run.LargestStep, c.threads, c.step)
		}
		if len(run.Answers) != len(want.Questions) {
			t.Fatalf("%v: %d answers", c.args, len(run.Answers))
		}
		for i, a := range run.Answers {
			if !slices.Equal(a.Tokens, want.Questions[i].Answer) || len(a.Fingerprints) != len(a.Tokens) {
				t.Errorf("%v: question %d: tokens %v, want %v", c.args, i+1, a.Tokens, want.Questions[i].Answer)
			}
			if a.First <= 0 || a.Last < a.First {
				t.Errorf("%v: question %d: first %v, last %v", c.args, i+1, a.First, a.Last)
			}
			if whole.Answers != nil && !slices.Equal(a.Fingerprints, whole.Answers[i].Fingerprints) {
				t.Errorf("%v: question %d: other fingerprints than whole", c.args, i+1)
			}
		}
		compareValues(t, run.Values, values)
		whole = run
	}
}

// compareValues is here to show that each row of numbers arrives under its own
// question, position, layer and part. Judging is another program's job.
func compareValues(t *testing.T, got []report.Values, want layerValues) {
	t.Helper()
	if len(got) != len(want.Values) {
		t.Fatalf("%d rows of layer values, want %d", len(got), len(want.Values))
	}
	for i, w := range want.Values {
		g := got[i]
		where := fmt.Sprintf("question %d, position %d, layer %d, %s", w.Question, w.Position, w.Layer, w.Part)
		if g.Question != w.Question || g.Position != w.Position || g.Part != w.Part || g.Layer != w.Layer ||
			g.Every != 1 || len(g.Numbers) != len(w.Numbers) {
			t.Fatalf("row %d is question %d position %d %q layer %d, want %s", i,
				g.Question, g.Position, g.Part, g.Layer, where)
		}
		// The largest number of the row is compared as one more number.
		wanted := append(slices.Clone(w.Numbers), w.Largest)
		for n, x := range append(slices.Clone(g.Numbers), g.Largest) {
			if d := float64(x - wanted[n]); !(max(d, -d) <= want.Tolerance*float64(w.Largest)) {
				t.Fatalf("%s: number %d (the last is largest) is %v, want %v", where, n, x, wanted[n])
			}
		}
	}
}

// The longest question comes first, so the last one's largest step is not the run's.
func TestLargestStepOfAnEarlierQuestion(t *testing.T) {
	ask := writeAsk(t, report.Ask{Length: 2, Questions: [][]int{{1, 2, 3, 4, 5, 6, 7, 8, 9}, {1, 2}}})
	out := filepath.Join(t.TempDir(), "run.json")
	code, _, stderr := engineRun(t, "-model", tiny+"model.safetensors", "-sizes", "tiny", "-ask", ask, "-out", out)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}
	var run report.Run
	readJSON(t, out, &run)
	if run.LargestStep != 9 {
		t.Errorf("largest step %d, want 9", run.LargestStep)
	}
}
