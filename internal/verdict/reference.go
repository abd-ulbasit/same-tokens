// Package verdict is the judge of the engine: it holds what two runs of it saw
// against the outside reference, and says pass or why not. It has no files,
// clock or model, so anyone can work a verdict out again from the files.
//
// It exists apart from the engine so that the engine is never its own witness.
// If it were wrong, a wrong engine would be published as matching the
// reference. So it takes nothing for granted: a line, an answer or a
// fingerprint that is missing or extra is an error, never skipped, and the
// reference files are read as strictly as they are written.
//
// What it cannot see: the reference keeps only every 9th number of a row (every
// 99th score) for the real model, and does not say how wide a row is. Against
// the reference, a number between the kept ones shows only when it changes the
// row's largest, and a row a few numbers short of its width is not noticed. A
// fingerprint can be worked out again only where a run holds the scores.
package verdict

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// Reference is what the outside library gave: per question its tokens and the
// answer's, and rows of numbers inside the model.
type Reference struct {
	SHA256    string
	Questions []struct{ Prompt, Answer []int }
	Tolerance float64
	Values    []report.Values
}

// largestTolerance is the wider of the two limits the PRD fixes. A reference
// that asks for more was not made as the PRD says.
const largestTolerance = 0.00002

// Read reads tokens.json and values.json. It refuses two files of different
// models, and values that are not complete and in the order the engine makes them.
func Read(tokens, values io.Reader) (Reference, error) {
	want, err := readTokens(tokens)
	if err != nil {
		return Reference{}, fmt.Errorf("reading the reference tokens: %w", err)
	}
	if err := readValues(values, &want); err != nil {
		return Reference{}, fmt.Errorf("reading the reference layer values: %w", err)
	}
	return want, nil
}

// Ask is what the engine is told: the questions without their answers, and the
// places whose layer values the reference has.
func Ask(want Reference) report.Ask {
	ask := report.Ask{Length: len(want.Questions[0].Answer)}
	for _, q := range want.Questions {
		ask.Questions = append(ask.Questions, q.Prompt)
	}
	for _, v := range want.Values {
		place := report.Place{Question: v.Question, Position: v.Position}
		if len(ask.Watch) == 0 || ask.Watch[len(ask.Watch)-1] != place {
			ask.Watch = append(ask.Watch, place)
		}
	}
	return ask
}

func readTokens(rd io.Reader) (Reference, error) {
	raw, err := whole(rd)
	if err != nil {
		return Reference{}, err
	}
	// model and commit say where the real model came from; the tiny one has
	// neither. They, made_on and smallest_gap are for people and are not used.
	top, err := object(raw, []string{"sha256", "numbers", "made_on", "smallest_gap", "questions"}, "model", "commit")
	if err != nil {
		return Reference{}, err
	}
	want := Reference{SHA256: top.text("sha256")}
	top.keep("smallest_gap", checkGap(top.values["smallest_gap"]))
	if numbers := top.text("numbers"); numbers != "float32" {
		top.keep("numbers", fmt.Errorf("%q, want float32", numbers))
	}
	if len(want.SHA256) != 64 || strings.Trim(want.SHA256, "0123456789abcdef") != "" {
		top.keep("sha256", errors.New("not 64 lower-case hex digits"))
	}
	for i, entry := range top.list("questions") {
		prompt, answer, err := readQuestion(entry)
		if err == nil && i > 0 && len(answer) != len(want.Questions[0].Answer) {
			err = fmt.Errorf("%d answer tokens, question 1 has %d", len(answer), len(want.Questions[0].Answer))
		}
		if err != nil {
			return Reference{}, fmt.Errorf("question %d: %w", i+1, err)
		}
		want.Questions = append(want.Questions, struct{ Prompt, Answer []int }{prompt, answer})
	}
	return want, top.err
}

// checkGap reads smallest_gap, which no verdict uses, so that a doubled or
// unknown key in it does not pass unseen.
func checkGap(raw json.RawMessage) error {
	gap, err := object(raw, []string{"gap", "question", "step"})
	if err != nil {
		return err
	}
	for _, key := range []string{"gap", "question", "step"} {
		gap.float(key, 64)
	}
	return gap.err
}

func readQuestion(raw json.RawMessage) (prompt, answer []int, err error) {
	// The text is for people. So are the gaps between the two best scores: they
	// are no part of a verdict, but they must be numbers.
	q, err := object(raw, []string{"prompt", "answer", "gaps"}, "question")
	if err != nil {
		return nil, nil, err
	}
	prompt, answer = readTokenList(q, "prompt"), readTokenList(q, "answer")
	for _, gap := range q.list("gaps") {
		_, err := toFloat(gap, 64)
		q.keep("gaps", err)
	}
	// The last position the model reads of a one-token answer is the end of the
	// question, and the two places of layer values would be one.
	if q.err == nil && len(answer) < 2 {
		q.keep("answer", errors.New("fewer than 2 tokens"))
	}
	return prompt, answer, q.err
}

func readTokenList(q *record, key string) []int {
	var tokens []int
	for _, entry := range q.list(key) {
		token, err := toInt(entry)
		if err == nil && token < 0 {
			err = fmt.Errorf("a negative token %d", token)
		}
		q.keep(key, err)
		tokens = append(tokens, token)
	}
	return tokens
}
