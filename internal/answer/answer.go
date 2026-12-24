// Package answer turns scores into tokens: it sends one question through the
// engine, picks the highest score, sends that token back in, and so on until the
// answer has its length. It exists so that the engine only ever calculates rows,
// and choosing and remembering are in one place that is not the engine.
//
// If it were wrong, a right engine would still give wrong answers: a token at the
// wrong position, another token than the best one, a fingerprint that does not
// change when the scores do, or blocks that never come back.
package answer

import (
	"fmt"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// Settings say how one question is answered.
type Settings struct {
	Length, Threads int
	Piece           int   // most rows of the question in one Step, 0 for all
	Watch           []int // positions whose layer values are wanted
}

// Result is the answer to one question, and what was seen while making it.
type Result struct {
	report.Answer
	Values      []report.Values // Question is left 0
	LargestStep int
}

// now reads the clock for the start of a Run. Only a test replaces it.
var now = time.Now

// Run answers one question, whose tokens start at position 0. It takes blocks
// from p as the positions need them and has given all of them back when it
// returns. First and Last are counted from the call.
func Run(m *engine.Model, p *memory.Pool, question []int, s Settings) (Result, error) {
	start := now()
	if err := check(m, question, s); err != nil {
		return Result{}, fmt.Errorf("answering a question of %d tokens: %w", len(question), err)
	}
	r := &request{model: m, pool: p, threads: s.Threads, watched: watched(s.Watch)}
	defer r.giveBack()

	result, err := r.answer(question, s, start)
	if err != nil {
		return Result{}, fmt.Errorf("answering a question of %d tokens: %w", len(question), err)
	}
	return result, nil
}

// check refuses what can be seen to be wrong before the first step.
func check(m *engine.Model, question []int, s Settings) error {
	switch {
	case len(question) == 0:
		return fmt.Errorf("a question of 0 tokens")
	case s.Length <= 0:
		return fmt.Errorf("length %d, want at least 1 token", s.Length)
	// Written as a difference: the sum of the two could overflow.
	case s.Length > m.Positions()-len(question):
		return fmt.Errorf("length %d after %d tokens: the model has %d positions",
			s.Length, len(question), m.Positions())
	case s.Piece < 0:
		return fmt.Errorf("piece %d, want 0 or more", s.Piece)
	}
	// The last token of the answer is never sent back in.
	read := len(question) + s.Length - 1
	for _, position := range s.Watch {
		if position < 0 || position >= read {
			return fmt.Errorf("watched position %d is never read: positions 0 to %d are", position, read-1)
		}
	}
	return nil
}

// answer sends the question, then each chosen token but the last.
func (r *request) answer(question []int, s Settings, start time.Time) (Result, error) {
	scores, err := r.ask(question, s.Piece)
	if err != nil {
		return Result{}, err
	}
	var result Result
	for {
		token := Best(scores)
		result.Tokens = append(result.Tokens, token)
		result.Fingerprints = append(result.Fingerprints, Fingerprint(scores))
		seconds := time.Since(start).Seconds()
		if len(result.Tokens) == 1 {
			result.First = seconds
		}
		if len(result.Tokens) == s.Length {
			result.Last = seconds
			break
		}
		position := len(question) + len(result.Tokens) - 1
		scores, err = r.step([]engine.Row{r.row(token, position, true)})
		if err != nil {
			return Result{}, err
		}
	}
	result.Values, result.LargestStep = r.values(), r.largest
	return result, nil
}
