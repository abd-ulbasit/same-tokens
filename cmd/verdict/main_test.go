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

// folder writes one speed run for each time of question 16, under a load.
func folder(t *testing.T, load float64, lasts ...float64) string {
	t.Helper()
	want := reference(t, tokens, values)
	dir := t.TempDir()
	for i, last := range lasts {
		run := runOf(want, 1, 1)
		run.Load = load
		run.Answers[15].Last = last
		save(t, filepath.Join(dir, verdict.SpeedFile(i)), run)
	}
	return dir
}

func TestSpeed(t *testing.T) {
	for _, c := range []struct {
		name string
		dir  string
		code int
		said []string
	}{
		{"exactly 10", folder(t, 1.5, 6.4, 6, 6), 0, []string{
			"fast enough: ", "speed-001.json load 1.5, slowest question 16 at 10.00 tokens a second; speed-002.json load 1.5, ",
			"speed-003.json load 1.5, slowest question 16 at 10.66 "}},
		// 9.999999 must not be shown as 10.00.
		{"just under 10", folder(t, 3.99, 6.400001, 6, 6), 1, []string{"too slow: stop: ", "load 3.99, slowest question 16 at 9.99 "}},
		{"busy", folder(t, 4, 7, 6, 6), 1, []string{"too busy to say: take all three again: ", "load 4, slowest question 16 at 9.14 "}},
		// The old run stays and keeps deciding: deleting it is the way to cheat.
		{"an old slow run", folder(t, 1, 7, 6, 6, 6, 6, 6), 1, []string{"too slow: stop: ", "speed-001.json load 1, slowest question 16 at 9.14 "}},
	} {
		code, out, errs := start(t, "speed", tokens, values, c.dir)
		if code != c.code || errs != "" || strings.Count(out, "\n") != 1 {
			t.Errorf("%s: exit %d, out %q, errors:\n%s", c.name, code, out, errs)
		}
		for _, text := range c.said {
			if !strings.Contains(out, text) {
				t.Errorf("%s: out %q, want %q", c.name, out, text)
			}
		}
	}
}

// Every one of these folders holds only fast runs, or hides a slow one.
func TestSpeedRefuses(t *testing.T) {
	rename := func(dir, from, to string) string {
		if err := os.Rename(filepath.Join(dir, from), filepath.Join(dir, to)); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	remove := func(dir, name string) string {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	note := folder(t, 1, 6, 6, 6)
	if err := os.WriteFile(filepath.Join(note, "README.md"), []byte("notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tiny := t.TempDir()
	for i := range 3 {
		save(t, filepath.Join(tiny, verdict.SpeedFile(i)), runOf(reference(t, tinyTokens, tinyValues), 1, 1))
	}
	gap := remove(folder(t, 1, 6, 7, 6, 6), "speed-002.json")
	for _, c := range []struct{ name, dir, said string }{
		{"a run taken out of the middle", gap, "speed-003.json where speed-002.json was due"},
		{"no first run", remove(folder(t, 1, 7, 6, 6, 6), "speed-001.json"), "speed-002.json where speed-001.json was due"},
		{"a file that is no run", note, "README.md where speed-001.json was due"},
		{"another name", rename(folder(t, 1, 6, 6, 6), "speed-003.json", "speed-3.json"), "speed-3.json where speed-003.json was due"},
		{"one run short", folder(t, 1, 6, 6), "2 runs, they come in threes"},
		{"runs of the tiny model", tiny, "speed-001.json: it loaded the model"},
	} {
		code, out, errs := start(t, "speed", tokens, values, c.dir)
		if code != 2 || out != "" || !strings.Contains(errs, c.said) {
			t.Errorf("%s: exit %d, out %q, errors:\n%s", c.name, code, out, errs)
		}
	}
	// With the tiny reference the runs match, and the rule is still not for them.
	code, out, errs := start(t, "speed", tinyTokens, tinyValues, tiny)
	if code != 2 || out != "" || !strings.Contains(errs, "the reference has 6 questions") {
		t.Errorf("tiny reference: exit %d, out %q, errors:\n%s", code, out, errs)
	}
}
