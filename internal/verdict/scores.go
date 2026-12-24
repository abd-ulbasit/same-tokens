package verdict

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// fingerprint is the first 8 bytes of SHA-256 over the raw bits of the scores,
// the lowest byte of each first. The engine has its own function for this. It is
// written again here on purpose: the judge must not borrow the code it judges,
// or a mistake there would agree with itself.
func fingerprint(scores []float32) string {
	var raw []byte
	for _, score := range scores {
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(score))
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// scoresOfRun holds every row of scores in a run against the token and the
// fingerprint that the run says came from it.
func scoresOfRun(want Reference, run report.Run) error {
	for _, v := range run.Values {
		if v.Part != report.Parts[len(report.Parts)-1] {
			continue
		}
		if err := chosen(want, run, v); err != nil {
			return err
		}
	}
	return nil
}

func chosen(want Reference, run report.Run, v report.Values) error {
	question := v.Question - 1
	// Without an answer there is no token at any step, so the check below fails.
	var answer report.Answer
	var step int
	if question >= 0 && question < len(want.Questions) && question < len(run.Answers) {
		answer = run.Answers[question]
		// The scores at the end of the question choose the first token.
		step = v.Position - (len(want.Questions[question].Prompt) - 1)
	}
	if step < 0 || step >= len(answer.Tokens) || step >= len(answer.Fingerprints) {
		return errors.New(name(v) + ": the run has no token and fingerprint for this row")
	}
	best := 0 // the lowest token number on a tie
	for token, score := range v.Numbers {
		if score > v.Numbers[best] {
			best = token
		}
	}
	if answer.Tokens[step] != best {
		return fmt.Errorf("question %d, token %d is %d, its scores choose %d", v.Question, step+1, answer.Tokens[step], best)
	}
	if again := fingerprint(v.Numbers); answer.Fingerprints[step] != again {
		return fmt.Errorf("question %d, token %d: the fingerprint is %s, its scores give %s", v.Question, step+1, answer.Fingerprints[step], again)
	}
	return nil
}
