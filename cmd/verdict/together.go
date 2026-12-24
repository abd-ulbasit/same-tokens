package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/report"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

func askTogether(want verdict.Reference, out io.Writer) (int, error) {
	if err := verdict.TogetherReference(want); err != nil {
		return couldNotRun, err
	}
	return passed, report.WriteAsk(out, verdict.AskTogether(want))
}

// together prints what the log showed and what differs, one fact a line. A
// refusal prints none of it: numbers of a run that shows nothing could be read
// as a result.
func together(want verdict.Reference, alonePath, againPath, runPath string, out io.Writer) (int, error) {
	alone, err1 := readRun(alonePath)
	again, err2 := readRun(againPath)
	run, err3 := readRun(runPath)
	if err := errors.Join(err1, err2, err3); err != nil {
		return couldNotRun, err
	}
	seen, differ, err := verdict.Together(want, alone, again, run)
	if err != nil {
		return couldNotRun, fmt.Errorf("refused, comparing %s with %s and %s: %w", runPath, alonePath, againPath, err)
	}
	code, mark := passed, "ok    "
	if differ.Answers != 0 || differ.Fingerprints != 0 {
		code, mark = notPassed, "differ"
	}
	lines := append(seenLines(seen, run), differLines(differ, verdict.FirstChange(alone, run))...)
	lines = append(lines, fmt.Sprintf("%s  verdict together %s %s %s", mark, alonePath, againPath, runPath))
	return say(out, code, strings.Join(lines, "\n"))
}

func seenLines(seen verdict.Seen, run report.Run) []string {
	path := "the safe one"
	if run.Broken != "" {
		path = "the one that breaks " + run.Broken + " on purpose"
	}
	return []string{
		"path: " + path,
		fmt.Sprintf("most requests at once: %d", run.Together),
		fmt.Sprintf("blocks of memory: %d", run.Blocks),
		fmt.Sprintf("steps: %d", seen.Steps),
		fmt.Sprintf("rows calculated: %d", seen.Rows),
		"requests in a step, on average: " + shown(seen.PerStep),
		fmt.Sprintf("blocks shared, never calculated by who shared them: %d", seen.Shared),
		fmt.Sprintf("blocks found again by who had calculated them: %d", seen.Found),
		// The log cannot show every push-out.
		fmt.Sprintf("push-outs, at least: %d", seen.Pushed),
		fmt.Sprintf("push-outs after the first token of an answer, at least: %d", seen.PushedInAnswer),
		fmt.Sprintf("rows calculated again: %d", seen.Again),
		fmt.Sprintf("steps that read more blocks than there are, so two read one: %d", seen.Crowded),
	}
}

func differLines(differ verdict.Differ, first string) []string {
	lines := []string{
		fmt.Sprintf("answers that differ from alone: %d of %d", differ.Answers, differ.Of),
		fmt.Sprintf("fingerprints that differ from alone: %d of %d", differ.Fingerprints, differ.OfFingerprints),
	}
	if first != "" {
		lines = append(lines, "first difference: "+first)
	}
	return lines
}
