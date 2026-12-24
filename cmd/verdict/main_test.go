package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// The tests run the built program, so that its exit codes are seen as a script
// or make sees them.
var program string

func TestMain(m *testing.M) {
	folder, err := os.MkdirTemp("", "verdict-")
	if err == nil {
		program = filepath.Join(folder, "verdict")
		var said []byte
		if said, err = exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
			err = fmt.Errorf("%w: %s", err, said)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "building verdict:", err)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(folder)
	os.Exit(code)
}

const (
	tokens     = "../../reference/tokens.json"
	values     = "../../reference/values.json"
	tinyTokens = "../../reference/tiny/tokens.json"
	tinyValues = "../../reference/tiny/values.json"
)

func start(t *testing.T, args ...string) (code int, out, errs string) {
	t.Helper()
	var o, e strings.Builder
	c := exec.Command(program, args...)
	c.Stdout, c.Stderr = &o, &e
	var exit *exec.ExitError
	if err := c.Run(); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return c.ProcessState.ExitCode(), o.String(), e.String()
}

func reference(t *testing.T, tokensPath, valuesPath string) verdict.Reference {
	t.Helper()
	want, err := read(tokensPath, valuesPath)
	if err != nil {
		t.Fatal(err)
	}
	return want
}

// runOf makes a run that says what the reference says.
func runOf(want verdict.Reference, threads, step int) report.Run {
	run := report.Run{SHA256: want.SHA256, Threads: threads, LargestStep: step, Load: 1.5}
	for _, q := range want.Questions {
		a := report.Answer{Tokens: q.Answer, First: 1, Last: 5 + float64(step)/100}
		for range q.Answer {
			a.Fingerprints = append(a.Fingerprints, "0123456789abcdef")
		}
		run.Answers = append(run.Answers, a)
	}
	return run
}

func save(t *testing.T, path string, run report.Run) string {
	t.Helper()
	var text strings.Builder
	if err := report.WriteRun(&text, run); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCouldNotRun(t *testing.T) {
	empty, gone := t.TempDir(), filepath.Join(t.TempDir(), "gone")
	for _, c := range []struct {
		args []string
		said string
	}{
		{nil, "usage:"},
		{[]string{"ask", tokens}, "usage:"},
		{[]string{"ask", tokens, values, empty}, "usage:"},
		{[]string{"runs", tokens, values, gone}, "usage:"},
		{[]string{"speed", empty}, "usage:"},
		{[]string{"judge", tokens, values}, "usage:"},
		{[]string{"ask", gone, values}, "gone"},
		{[]string{"ask", tokens, gone}, "gone"},
		{[]string{"ask", tokens, tinyValues}, "reading the reference layer values"},
		{[]string{"runs", tokens, values, gone, gone}, "gone"},
		{[]string{"runs", tokens, values, tokens, tokens}, "tokens.json: reading the run file"},
		{[]string{"speed", tokens, values, gone}, "gone"},
		{[]string{"speed", tokens, values, empty}, "0 runs, they come in threes"},
	} {
		code, out, errs := start(t, c.args...)
		if code != 2 || out != "" || !strings.Contains(errs, c.said) {
			t.Errorf("%q: exit %d, out %q, errors:\n%s", c.args, code, out, errs)
		}
	}
}

func TestAsk(t *testing.T) {
	for _, c := range []struct {
		tokens, values            string
		length, questions, places int
	}{{tokens, values, 64, 16, 2}, {tinyTokens, tinyValues, 24, 6, 12}} {
		code, out, errs := start(t, "ask", c.tokens, c.values)
		if code != 0 || errs != "" {
			t.Fatalf("exit %d, errors:\n%s", code, errs)
		}
		ask, err := report.ReadAsk(strings.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		if ask.Length != c.length || len(ask.Questions) != c.questions || len(ask.Watch) != c.places {
			t.Errorf("%s: length %d, %d questions, %d places", c.tokens, ask.Length, len(ask.Questions), len(ask.Watch))
		}
		want := reference(t, c.tokens, c.values)
		for i, q := range want.Questions {
			if fmt.Sprint(ask.Questions[i]) != fmt.Sprint(q.Prompt) {
				t.Errorf("%s: question %d is not the reference's prompt", c.tokens, i+1)
			}
		}
	}
}

// withValues gives the run the reference's own layer values, which for the tiny
// model are whole rows, and the fingerprints that follow from its score rows.
func withValues(want verdict.Reference, run report.Run) report.Run {
	run.Values = want.Values
	for _, v := range want.Values {
		if v.Part != "scores" {
			continue
		}
		var raw []byte
		for _, score := range v.Numbers {
			raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(score))
		}
		sum := sha256.Sum256(raw)
		// The scores at the end of the question choose the first token.
		step := v.Position - (len(want.Questions[v.Question-1].Prompt) - 1)
		run.Answers[v.Question-1].Fingerprints[step] = hex.EncodeToString(sum[:8])
	}
	return run
}

func TestRuns(t *testing.T) {
	want := reference(t, tinyTokens, tinyValues)
	folder := t.TempDir()
	a := save(t, filepath.Join(folder, "a.json"), withValues(want, runOf(want, 1, 1)))
	b := save(t, filepath.Join(folder, "b.json"), withValues(want, runOf(want, 4, 7)))
	code, out, errs := start(t, "runs", tinyTokens, tinyValues, a, b)
	if code != 0 || !strings.HasPrefix(out, "ok ") || errs != "" {
		t.Errorf("exit %d, out %q, errors:\n%s", code, out, errs)
	}
	code, out, errs = start(t, "runs", tinyTokens, tinyValues, a, a)
	if code != 1 || out != "" || !strings.Contains(errs, "must differ") || !strings.Contains(errs, "FAILED") {
		t.Errorf("the same run twice: exit %d, out %q, errors:\n%s", code, out, errs)
	}
}

// cutOff leaves the first half of a file.
func cutOff(t *testing.T, path string) {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, text[:len(text)/2], 0o600); err != nil {
		t.Fatal(err)
	}
}

// A run that cannot be read is no verdict: not 1, whichever of the two it is.
func TestRunsCutOff(t *testing.T) {
	want := reference(t, tinyTokens, tinyValues)
	folder := t.TempDir()
	a := save(t, filepath.Join(folder, "a.json"), withValues(want, runOf(want, 1, 1)))
	b := save(t, filepath.Join(folder, "b.json"), withValues(want, runOf(want, 4, 7)))
	cut := save(t, filepath.Join(folder, "cut.json"), withValues(want, runOf(want, 4, 7)))
	cutOff(t, cut)
	for _, pair := range [][2]string{{a, cut}, {cut, b}} {
		code, out, errs := start(t, "runs", tinyTokens, tinyValues, pair[0], pair[1])
		if code != 2 || out != "" || !strings.Contains(errs, "cut.json: reading the run file") {
			t.Errorf("exit %d, out %q, errors:\n%s", code, out, errs)
		}
	}
}

// An answer that cannot be written is not given: not 0, and not 1 either.
func TestOutputCannotBeWritten(t *testing.T) {
	want := reference(t, tinyTokens, tinyValues)
	dir := t.TempDir()
	a := save(t, filepath.Join(dir, "a.json"), withValues(want, runOf(want, 1, 1)))
	b := save(t, filepath.Join(dir, "b.json"), withValues(want, runOf(want, 4, 7)))
	// A file opened for reading only: every write to it fails.
	closed, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer closed.Close()
	for _, args := range [][]string{
		{"ask", tinyTokens, tinyValues},
		{"runs", tinyTokens, tinyValues, a, b},
		{"speed", tokens, values, folder(t, 1, 6, 6, 6)},
		{"speed", tokens, values, folder(t, 1, 9, 6, 6)},
	} {
		var errs strings.Builder
		c := exec.Command(program, args...)
		c.Stdout, c.Stderr = closed, &errs
		var exit *exec.ExitError
		if err := c.Run(); err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		if code := c.ProcessState.ExitCode(); code != 2 || !strings.Contains(errs.String(), "writing") {
			t.Errorf("%s: exit %d, errors:\n%s", args[0], code, errs.String())
		}
	}
}
