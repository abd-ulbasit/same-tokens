// The rows about "alone": before the first kill each engine answers every
// question one at a time. It is the control. If two engines do not agree there,
// or not with the library, no difference after a kill means anything.

package handover

import (
	"fmt"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// controls is the answers of alone: for question i (from 0) at temperature 0 and
// at Chance.
type controls [][2][]wire.Token

// aloneAnswers holds the rows about alone, and gives the lines that the kills
// are compared with.
func aloneAnswers(want verdict.KillsReference, asked Asked, run kills.Run) (controls, error) {
	var lists [2]controls
	var marks [2]string
	for e, answers := range run.Alone {
		list, mark, err := oneList(want, answers)
		if err != nil {
			return nil, fmt.Errorf("alone, engine %d: %w", e+1, err)
		}
		lists[e], marks[e] = list, mark
	}
	first := run.Kills[0]
	switch {
	case marks[0] == marks[1]:
		return nil, fmt.Errorf("alone: both lists are of engine %q", marks[0])
	case marks != [2]string{first.Victim, first.Survivor} && marks != [2]string{first.Survivor, first.Victim}:
		return nil, fmt.Errorf("alone: the engines are %q and %q, the first kill's are %q and %q",
			marks[0], marks[1], first.Victim, first.Survivor)
	}
	if err := enginesAgree(lists); err != nil {
		return nil, err
	}
	return lists[0], asTheLibrary(want, asked, lists[0])
}

// oneList takes each question at each temperature exactly once, whole, all from
// one engine.
func oneList(want verdict.KillsReference, answers []kills.Answer) (controls, string, error) {
	if len(answers) != 2*len(want.Questions) {
		return nil, "", fmt.Errorf("%d answers, want %d", len(answers), 2*len(want.Questions))
	}
	list, mark := make(controls, len(want.Questions)), ""
	for _, a := range answers {
		warmth, err := askedAs(want, a)
		if err != nil {
			return nil, "", err
		}
		at := fmt.Sprintf("question %d at %g", a.Question, a.Temperature)
		if list[a.Question-1][warmth] != nil {
			return nil, "", fmt.Errorf("%s is there twice", at)
		}
		if err := wholeAnswer(want, a); err != nil {
			return nil, "", fmt.Errorf("%s: %w", at, err)
		}
		switch {
		case a.Problem != "":
			return nil, "", fmt.Errorf("%s: it says %q", at, a.Problem)
		case a.Wait != 0:
			return nil, "", fmt.Errorf("%s: a wait of %d ms without a hand-over", at, a.Wait)
		}
		for _, line := range a.Lines {
			if mark == "" {
				mark = line.Engine
			}
			if line.Engine != mark {
				return nil, "", fmt.Errorf("lines of two engines, %q and %q", mark, line.Engine)
			}
		}
		list[a.Question-1][warmth] = a.Lines
	}
	return list, mark, nil
}

// askedAs refuses a question that is not one of the reference's, asked at
// temperature 0 or at Chance with its seed, a line without an engine's mark, and
// a line without a fingerprint: two that are both empty would count as equal. It
// gives 0 or 1 for the temperature.
func askedAs(want verdict.KillsReference, a kills.Answer) (warmth int, err error) {
	if a.Question < 1 || a.Question > len(want.Questions) {
		return warmth, fmt.Errorf("question %d, the reference has %d", a.Question, len(want.Questions))
	}
	switch a.Temperature {
	case 0:
	case verdict.Chance:
		warmth = 1
		if seed := want.Questions[a.Question-1].Seed; a.Seed != seed {
			return warmth, fmt.Errorf("question %d at %g: asked with seed %d, want %d", a.Question, verdict.Chance, a.Seed, seed)
		}
	default:
		return warmth, fmt.Errorf("question %d at temperature %g, want 0 or %g", a.Question, a.Temperature, verdict.Chance)
	}
	for i, line := range a.Lines {
		if line.Engine == "" {
			return warmth, fmt.Errorf("question %d at %g: token %d is of an engine without a mark",
				a.Question, a.Temperature, i+1)
		}
		if f := line.Fingerprint; len(f) != 16 || strings.Trim(f, "0123456789abcdef") != "" {
			return warmth, fmt.Errorf("question %d at %g: the fingerprint %q at token %d is not 16 hex digits",
				a.Question, a.Temperature, f, i+1)
		}
	}
	return warmth, nil
}

// wholeAnswer says why an answer is not whole: the asked length, and positions one
// after the other from the length of the question.
func wholeAnswer(want verdict.KillsReference, a kills.Answer) error {
	switch n := len(a.Lines); {
	case n < want.Length:
		return fmt.Errorf("%d lines of %d: a lost answer", n, want.Length)
	case n > want.Length:
		return fmt.Errorf("%d lines of %d", n, want.Length)
	}
	first := len(want.Questions[a.Question-1].Prompt)
	for i, line := range a.Lines {
		if line.Position != first+i {
			return fmt.Errorf("line %d is at position %d, want %d", i+1, line.Position, first+i)
		}
	}
	return nil
}

func enginesAgree(lists [2]controls) error {
	for q := range lists[0] {
		for warmth, temperature := range []float64{0, verdict.Chance} {
			for i, line := range lists[0][q][warmth] {
				other := lists[1][q][warmth][i]
				if line.Token != other.Token || line.Fingerprint != other.Fingerprint {
					return fmt.Errorf("alone, question %d at %g, token %d: the two engines differ: %d %s and %d %s",
						q+1, temperature, i+1, line.Token, line.Fingerprint, other.Token, other.Fingerprint)
				}
			}
		}
	}
	return nil
}

// asTheLibrary holds the tokens of alone against the reference, as far as it
// goes. With rule 4 broken, chance is counted from another place, so the answers
// at Chance are other ones from the start: there the two engines are held
// against each other alone.
func asTheLibrary(want verdict.KillsReference, asked Asked, alone controls) error {
	for q, question := range want.Questions {
		for warmth, temperature := range []float64{0, verdict.Chance} {
			if warmth == 1 && asked.Broken == "rule 4" {
				continue
			}
			for i, token := range question.Answers[warmth] {
				if got := alone[q][warmth][i].Token; got != token {
					return fmt.Errorf("alone, question %d at %g, token %d: it is %d, the library gives %d",
						q+1, temperature, i+1, got, token)
				}
			}
		}
	}
	return nil
}
