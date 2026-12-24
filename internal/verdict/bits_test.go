package verdict

import (
	"math"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

func oneBit(x float32) float32 { return math.Float32frombits(math.Float32bits(x) ^ 1) }

// Both are near enough to the reference, and the fingerprints are equal. Still,
// two runs of one engine must give the same bits.
func TestRunsRefusesOneBitBetweenTheRuns(t *testing.T) {
	want := example(t)
	for _, c := range []struct {
		name, want string
		spoil      func(*report.Run)
	}{
		{"a number in a layer", "the layer values of the two runs differ: question 1, position 0, layer 0, query: number 1 is -0.25 and -0.25000003", func(r *report.Run) { r.Values[2].Numbers[1] = oneBit(-0.25) }},
		{"a score", "question 1, position 0, layer -1, scores: number 0 is", func(r *report.Run) { r.Values[18].Numbers[0] = oneBit(-0.25) }},
		{"the largest", "question 1, position 0, layer -1, embed: largest is 0.5 and 0.50000006", func(r *report.Run) { r.Values[0].Largest = oneBit(0.5) }},
		{"the sign of zero", "number 1 is 0 and -0", func(r *report.Run) { r.Values[0].Numbers[1] = float32(math.Copysign(0, -1)) }},
		{"a shorter row", "embed: 2 numbers and 1", func(r *report.Run) { r.Values[0].Numbers = r.Values[0].Numbers[:1] }},
	} {
		a, b := honest(want, 1, 7), honest(want, 4, 3)
		a.Values[0].Numbers[1], b.Values[0].Numbers[1] = 0, 0
		c.spoil(&b)
		says(t, c.name, Runs(want, a, b), c.want)
	}
}

func TestFingerprint(t *testing.T) {
	// The check value of the design, made by Python.
	scores := []float32{1, float32(math.Copysign(0, -1)), 2.5, -3}
	if got := fingerprint(scores); got != "858aadf5f0978ed9" {
		t.Errorf("got %s", got)
	}
}

// Equal in both runs, so only working them out again from the scores shows it.
func TestRunsRefusesFingerprintsThatDoNotComeFromTheScores(t *testing.T) {
	want := example(t)
	a, b := honest(want, 1, 7), honest(want, 4, 3)
	for _, run := range []report.Run{a, b} {
		for _, answer := range run.Answers {
			for i := range answer.Fingerprints {
				answer.Fingerprints[i] = "0000000000000000"
			}
		}
	}
	says(t, "one constant", Runs(want, a, b), "first run: question 1, token 1: the fingerprint is 0000000000000000, its scores give ", "second run: ")
}

// The row at position 0 of question 1 chooses its first token, 7.
func TestScoresChooseTheToken(t *testing.T) {
	want := example(t)
	for _, c := range []struct {
		name, want string
		spoil      func(numbers []float32)
	}{
		{"another token scores higher", "question 1, token 1 is 7, its scores choose 8", func(n []float32) { n[8] = 1 }},
		{"a tie goes to the lowest", "token 1 is 7, its scores choose 3", func(n []float32) { n[3] = 0.5 }},
	} {
		run := honest(want, 1, 7)
		c.spoil(run.Values[18].Numbers)
		says(t, c.name, scoresOfRun(want, run), c.want)
	}
	run := honest(want, 1, 7)
	run.Values[18].Numbers[9] = 0.5 // a tie with a higher token changes nothing but the fingerprint
	if err := scoresOfRun(want, run); err == nil || strings.Contains(err.Error(), "choose") {
		t.Errorf("tie with a higher token: %v", err)
	}
}

func TestScoresEveryRowIsLookedAt(t *testing.T) {
	want := example(t)
	run := honest(want, 1, 7)
	run.Answers[1].Fingerprints[2] = "ffffffffffffffff" // the last row of the last question
	says(t, "the last row", scoresOfRun(want, run), "question 2, token 3: the fingerprint is ffffffffffffffff")
}

// Token 0 and token 1 score the same: token 0 is the one that is chosen.
func TestScoresTieWithToken0(t *testing.T) {
	want := example(t)
	run := honest(want, 1, 7)
	scores := run.Values[18].Numbers
	scores[0], scores[1], scores[7] = 0.5, 0.5, -0.25
	run.Answers[0].Tokens[0], run.Answers[0].Fingerprints[0] = 0, fingerprint(scores)
	if err := scoresOfRun(want, run); err != nil {
		t.Error(err)
	}
}

func TestScoresRowsWithoutAToken(t *testing.T) {
	want := example(t)
	if err := scoresOfRun(want, honest(want, 1, 7)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		spoil func(*report.Run)
	}{
		{"question 0", func(r *report.Run) { r.Values[18].Question = 0 }},
		{"a question the reference lacks", func(r *report.Run) { r.Values[18].Question, r.Answers = 3, append(r.Answers, r.Answers[0]) }},
		{"a question the run lacks", func(r *report.Run) { r.Answers = r.Answers[:0] }},
		{"before the end of the question", func(r *report.Run) { r.Values[18].Position = -1 }},
		{"past the answer", func(r *report.Run) { r.Values[18].Position = 3 }},
		{"no such token", func(r *report.Run) { r.Answers[0].Tokens = nil }},
		{"no such fingerprint", func(r *report.Run) { r.Answers[0].Fingerprints = nil }},
	} {
		run := honest(want, 1, 7)
		c.spoil(&run)
		says(t, c.name, scoresOfRun(want, run), "scores: the run has no token and fingerprint for this row")
	}
}
