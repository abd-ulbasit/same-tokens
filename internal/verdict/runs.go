package verdict

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// Runs judges two runs of the engine that were made in different ways. It names
// everything that is wrong, each at the first place in its run. A nil error says:
// in these two runs, for this model, on the processor they ran on, the tokens
// match, the layer values are near enough to the reference and bit for bit the
// same in both, and the fingerprints are equal. Where a run holds the scores,
// its token and fingerprint follow from them.
func Runs(want Reference, first, second report.Run) error {
	if len(want.Questions) == 0 {
		return errors.New("the reference holds no questions")
	}
	return errors.Join(
		oneRun(want, "first run", first),
		oneRun(want, "second run", second),
		twoWays(first, second),
		sameFingerprints(first.Answers, second.Answers),
		sameValues(first.Values, second.Values),
	)
}

func oneRun(want Reference, which string, run report.Run) error {
	var problems []error
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("%s: "+format, append([]any{which}, args...)...))
	}
	if run.SHA256 != want.SHA256 {
		add("it loaded the model %q, the reference is of %q", run.SHA256, want.SHA256)
	}
	if err := oneAtATime(run); err != nil {
		add("%w", err)
	}
	if run.Threads < 1 || run.LargestStep < 1 || !(run.Load >= 0) {
		add("%d threads, a largest step of %d and a load of %g cannot be", run.Threads, run.LargestStep, run.Load)
	}
	if len(run.Answers) != len(want.Questions) {
		add("%d answers, want %d", len(run.Answers), len(want.Questions))
	}
	for i := range min(len(run.Answers), len(want.Questions)) {
		if err := answer(want.Questions[i].Answer, run.Answers[i]); err != nil {
			add("question %d: %w", i+1, err)
			break
		}
	}
	if err := Values(want.Values, run.Values, want.Tolerance); err != nil {
		add("layer values: %w", err)
	}
	if err := scoresOfRun(want, run); err != nil {
		add("%w", err)
	}
	return errors.Join(problems...)
}

// oneAtATime refuses what Runs, Speed and Processors say nothing about: a run
// that broke a rule on purpose, or one that answered several questions at once.
// Its tokens can match the reference all the same.
func oneAtATime(run report.Run) error {
	if run.Broken != "" || run.Together != 0 {
		return fmt.Errorf("it says broken %q and %d requests together: this judgement is of the safe path, one question at a time",
			run.Broken, run.Together)
	}
	return nil
}

// answer counts tokens from 1, as the PRD does for the place of a change.
func answer(want []int, got report.Answer) error {
	if len(got.Tokens) != len(want) || len(got.Fingerprints) != len(want) {
		return fmt.Errorf("%d tokens and %d fingerprints, want %d of each", len(got.Tokens), len(got.Fingerprints), len(want))
	}
	for i, token := range got.Tokens {
		if token != want[i] {
			return fmt.Errorf("token %d is %d, want %d", i+1, token, want[i])
		}
		// Two fingerprints that are both empty would count as equal.
		if len(got.Fingerprints[i]) != 16 {
			return fmt.Errorf("fingerprint %d is %q, not 16 hex digits", i+1, got.Fingerprints[i])
		}
	}
	// The speed rule divides by Last.
	if !(got.First > 0 && got.Last >= got.First) {
		return fmt.Errorf("first token after %g seconds and last after %g cannot be", got.First, got.Last)
	}
	return nil
}

// twoWays refuses two runs that would not show that the way of running does not matter.
func twoWays(first, second report.Run) error {
	var problems []error
	if first.LargestStep == second.LargestStep {
		problems = append(problems, fmt.Errorf("both runs had a largest step of %d, they must differ", first.LargestStep))
	}
	if first.Threads == second.Threads {
		problems = append(problems, fmt.Errorf("both runs had %d threads at most, they must differ", first.Threads))
	}
	if slices.EqualFunc(first.Answers, second.Answers, sameTimes) {
		problems = append(problems, errors.New("every answer took the same time to the last bit in both runs: one run, copied"))
	}
	return errors.Join(problems...)
}

// Two real runs never take the same time to the last bit, for every answer.
func sameTimes(a, b report.Answer) bool { return a.First == b.First && a.Last == b.Last }

// sameValues wants the same bits from both runs: near enough to the reference is
// not enough for one engine against itself. Lines that are not the reference's
// lines are for oneRun to name.
func sameValues(first, second []report.Values) error {
	for i := range min(len(first), len(second)) {
		if err := sameRow(first[i], second[i]); err != nil {
			return fmt.Errorf("the layer values of the two runs differ: %s: %w", name(first[i]), err)
		}
	}
	return nil
}

func sameRow(a, b report.Values) error {
	if len(a.Numbers) != len(b.Numbers) {
		return fmt.Errorf("%d numbers and %d", len(a.Numbers), len(b.Numbers))
	}
	for i, x := range a.Numbers {
		if math.Float32bits(x) != math.Float32bits(b.Numbers[i]) {
			return fmt.Errorf("number %d is %.9g and %.9g", i, x, b.Numbers[i])
		}
	}
	if math.Float32bits(a.Largest) != math.Float32bits(b.Largest) {
		return fmt.Errorf("largest is %.9g and %.9g", a.Largest, b.Largest)
	}
	return nil
}

// sameFingerprints looks at what both runs have; what one of them lacks, oneRun says.
func sameFingerprints(first, second []report.Answer) error {
	for q := range min(len(first), len(second)) {
		a, b := first[q].Fingerprints, second[q].Fingerprints
		for i := range min(len(a), len(b)) {
			if a[i] != b[i] {
				return fmt.Errorf("question %d, token %d: the fingerprints of the two runs differ, %s and %s", q+1, i+1, a[i], b[i])
			}
		}
	}
	return nil
}
