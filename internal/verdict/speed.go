// The PRD's speed rule, from the row "The engine is too slow in Go" in its table
// of risks: if it says too slow, we stop and decide about Rust. A wrong "fast
// enough" would end the looking. So a run that does not fit the rule is refused,
// never judged.
//
// What it cannot see: that the three runs of a try were made in a row, on which
// machine, or that a run was taken out of the folder afterwards and the later
// ones renamed. Only the history of the repository shows that.

package verdict

import (
	"fmt"
	"math"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// Decision is what the speed rule says about all the runs there are.
type Decision string

// The three things the rule can say.
const (
	FastEnough Decision = "fast enough"
	TooSlow    Decision = "too slow: stop"
	TooBusy    Decision = "too busy to say: take all three again"
)

// The numbers of the rule. None of them may be changed without the PRD.
const (
	speedQuestions = 16
	speedTokens    = 64
	speedThreads   = 1
	runsPerTry     = 3
	speedFloor     = 10 // tokens a second; exactly this reaches it
	busyLoad       = 4  // a slow answer decides only with a load under this
)

// SpeedFile names the file of runs[i] in the folder of speed runs. Numbers with
// no gap show a run that was taken out of the middle.
func SpeedFile(i int) string { return fmt.Sprintf("speed-%03d.json", i+1) }

// Speed judges every run there is, the oldest first, so runs[i] is SpeedFile(i).
// A slow answer on a quiet machine decides for good, however old: a busy machine
// can only make an answer slower. A pass needs the last three alone. The
// reference is here so that a fast engine with wrong answers, or a run of
// another model, is not "fast enough".
func Speed(want Reference, runs []report.Run) (Decision, error) {
	if err := speedReference(want); err != nil {
		return "", err
	}
	if len(runs) == 0 || len(runs)%runsPerTry != 0 {
		return "", fmt.Errorf("%d runs, they come in threes", len(runs))
	}
	// All are looked at before any is judged: no verdict from a folder with a bad run.
	for i, run := range runs {
		if err := speedRun(want, run); err != nil {
			return "", fmt.Errorf("%s: %w", SpeedFile(i), err)
		}
	}
	for _, run := range runs {
		if _, speed := Slowest(run); speed < speedFloor && run.Load < busyLoad {
			return TooSlow, nil
		}
	}
	for _, run := range runs[len(runs)-runsPerTry:] {
		if _, speed := Slowest(run); speed < speedFloor {
			return TooBusy, nil
		}
	}
	return FastEnough, nil
}

// Slowest gives the question, from 1, whose answer was the slowest of the run,
// and its speed in tokens a second: its 64 tokens divided by the time from
// sending the question to the last token, so reading the question counts. It is
// for runs that Speed has accepted.
func Slowest(run report.Run) (question int, speed float64) {
	for i, a := range run.Answers {
		if s := speedTokens / a.Last; question == 0 || s < speed {
			question, speed = i+1, s
		}
	}
	return question, speed
}

// speedReference refuses another reference: that of the tiny model would let
// runs of the tiny model pass.
func speedReference(want Reference) error {
	if len(want.Questions) != speedQuestions {
		return fmt.Errorf("the speed rule is for %d questions of %d tokens, the reference has %d questions",
			speedQuestions, speedTokens, len(want.Questions))
	}
	for i, q := range want.Questions {
		if len(q.Answer) != speedTokens {
			return fmt.Errorf("the speed rule is for answers of %d tokens, question %d of the reference has %d",
				speedTokens, i+1, len(q.Answer))
		}
	}
	return nil
}

// speedRun says why a run cannot be judged.
func speedRun(want Reference, run report.Run) error {
	if run.SHA256 != want.SHA256 {
		return fmt.Errorf("it loaded the model %q, the reference is of %q", run.SHA256, want.SHA256)
	}
	if run.Threads != speedThreads {
		return fmt.Errorf("%d threads, the speed rule is for %d", run.Threads, speedThreads)
	}
	// This way round, so that "not a number" is refused too.
	if !(run.Load >= 0 && run.Load <= math.MaxFloat64) {
		return fmt.Errorf("a load of %g cannot be", run.Load)
	}
	if len(run.Answers) != len(want.Questions) {
		return fmt.Errorf("%d answers, want %d", len(run.Answers), len(want.Questions))
	}
	for i, a := range run.Answers {
		// Tokens, counts and the order of the two times, as for any run.
		if err := answer(want.Questions[i].Answer, a); err != nil {
			return fmt.Errorf("question %d: %w", i+1, err)
		}
		// First is not after Last, so this covers both.
		if a.Last > math.MaxFloat64 {
			return fmt.Errorf("question %d: not a finite time", i+1)
		}
	}
	return nil
}
