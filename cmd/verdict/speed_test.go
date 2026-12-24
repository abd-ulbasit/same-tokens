package main

// The speed command, through the built program: folders that pass, that are
// judged, and that are refused.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// folder writes one speed run for each time of question 16, under a load.
func folder(t *testing.T, load float64, lasts ...float64) string {
	t.Helper()
	want := reference(t, tokens, values)
	dir := t.TempDir()
	for i, last := range lasts {
		run := runOf(want, 1, 1)
		run.Load = load
		run.Answers[15].Last = last
		run.Answers[0].First = 1 + float64(i)/100 // real runs have times of their own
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
		// Four runs: the slow quiet one decides, and the line says so and by what.
		{"four runs", folder(t, 1, 6, 6, 6, 9), 1, []string{
			"too slow: stop: decided by speed-004.json, question 16 at 7.11 tokens a second under load 1 (limits: 10 tokens a second, load 4); all runs: speed-001.json load 1, "}},
		{"busy", folder(t, 4, 7, 6, 6), 1, []string{"too busy to say: take all three again: ", "load 4, slowest question 16 at 9.14 "}},
		// Each run has a load of its own, and the line gives that of the one that
		// decided, which is not the last.
		{"mixed loads", loads(t, folder(t, 1, 6, 9, 6), 0.5, 2.5, 9), 1, []string{
			"decided by speed-002.json, question 16 at 7.11 tokens a second under load 2.5 (", "speed-003.json load 9, "}},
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

// loads gives the runs of a folder other loads, the oldest first.
func loads(t *testing.T, dir string, each ...float64) string {
	t.Helper()
	for i, load := range each {
		path := filepath.Join(dir, verdict.SpeedFile(i))
		run, err := readRun(path)
		if err != nil {
			t.Fatal(err)
		}
		run.Load = load
		save(t, path, run)
	}
	return dir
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
		run := runOf(reference(t, tinyTokens, tinyValues), 1, 1)
		run.Answers[0].First = 1 + float64(i)/100
		save(t, filepath.Join(tiny, verdict.SpeedFile(i)), run)
	}
	gap := remove(folder(t, 1, 6, 7, 6, 6), "speed-002.json")
	link := remove(folder(t, 1, 6, 6, 6), "speed-002.json")
	if err := os.Symlink("speed-001.json", filepath.Join(link, "speed-002.json")); err != nil {
		t.Fatal(err)
	}
	// Three fast runs and a slow fourth that was not written to its end: passing
	// over it would be "fast enough".
	cut := folder(t, 1, 6, 6, 6, 9)
	cutOff(t, filepath.Join(cut, "speed-004.json"))
	for _, c := range []struct{ name, dir, said string }{
		{"a run taken out of the middle", gap, "speed-003.json where speed-002.json was due"},
		{"no first run", remove(folder(t, 1, 7, 6, 6, 6), "speed-001.json"), "speed-002.json where speed-001.json was due"},
		{"a file that is no run", note, "README.md where speed-001.json was due"},
		{"another name", rename(folder(t, 1, 6, 6, 6), "speed-003.json", "speed-3.json"), "speed-3.json where speed-003.json was due"},
		{"one run short", folder(t, 1, 6, 6), "2 runs, they come in threes"},
		{"runs of the tiny model", tiny, "speed-001.json: it loaded the model"},
		{"a run copied", copyRun(t, folder(t, 1, 6, 6, 6), "speed-001.json", "speed-003.json"), "speed-001.json and speed-003.json: every answer"},
		{"a run linked", link, "speed-001.json and speed-002.json: every answer"},
		{"a slow run cut off", cut, "speed-004.json: reading the run file"},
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

func copyRun(t *testing.T, dir, from, to string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(dir, from))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, to), text, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}
