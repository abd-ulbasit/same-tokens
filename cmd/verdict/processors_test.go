package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProcessors(t *testing.T) {
	want := reference(t, tinyTokens, tinyValues)
	folder := t.TempDir()
	kept := save(t, filepath.Join(folder, "kept.json"), runOf(want, 1, 1))
	same := save(t, filepath.Join(folder, "same.json"), runOf(want, 4, 7))
	other := runOf(want, 4, 7)
	other.Answers[0].Fingerprints[3] = "ffffffffffffffff"
	differs := save(t, filepath.Join(folder, "differs.json"), other)
	cut := save(t, filepath.Join(folder, "cut.json"), runOf(want, 4, 7))
	cutOff(t, cut)
	// One other token, and the same fingerprints.
	token := runOf(want, 4, 7)
	token.Answers[1].Tokens = append([]int{token.Answers[1].Tokens[0] + 1}, token.Answers[1].Tokens[1:]...)
	otherToken := save(t, filepath.Join(folder, "token.json"), token)
	link := filepath.Join(folder, "link.json")
	if err := os.Symlink(kept, link); err != nil {
		t.Fatal(err)
	}
	short := runOf(want, 4, 7)
	short.Answers = short.Answers[1:]
	fewer := save(t, filepath.Join(folder, "fewer.json"), short)
	withBits := withValues(want, runOf(want, 1, 1))
	a := save(t, filepath.Join(folder, "a.json"), withBits)
	bare := withBits
	bare.Values = nil
	noBits := save(t, filepath.Join(folder, "bare.json"), bare)
	withBits.Values[0].Numbers = append([]float32{9}, withBits.Values[0].Numbers[1:]...)
	b := save(t, filepath.Join(folder, "b.json"), withBits)

	for _, c := range []struct {
		kept, run string
		code      int
		out, errs string
	}{
		{kept, same, 0, "ok      verdict processors " + kept + " " + same + ": 0 of 6 answers and 0 of 144 fingerprints differ; no layer values compared: the kept run has none\n", ""},
		{a, noBits, 0, "; no layer values compared: this run has none\n", ""},
		{kept, differs, 1, "differ  verdict processors " + kept + " " + differs + ": 0 of 6 answers and 1 of 144 fingerprints differ; first difference: question 1, token 4: " +
			"the fingerprint is ffffffffffffffff, the kept one 0123456789abcdef; no layer values compared: the kept run has none\n", ""},
		{kept, otherToken, 1, ": 1 of 6 answers and 0 of 144 fingerprints differ; first difference: question 2, token 1: the token is ", ""},
		// Only a layer value has other bits.
		{a, b, 1, "0 of 144 fingerprints differ; 228 lines of layer values compared; first layer value with other bits: question 1, position ", ""},
		{a, a, 2, "", "are the same file"},
		{kept, link, 2, "", "are the same file"},
		{kept, fewer, 2, "", "comparing " + fewer + " with " + kept + ": 5 answers, the kept run has 6"},
		{kept, cut, 2, "", "cut.json: reading the run file"},
		{cut, same, 2, "", "cut.json: reading the run file"},
		{filepath.Join(folder, "gone"), same, 2, "", "gone"},
	} {
		code, out, errs := start(t, "processors", c.kept, c.run)
		if code != c.code || !strings.Contains(out, c.out) || (c.out == "") != (out == "") ||
			!strings.Contains(errs, c.errs) || (c.errs == "") != (errs == "") {
			t.Errorf("%s %s: exit %d, out %q, errors:\n%s", c.kept, c.run, code, out, errs)
		}
	}
	for _, args := range [][]string{{"processors", kept}, {"processors", kept, same, same}} {
		if code, _, errs := start(t, args...); code != 2 || !strings.Contains(errs, "usage:") {
			t.Errorf("%q: exit %d, errors:\n%s", args, code, errs)
		}
	}
	// A file opened for reading only: an answer that cannot be written is not given.
	closed, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer closed.Close()
	for _, run := range []string{same, differs} {
		c := exec.Command(program, "processors", kept, run)
		c.Stdout = closed
		var exit *exec.ExitError
		if err := c.Run(); err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		if code := c.ProcessState.ExitCode(); code != 2 {
			t.Errorf("unwritable: exit %d", code)
		}
	}
}

// The kept fingerprints are those of every committed run of the engine of
// milestone 2, and the file is one of those runs without its layer values.
func TestKeptFingerprints(t *testing.T) {
	const keptPath = "../../reference/fingerprints.json"
	kept, err := readRun(keptPath)
	if err != nil {
		t.Fatal(err)
	}
	// Fixed here, not taken from the file: a file cut to fit the runs must fail.
	fingerprints := 0
	for _, a := range kept.Answers {
		fingerprints += len(a.Fingerprints)
	}
	if len(kept.Answers) != 16 || fingerprints != 1024 || len(kept.Values) != 0 ||
		kept.SHA256 != reference(t, tokens, values).SHA256 {
		t.Errorf("%d answers, %d fingerprints, %d lines of layer values, model %s",
			len(kept.Answers), fingerprints, len(kept.Values), kept.SHA256)
	}
	var runs []string
	for _, pattern := range []string{"engine-speed/*.json", "milestone-2-runs/*.json"} {
		found, err := filepath.Glob("../../docs/evidence/" + pattern)
		if err != nil {
			t.Fatal(err)
		}
		runs = append(runs, found...)
	}
	if len(runs) < 6 {
		t.Fatalf("only %d committed runs found", len(runs))
	}
	for _, run := range runs {
		if code, out, errs := start(t, "processors", keptPath, run); code != 0 {
			t.Errorf("%s: exit %d, out %q, errors:\n%s", run, code, out, errs)
		}
	}
}
