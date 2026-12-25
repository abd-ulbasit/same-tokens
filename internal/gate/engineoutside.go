package gate

// Point 5: what comes from outside. An engine that is wrong in the same way
// every time passes every other check.

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/report"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// outsideQuestions is how many of 48-apart.json the reference has too: questions
// 1, 2, 3, 5, 6, 7 and 8. They are found by what was sent.
const outsideQuestions = 7

// outsideTokens is how many tokens of each of those are held against the file.
const outsideTokens = 64

// outside is the reference: its questions with their answers, and for each the
// fingerprints of the answer.
type outside []struct {
	prompt, answer []int
	prints         []string
}

// readReference reads the reference in dir, with the readers of the engine's
// judge. A nil result is a problem that has been added.
func readReference(dir string, p *problems) outside {
	tokens, err1 := os.Open(filepath.Join(dir, "tokens.json"))
	values, err2 := os.Open(filepath.Join(dir, "values.json"))
	prints, err3 := os.Open(filepath.Join(dir, "fingerprints.json"))
	defer tokens.Close()
	defer values.Close()
	defer prints.Close()
	err := errors.Join(err1, err2, err3)
	var want verdict.Reference
	var kept report.Run
	if err == nil {
		want, err1 = verdict.Read(tokens, values)
		kept, err2 = report.ReadRun(prints)
		err = errors.Join(err1, err2)
	}
	if err != nil {
		p.add("reading the reference in %s: %w", dir, err)
		return nil
	}
	if len(kept.Answers) != len(want.Questions) {
		p.add("reading the reference in %s: %d questions have tokens, %d have fingerprints",
			dir, len(want.Questions), len(kept.Answers))
		return nil
	}
	var all outside
	for i, q := range want.Questions {
		// A short or empty list would be compared as far as it goes, and pass.
		if prints := len(kept.Answers[i].Fingerprints); prints != len(q.Answer) || prints < outsideTokens {
			p.add("reading the reference in %s: question %d: %d tokens and %d fingerprints, want one for each, %d or more",
				dir, i+1, len(q.Answer), prints, outsideTokens)
			return nil
		}
		all = append(all, struct {
			prompt, answer []int
			prints         []string
		}{q.Prompt, q.Answer, kept.Answers[i].Fingerprints})
	}
	return all
}

// hold compares the answers "alone" of safe with the reference's, as far as the
// reference goes.
func (ref outside) hold(safe *engineResult, folder engineFolder, p *problems) {
	seen := 0
	for _, a := range firstAsked(result{record: safe.record}) {
		for _, q := range ref {
			if !slices.Equal(q.prompt, a.Sent) {
				continue
			}
			seen++
			if !begins(a.Tokens, q.answer) {
				p.add("%s: question %d: alone, the first %d tokens are not those of the reference", safe.path, a.Question, len(q.answer))
			}
			if folder.fingerprints && !begins(a.Scores, q.prints) {
				p.add("%s: question %d: alone, the first %d fingerprints are not those of the reference",
					safe.path, a.Question, len(q.prints))
			}
		}
	}
	if seen != outsideQuestions {
		p.add("%s: the reference has %d questions to hold against alone, the file has %d of them",
			safe.path, outsideQuestions, seen)
	}
}

// begins says that all begins with the whole of want.
func begins[T comparable](all, want []T) bool {
	return len(all) >= len(want) && slices.Equal(all[:len(want)], want)
}
