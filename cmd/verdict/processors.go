package main

import (
	"errors"
	"fmt"
	"io"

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
	differ, first, err := verdict.Processors(kept, run)
	if err != nil {
		return couldNotRun, fmt.Errorf("comparing %s with %s: %w", runPath, keptPath, err)
	}
	code, mark := passed, "ok    "
	if differ.Answers > 0 || differ.Fingerprints > 0 || first != "" {
		code, mark = notPassed, "differ"
	}
	line := fmt.Sprintf("%s  verdict processors %s %s: %d of %d answers and %d of %d fingerprints differ",
		mark, keptPath, runPath, differ.Answers, differ.Of, differ.Fingerprints, differ.OfFingerprints)
	if first != "" {
		line += "; first layer value with other bits: " + first
	}
	return say(out, code, line)
}
