// The rows that hold only for a run that says it is broken. There, "an answer
// differs" must mean that the planted mistake did it. A lost answer also gives
// another answer, and so would a switch that does nothing pass for caught. So
// each of these refuses.

package handover

import (
	"fmt"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// otherAt gives the index of the first token and of the first fingerprint that
// are not those of alone, -1 without one.
func otherAt(lines, alone []wire.Token) (token, fingerprint int) {
	token, fingerprint = -1, -1
	for i := range min(len(lines), len(alone)) {
		if token < 0 && lines[i].Token != alone[i].Token {
			token = i
		}
		if fingerprint < 0 && lines[i].Fingerprint != alone[i].Fingerprint {
			fingerprint = i
		}
	}
	return token, fingerprint
}

// ownReason holds the rows of a broken run.
func ownReason(want verdict.KillsReference, asked Asked, run kills.Run, alone controls) error {
	// First that nothing was lost: what follows reads whole answers.
	err := eachAnswer(run, func(_ kills.Kill, a kills.Answer) error { return wholeAnswer(want, a) })
	if err != nil {
		return err
	}
	seen := false
	err = eachAnswer(run, func(k kills.Kill, a kills.Answer) error {
		warmth, _ := askedAs(want, a) // rounds has seen that there is no error
		token, fingerprint := otherAt(a.Lines, alone[a.Question-1][warmth])
		if asked.Broken == "rule 1" {
			seen = seen || fingerprint >= 0
			return fastPath(token, fingerprint)
		}
		seen = seen || warmth == 1 && token >= 0
		return countedAgain(k, a, token, fingerprint)
	})
	if err != nil {
		return err
	}
	if !seen && asked.Broken == "rule 1" {
		return fmt.Errorf("no fingerprint is another one than alone: the switch did nothing")
	}
	if !seen {
		return fmt.Errorf("no token at %g is another one than alone: the switch did nothing", verdict.Chance)
	}
	return nil
}

// eachAnswer names the round and the question of what check found.
func eachAnswer(run kills.Run, check func(kills.Kill, kills.Answer) error) error {
	for r, k := range run.Kills {
		for _, a := range k.Answers {
			if err := check(k, a); err != nil {
				return fmt.Errorf("round %d, question %d at %g: %w", r+1, a.Question, a.Temperature, err)
			}
		}
	}
	return nil
}

// fastPath: rule 1 gives other scores first, and another token can only follow
// from them.
func fastPath(token, fingerprint int) error {
	if token >= 0 && (fingerprint < 0 || token < fingerprint) {
		return fmt.Errorf("the first other token, %d, comes before the first other fingerprint", token+1)
	}
	return nil
}

// countedAgain: rule 4 is about chance, and shows only behind a hand-over. At
// the first other token the scores are still those of alone, so the first other
// fingerprint comes later.
func countedAgain(k kills.Kill, a kills.Answer, token, fingerprint int) error {
	switch {
	case a.Temperature == 0 && (token >= 0 || fingerprint >= 0):
		return fmt.Errorf("it differs from alone at temperature 0, where there is no chance")
	case !wrote(k.Victim, a) && (token >= 0 || fingerprint >= 0):
		return fmt.Errorf("it was not handed over and differs from alone")
	case token >= 0 && a.Lines[token].Engine != k.Survivor:
		return fmt.Errorf("the first other token, %d, is the victim's", token+1)
	case fingerprint >= 0 && (token < 0 || fingerprint <= token):
		return fmt.Errorf("the first other fingerprint, %d, does not come after the first other token", fingerprint+1)
	}
	return nil
}
