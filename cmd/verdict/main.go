// Command verdict runs the judge of package verdict on files: "ask" writes the
// questions without their answers for the engine, "runs" judges two runs of it
// against the reference, "speed" applies the PRD's speed rule to a folder of
// runs, and "processors" compares a run with kept fingerprints, bit for bit.
// "ask-together" writes the 32 questions of the run with many requests, and
// "together" compares their answers given together with those given alone.
// "kills" judges the record of a run that killed engines in the middle of their
// answers. It exits with 0 for passed, 1 for judged and not passed (for
// "processors", "together" and "kills": bits or answers differ), and 2 when it
// could not judge or refused to.
//
// It is a program of its own so that the engine never judges itself. If it were
// wrong, a script could go on after a run that did not pass.
package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/report"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

const usage = `usage: verdict ask   TOKENS VALUES
       verdict runs  TOKENS VALUES RUN1 RUN2
       verdict speed TOKENS VALUES FOLDER
       verdict processors KEPT RUN
       verdict ask-together TOKENS VALUES
       verdict together TOKENS VALUES ALONE AGAIN RUN
       verdict kills processes|pods [rule-1|rule-4] TOKENS SAMPLED RUN`

const (
	passed      = 0
	notPassed   = 1
	couldNotRun = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out, errs io.Writer) int {
	arguments := map[string]int{"ask": 3, "runs": 5, "speed": 4, "processors": 3, "ask-together": 3, "together": 6}
	// "kills" takes one word more for a broken version, and counts its own.
	if len(args) == 0 || args[0] != "kills" && len(args) != arguments[args[0]] {
		fmt.Fprintln(errs, usage)
		return couldNotRun
	}
	code, err := judge(args, out)
	if err != nil {
		fmt.Fprintln(errs, err)
		if code != notPassed {
			return couldNotRun
		}
		fmt.Fprintf(errs, "verdict %s: FAILED\n", args[0])
	}
	return code
}

// judge does what args say; run has seen that there are as many as needed.
func judge(args []string, out io.Writer) (int, error) {
	// It has a reference of its own.
	if args[0] == "kills" {
		return judgeKills(args[1:], out)
	}
	// The one judgement that needs no reference.
	if args[0] == "processors" {
		return processors(args[1], args[2], out)
	}
	want, err := read(args[1], args[2])
	if err != nil {
		return couldNotRun, err
	}
	switch args[0] {
	case "runs":
		return runs(want, args[3], args[4], out)
	case "speed":
		return speed(want, args[3], out)
	case "ask-together":
		return askTogether(want, out)
	case "together":
		return together(want, args[3], args[4], args[5], out)
	}
	return passed, report.WriteAsk(out, verdict.Ask(want))
}

func read(tokensPath, valuesPath string) (verdict.Reference, error) {
	tokens, err := os.Open(tokensPath)
	if err != nil {
		return verdict.Reference{}, fmt.Errorf("opening the reference tokens: %w", err)
	}
	defer tokens.Close()
	values, err := os.Open(valuesPath)
	if err != nil {
		return verdict.Reference{}, fmt.Errorf("opening the reference layer values: %w", err)
	}
	defer values.Close()
	want, err := verdict.Read(tokens, values)
	if err != nil {
		return verdict.Reference{}, fmt.Errorf("%s and %s: %w", tokensPath, valuesPath, err)
	}
	return want, nil
}

func readRun(path string) (report.Run, error) {
	file, err := os.Open(path)
	if err != nil {
		return report.Run{}, fmt.Errorf("opening a run: %w", err)
	}
	defer file.Close()
	run, err := report.ReadRun(file)
	if err != nil {
		return report.Run{}, fmt.Errorf("%s: %w", path, err)
	}
	return run, nil
}

func runs(want verdict.Reference, firstPath, secondPath string, out io.Writer) (int, error) {
	first, err1 := readRun(firstPath)
	second, err2 := readRun(secondPath)
	if err := errors.Join(err1, err2); err != nil {
		return couldNotRun, err
	}
	if err := verdict.Runs(want, first, second); err != nil {
		return notPassed, err
	}
	return say(out, passed, fmt.Sprintf("ok      verdict runs %s %s", firstPath, secondPath))
}

// say writes the answer. One that cannot be written was not given: whoever reads
// the exit code must not take it for passed, nor for judged.
func say(out io.Writer, code int, line string) (int, error) {
	if _, err := fmt.Fprintln(out, line); err != nil {
		return couldNotRun, fmt.Errorf("writing the answer: %w", err)
	}
	return code, nil
}

// speed prints the decision and what it rests on in one line. A run it cannot
// judge is not a verdict: the exit code is then "could not run".
func speed(want verdict.Reference, folder string, out io.Writer) (int, error) {
	all, err := speedRuns(folder)
	if err != nil {
		return couldNotRun, err
	}
	decision, err := verdict.Speed(want, all)
	if err != nil {
		return couldNotRun, fmt.Errorf("judging the speed runs in %s: %w", folder, err)
	}
	code := notPassed
	if decision == verdict.FastEnough {
		code = passed
	}
	return say(out, code, speedLine(decision, all))
}

func speedLine(decision verdict.Decision, all []report.Run) string {
	seen := make([]string, len(all))
	for i, run := range all {
		question, speed := verdict.Slowest(run)
		seen[i] = fmt.Sprintf("%s load %g, slowest question %d at %s tokens a second",
			verdict.SpeedFile(i), run.Load, question, shown(speed))
	}
	i := verdict.Decided(decision, all)
	question, speed := verdict.Slowest(all[i])
	return fmt.Sprintf("%s: decided by %s, question %d at %s tokens a second under load %g "+
		"(limits: %d tokens a second, load %d); all runs: %s",
		decision, verdict.SpeedFile(i), question, shown(speed), all[i].Load,
		verdict.SpeedFloor, verdict.BusyLoad, strings.Join(seen, "; "))
}

// shown cuts a speed, not rounds it: 9.999 must not be shown as 10.00.
func shown(speed float64) string { return fmt.Sprintf("%.2f", math.Floor(speed*100)/100) }

// speedRuns reads every file of the folder, in the order of their names. All of
// them must be runs, numbered from 001 with no gap: a run that is passed over,
// or was taken away, could be the slow one.
func speedRuns(folder string) ([]report.Run, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("listing the speed runs: %w", err)
	}
	var all []report.Run
	for i, entry := range entries {
		if entry.Name() != verdict.SpeedFile(i) {
			return nil, fmt.Errorf("%s holds %s where %s was due: it holds runs only, numbered with no gap",
				folder, entry.Name(), verdict.SpeedFile(i))
		}
		run, err := readRun(filepath.Join(folder, entry.Name()))
		if err != nil {
			return nil, err
		}
		all = append(all, run)
	}
	return all, nil
}
