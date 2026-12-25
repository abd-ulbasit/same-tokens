// The second group of rules: every answer of the kills against that of alone.
// Nothing here refuses; it counts, and what it counts is printed also when the
// answer is that they differ.

package handover

import (
	"fmt"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// atOne counts the answers of one temperature.
type atOne struct {
	answers, finished, tokens, fingerprints int
	// The first other token of a handed-over answer, counted from the hand-over:
	// 0 is the survivor's first. behind says how many there were.
	behind, nearest, farthest int
}

// Seen is what a run that was not refused showed.
type Seen struct {
	kills      int
	where      string
	at         [2]atOne
	lost       int // answers that are not whole
	first      string
	wait       int // the longest, in milliseconds
	pushed     int
	unfinished [4]int // victims with 0, 1, 2 and another number of unfinished answers
}

// Passed says whether every answer was that of alone.
func (k Seen) Passed() bool {
	other := k.at[0].tokens + k.at[0].fingerprints + k.at[1].tokens + k.at[1].fingerprints
	return k.lost == 0 && other == 0
}

func judgeRounds(want verdict.KillsReference, run kills.Run, alone controls) Seen {
	seen := Seen{kills: len(run.Kills), where: run.Where}
	for r, k := range run.Kills {
		seen.pushed += k.After.Pushed - k.Before.Pushed
		if n := k.Last.Waiting; n >= 0 && n <= 2 {
			seen.unfinished[n]++
		} else {
			seen.unfinished[3]++
		}
		for _, a := range k.Answers {
			seen.add(want, r+1, k, a, alone)
		}
	}
	return seen
}

// add counts one answer. Rounds and answers come in order, so the first
// difference that is noted is the first of the run.
func (s *Seen) add(want verdict.KillsReference, round int, k kills.Kill, a kills.Answer, alone controls) {
	warmth, _ := askedAs(want, a) // rounds has seen that there is no error
	at, lines := &s.at[warmth], alone[a.Question-1][warmth]
	name := fmt.Sprintf("round %d, question %d at %g", round, a.Question, a.Temperature)
	at.answers++
	s.wait = max(s.wait, a.Wait)
	token, fingerprint := otherAt(a.Lines, lines)
	from := handOver(k, a)
	handed := handedOver(k, a)
	if err := wholeAnswer(want, a); err != nil {
		s.lost++
		s.note("%s: %v", name, err)
	} else if handed {
		at.finished++
	}
	if token >= 0 {
		at.tokens++
		if handed {
			at.hit(token - from)
		}
	}
	if fingerprint >= 0 {
		at.fingerprints++
	}
	s.noteLine(name, a.Lines, lines, token, fingerprint)
}

// noteLine names the first place where this answer is not that of alone. At one
// place the token comes before its fingerprint: it is what a person sees.
func (s *Seen) noteLine(name string, got, alone []wire.Token, token, fingerprint int) {
	switch {
	case token >= 0 && (fingerprint < 0 || token <= fingerprint):
		s.note("%s, token %d: the token is %d, alone %d", name, token+1, got[token].Token, alone[token].Token)
	case fingerprint >= 0:
		s.note("%s, token %d: the fingerprint is %s, alone %s",
			name, fingerprint+1, got[fingerprint].Fingerprint, alone[fingerprint].Fingerprint)
	}
}

func (s *Seen) note(format string, args ...any) {
	if s.first == "" {
		s.first = fmt.Sprintf(format, args...)
	}
}

func (a *atOne) hit(behind int) {
	if a.behind == 0 {
		a.nearest, a.farthest = behind, behind
	}
	a.behind++
	a.nearest, a.farthest = min(a.nearest, behind), max(a.farthest, behind)
}

// Lines is what is printed, one fact a line.
func (s Seen) Lines() []string {
	lines := []string{fmt.Sprintf("kills: %d of %s", s.kills, s.where)}
	for warmth, temperature := range []float64{0, verdict.Chance} {
		a := s.at[warmth]
		first := "no other token behind a hand-over"
		if a.behind > 0 {
			first = fmt.Sprintf("first other token %d to %d tokens behind the hand-over", a.nearest, a.farthest)
		}
		lines = append(lines, fmt.Sprintf("temperature %g: %d answers, %d finished by another engine, "+
			"%d with other tokens, %d with other fingerprints; %s",
			temperature, a.answers, a.finished, a.tokens, a.fingerprints, first))
	}
	lines = append(lines,
		fmt.Sprintf("answers lost: %d", s.lost),
		fmt.Sprintf("longest wait at a hand-over: %d ms", s.wait),
		// The record has no count of the victim's from before the round.
		fmt.Sprintf("push-outs in the survivors during the rounds: %d", s.pushed),
		fmt.Sprintf("victims with 0, 1 and 2 unfinished answers right before the kill: %d, %d, %d, and %d with another number",
			s.unfinished[0], s.unfinished[1], s.unfinished[2], s.unfinished[3]))
	if s.first != "" {
		lines = append(lines, "first difference: "+s.first)
	}
	return lines
}
