// What the outside library gave for the questions of the kills, which package
// handover judges: tokens.json at
// temperature 0 and sampled.json at 0.8, read as strictly as the other
// reference files. If this were wrong, two engines that are wrong together could
// pass for right.

package verdict

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// Chance is the temperature above 0 that every question of the kills is also
// asked at.
const Chance = 0.8

// KillsReference is the questions of the kills and the library's answers.
type KillsReference struct {
	Length    int // tokens of each answer in a run of kills
	Questions []KillsQuestion
}

// KillsQuestion is one of them. Answers[0] is at temperature 0 and Answers[1] at
// Chance, asked with Seed.
type KillsQuestion struct {
	Prompt  []int
	Answers [2][]int
	Seed    uint64
}

// killsLength is how long the answers of a run are, for the two sets of
// questions there are, and 0 for any other. The tiny model's answers in the
// kills are much longer than the reference's: the engine writes them so fast.
func killsLength(questions, tokens int) int {
	switch {
	case questions == 16 && tokens == 64:
		return 64
	case questions == 6 && tokens == 24:
		return 180
	}
	return 0
}

// ReadKillsReference reads tokens.json and sampled.json of one model.
func ReadKillsReference(tokens, sampled io.Reader) (KillsReference, error) {
	zero, err := readTokens(tokens)
	if err != nil {
		return KillsReference{}, fmt.Errorf("reading the reference tokens: %w", err)
	}
	var want KillsReference
	for _, q := range zero.Questions {
		want.Questions = append(want.Questions, KillsQuestion{Prompt: q.Prompt, Answers: [2][]int{q.Answer}})
	}
	if err := readSampled(sampled, zero.SHA256, &want); err != nil {
		return KillsReference{}, fmt.Errorf("reading the reference at a temperature: %w", err)
	}
	// readTokens saw that there is a question and all answers have one length.
	n, length := len(want.Questions), len(want.Questions[0].Answers[0])
	if want.Length = killsLength(n, length); want.Length == 0 {
		return KillsReference{}, fmt.Errorf("%d questions of %d tokens: the kills are judged with 16 of 64 or 6 of 24",
			n, length)
	}
	return want, nil
}

// readSampled fills in the answers at Chance. The random numbers and distances
// are for the check in Python; here they only have to be numbers.
func readSampled(rd io.Reader, sha string, want *KillsReference) error {
	raw, err := whole(rd)
	if err != nil {
		return err
	}
	top, err := object(raw, []string{"sha256", "numbers", "temperature", "border", "made_on", "nearest", "questions"},
		"model", "commit")
	if err != nil {
		return err
	}
	if top.text("sha256") != sha {
		top.keep("sha256", errors.New("of another model than the tokens"))
	}
	if numbers := top.text("numbers"); numbers != "float32" {
		top.keep("numbers", fmt.Errorf("%q, want float32", numbers))
	}
	if at := top.float("temperature", 64); at != Chance {
		top.keep("temperature", fmt.Errorf("temperature %v, want %v", at, Chance))
	}
	top.float("border", 64)
	top.keep("nearest", checkNearest(top.values["nearest"]))
	entries := top.list("questions")
	if top.err == nil && len(entries) != len(want.Questions) {
		return fmt.Errorf("%d questions, the tokens have %d", len(entries), len(want.Questions))
	}
	for i, entry := range entries {
		if top.err != nil {
			break
		}
		if err := readSampledQuestion(entry, &want.Questions[i]); err != nil {
			return fmt.Errorf("question %d: %w", i+1, err)
		}
	}
	return top.err
}

func checkNearest(raw json.RawMessage) error {
	nearest, err := object(raw, []string{"distance", "question", "step"})
	if err != nil {
		return err
	}
	for _, key := range []string{"distance", "question", "step"} {
		nearest.float(key, 64)
	}
	return nearest.err
}

func readSampledQuestion(raw json.RawMessage, question *KillsQuestion) error {
	q, err := object(raw, []string{"prompt", "seed", "answer", "random", "distance"}, "question")
	if err != nil {
		return err
	}
	if !slices.Equal(readTokenList(q, "prompt"), question.Prompt) {
		q.keep("prompt", errors.New("not the question of the tokens"))
	}
	seed := q.int("seed")
	if seed < 0 {
		q.keep("seed", errors.New("a negative seed"))
	}
	question.Seed = uint64(seed)
	question.Answers[1] = readTokenList(q, "answer")
	if n, m := len(question.Answers[1]), len(question.Answers[0]); n != m {
		q.keep("answer", fmt.Errorf("%d tokens at %v, the tokens have %d", n, Chance, m))
	}
	for _, key := range []string{"random", "distance"} {
		for _, entry := range q.list(key) {
			_, err := toFloat(entry, 64)
			q.keep(key, err)
		}
	}
	return q.err
}
