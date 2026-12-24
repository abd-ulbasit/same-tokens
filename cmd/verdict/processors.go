package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// processors prints what differs on standard output, not as an error: on
// another type of processor a difference is a result, and the script decides.
func processors(keptPath, runPath string, out io.Writer) (int, error) {
	kept, err1 := readRun(keptPath)
	run, err2 := readRun(runPath)
	if err := errors.Join(err1, err2); err != nil {
		return couldNotRun, err
	}
	if err := twoFiles(keptPath, runPath); err != nil {
		return couldNotRun, err
	}
	compared, err := verdict.Processors(kept, run)
	if err != nil {
		return couldNotRun, fmt.Errorf("comparing %s with %s: %w", runPath, keptPath, err)
	}
	code, mark := passed, "ok    "
	if compared.Token != "" || compared.Layer != "" {
		code, mark = notPassed, "differ"
	}
	line := fmt.Sprintf("%s  verdict processors %s %s: %d of %d answers and %d of %d fingerprints differ",
		mark, keptPath, runPath, compared.Answers, compared.Of, compared.Fingerprints, compared.OfFingerprints)
	if compared.Token != "" {
		line += "; first difference: " + compared.Token
	}
	// "ok" alone would not tell whether the numbers inside the model were looked at.
	switch {
	case compared.Lines > 0:
		line += fmt.Sprintf("; %d lines of layer values compared", compared.Lines)
	case len(kept.Values) == 0:
		line += "; no layer values compared: the kept run has none"
	default:
		line += "; no layer values compared: this run has none"
	}
	if compared.Layer != "" {
		line += "; first layer value with other bits: " + compared.Layer
	}
	return say(out, code, line)
}

// twoFiles refuses one file under two names, or twice under one: it is equal to
// itself whatever the sums did.
func twoFiles(keptPath, runPath string) error {
	kept, err1 := os.Stat(keptPath)
	run, err2 := os.Stat(runPath)
	if err := errors.Join(err1, err2); err != nil {
		return fmt.Errorf("looking at the two runs: %w", err)
	}
	if os.SameFile(kept, run) {
		return fmt.Errorf("%s and %s are the same file: nothing would be compared", keptPath, runPath)
	}
	return nil
}
