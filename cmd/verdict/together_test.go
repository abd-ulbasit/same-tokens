package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// handLog is a small true run of the 32 questions, made by hand. Each question
// calculates its blocks, but for these. Question 2 comes after question 1 has
// had two steps, and is pushed out after its first tokens: it starts again and
// finds its first three blocks. Question 4, behind the same beginning, shares
// them. Then the other odd questions go together, and after them the other even
// ones, which all share the three blocks of the common beginning. Question 1 is
// never pushed out, as the witness wants.
func handLog(t *testing.T, ask report.Ask) report.Run {
	t.Helper()
	var steps [][][3]int
	at := func(q int) []int { return []int{q, 0} } // question and position
	rows := func(q []int) (part [3]int) {
		asked := len(ask.Questions[q[0]-1])
		known := max(asked, q[1]+1)
		n := min(16-q[1]%16, known-q[1])
		part = [3]int{q[0], q[1], n}
		q[1] += n
		return part
	}
	// finish takes questions to their last row, together.
	finish := func(qs ...[]int) {
		for {
			var parts [][3]int
			for _, q := range qs {
				if q[1] < len(ask.Questions[q[0]-1])+63 {
					parts = append(parts, rows(q))
				}
			}
			if parts == nil {
				return
			}
			steps = append(steps, parts)
		}
	}
	one, two, four := at(1), at(2), at(4)
	steps = append(steps, [][3]int{rows(one)}, [][3]int{rows(one)})
	for two[1] <= 48 {
		steps = append(steps, [][3]int{rows(one), rows(two)})
	}
	for range 8 { // question 2 is not in these steps: it was pushed out
		steps = append(steps, [][3]int{rows(one)})
	}
	two[1], four[1] = 48, 48
	finish(one, two, four)
	var odd, even [][]int
	for q := 3; q <= 31; q += 2 {
		odd = append(odd, at(q))
	}
	for q := 6; q <= 32; q += 2 {
		even = append(even, []int{q, 48})
	}
	finish(odd...)
	finish(even...)
	return report.Run{Together: 32, Blocks: 96, Steps: steps}
}

// three writes the two runs alone and one together, all answering alike.
func three(t *testing.T) (ask report.Ask, alone, again, run report.Run) {
	t.Helper()
	want := reference(t, tokens, values)
	code, out, errs := start(t, "ask-together", tokens, values)
	if code != 0 || errs != "" {
		t.Fatalf("ask-together: exit %d, errors:\n%s", code, errs)
	}
	ask, err := report.ReadAsk(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	answers := func() []report.Answer {
		var all []report.Answer
		for q := range 32 {
			a := report.Answer{Tokens: slices.Clone(want.Questions[q/2].Answer), First: 1, Last: 2}
			for k := range 64 {
				a.Fingerprints = append(a.Fingerprints, strconv.FormatUint(uint64(1<<60+q*100+k), 16))
			}
			all = append(all, a)
		}
		return all
	}
	alone = report.Run{SHA256: want.SHA256, Threads: 4, LargestStep: 1, Answers: answers()}
	again = report.Run{SHA256: want.SHA256, Threads: 2, LargestStep: 7, Answers: answers()}
	for _, one := range []struct {
		run   *report.Run
		piece int
	}{{&alone, 1}, {&again, 7}} {
		for q, question := range ask.Questions {
			for p := 0; p < len(question)+63; {
				n := min(one.piece, 16-p%16, max(len(question), p+1)-p)
				one.run.Steps = append(one.run.Steps, [][3]int{{q + 1, p, n}})
				p += n
			}
		}
		count(one.run)
	}
	run = handLog(t, ask)
	run.SHA256, run.Threads, run.Answers = want.SHA256, 4, answers()
	count(&run)
	return ask, alone, again, run
}

func count(run *report.Run) {
	run.Counted, run.LargestStep = report.Counted{}, 0
	for _, parts := range run.Steps {
		rows := 0
		for _, part := range parts {
			rows += part[2]
		}
		if len(parts) > 0 {
			run.Counted.Steps++
		}
		run.Counted.Rows += rows
		run.LargestStep = max(run.LargestStep, rows)
	}
}

func files(t *testing.T, runs ...report.Run) []string {
	t.Helper()
	dir := t.TempDir()
	args := []string{"together", tokens, values}
	for i, run := range runs {
		args = append(args, save(t, filepath.Join(dir, strconv.Itoa(i)+".json"), run))
	}
	return args
}

func TestTogether(t *testing.T) {
	_, alone, again, run := three(t)
	args := files(t, alone, again, run)
	code, out, errs := start(t, args...)
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if code != 0 || errs != "" || !strings.HasPrefix(lines[len(lines)-1], "ok ") {
		t.Fatalf("exit %d, out:\n%serrors:\n%s", code, out, errs)
	}
	for _, line := range []string{"path: the safe one", "most requests at once: 32", "blocks of memory: 96",
		"push-outs, at least: 1", "blocks shared, never calculated by who shared them: 45",
		"push-outs after the first token of an answer, at least: 1",
		"answers that differ from alone: 0 of 32", "fingerprints that differ from alone: 0 of 2048"} {
		if !slices.Contains(lines, line) {
			t.Errorf("no line %q in:\n%s", line, out)
		}
	}
	if strings.Contains(out, "first difference") {
		t.Errorf("a first difference where there is none:\n%s", out)
	}

	// The fast path: question 1 differs after the 2 steps it had alone.
	run.Broken = "rule 1"
	for k := 2; k < 64; k++ {
		run.Answers[0].Fingerprints[k] = strings.Repeat("f", 16)
	}
	code, out, errs = start(t, files(t, alone, again, run)...)
	for _, said := range []string{"path: the one that breaks rule 1 on purpose\n", "answers that differ from alone: 0 of 32\n",
		"fingerprints that differ from alone: 62 of 2048\n", "first difference: question 1, token 3: the fingerprint is", "\ndiffer  verdict together"} {
		if code != 1 || !strings.Contains(out, said) {
			t.Errorf("exit %d, no %q in:\n%serrors:\n%s", code, said, out, errs)
		}
	}

	// One answer on the safe path: judged, and it differs.
	run.Broken = ""
	run.Answers[0].Fingerprints = alone.Answers[0].Fingerprints
	run.Answers[1].Tokens[0]++
	code, out, errs = start(t, files(t, alone, again, run)...)
	if code != 1 || !strings.Contains(out, "answers that differ from alone: 1 of 32\n") || !strings.Contains(out, "first difference: question 2, token 1: the token is") {
		t.Errorf("exit %d, out:\n%serrors:\n%s", code, out, errs)
	}
}

// A refused run is not a result: exit 2, and nothing on the way out.
func TestTogetherRefused(t *testing.T) {
	_, alone, again, run := three(t)
	broken := run
	broken.Broken = "rule 1" // and nothing differs
	cut := files(t, alone, again, run)
	cutOff(t, cut[5])
	for said, args := range map[string][]string{
		"the witness":               files(t, alone, again, broken),
		"together is 0":             files(t, alone, again, again),
		"alone, both":               files(t, alone, alone, run),
		"reading the run":           cut,
		"gone":                      {"together", tokens, values, "gone", "gone", "gone"},
		"usage:":                    {"together", tokens, values, "gone", "gone"},
		"together is asked with 16": {"together", tinyTokens, tinyValues, cut[3], cut[4], cut[3]},
		"reference has 6":           {"ask-together", tinyTokens, tinyValues},
	} {
		code, out, errs := start(t, args...)
		if code != 2 || out != "" || !strings.Contains(errs, said) {
			t.Errorf("%q: exit %d, out %q, errors:\n%s", said, code, out, errs)
		}
	}
}

func TestTogetherCannotBeWritten(t *testing.T) {
	_, alone, again, run := three(t)
	closed, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer closed.Close()
	for _, args := range [][]string{files(t, alone, again, run), {"ask-together", tokens, values}} {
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
