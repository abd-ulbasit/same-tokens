package judge

// The comparison of answers: their tokens, and the fingerprints of the scores
// where a server gives them, for the tables and for the price of the safe path.
// A fingerprint stands for all scores a token was chosen from. So the tokens can
// be the same while the fingerprints are not. At temperature 0 a token is chosen
// from its scores alone, so wherever the token differs, the fingerprint of that
// place must differ too.

import (
	"slices"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// fingerprintDigits is how long one fingerprint is: 16 small hex digits.
const fingerprintDigits = 16

// oneEach says that there are n fingerprints and each is one.
func oneEach(scores []string, n int) bool {
	bad := len(scores) != n
	for _, score := range scores {
		bad = bad || len(score) != fingerprintDigits || strings.Trim(score, "0123456789abcdef") != ""
	}
	return !bad
}

// fingerprinted wants one fingerprint for every new token. Without it two empty
// lists would pass for the same scores.
func fingerprinted(s subject) *refusal {
	for _, a := range s.run.Answers {
		if !oneEach(a.Scores, len(a.Tokens)) {
			return refuse(NoScores, "question %d: not one fingerprint of %d small hex digits for each token", a.Question, fingerprintDigits)
		}
	}
	return nil
}

// scoresOfKill is the same for what arrived before a kill.
func scoresOfKill(_ base, k record.Kill, _ []int) *refusal {
	if !oneEach(k.Scores, len(k.Received)) {
		return refuse(NoScores, "not one fingerprint of %d small hex digits for each token that arrived before the kill", fingerprintDigits)
	}
	return nil
}

// compare counts the answers that differ from "alone". The rule "missing" has
// made sure of one answer to every question; should a change ever let another
// list through, it is refused here and not counted as 0 changed. from is how
// many tokens at the start of each answer were not calculated in this row, and
// so have no fingerprint in it.
func (b base) compare(row *Row, answers []record.Answer, from int) *refusal {
	all := byQuestion(answers, len(b.alone))
	if len(all) != len(b.alone) {
		return refuse(Missing, "not one answer for each question: make the run again")
	}
	for i, a := range all {
		if why := b.asMany(b.alone[i], b.record.Length); why != nil {
			return why
		}
		if why := b.asMany(a, b.record.Length-from); why != nil {
			return why
		}
	}
	return differences(row, b.alone, all)
}

// asMany refuses a fingerprint too few, and one where the server gives none:
// lists of the wrong length must not pass for a comparison.
func (b base) asMany(a record.Answer, n int) *refusal {
	if !b.kind.prints {
		n = 0
	}
	if len(a.Scores) != n {
		return refuse(NoScores, "question %d: %d fingerprints where there must be %d", a.Question, len(a.Scores), n)
	}
	return nil
}

// differences counts in row the answers with another token and those with
// another fingerprint. Both lists hold one answer for each question, in order.
// The fingerprints of an answer are those of its last positions. It returns the
// first contradiction: see unexplained.
func differences(row *Row, alone, answers []record.Answer) *refusal {
	var why *refusal
	for i, a := range answers {
		// What was sent after the question is the first part of the answer.
		whole := slices.Concat(a.Sent[len(alone[i].Sent):], a.Tokens)
		token := firstDifference(alone[i].Tokens, whole)
		from := len(alone[i].Scores) - len(a.Scores)
		score := firstDifference(alone[i].Scores[from:], a.Scores)
		if score != 0 {
			score += from
		}
		tally(token, &row.Changed, &row.First, &row.Last)
		tally(score, &row.OtherScores, &row.ScoresFirst, &row.ScoresLast)
		row.Compared += len(a.Scores)
		if at := unexplained(alone[i], whole, a.Scores); why == nil && at != 0 {
			why = refuse(Contradiction, "question %d: another token at position %d, and the same fingerprint there: the tokens or the fingerprints are wrong",
				a.Question, at)
		}
	}
	return why
}

// unexplained is the first position, from 1, with another token than alone's and
// the same fingerprint, or 0. scores are those of the last places of whole: a
// place before them has none and is not asked.
func unexplained(alone record.Answer, whole []int, scores []string) int {
	from := len(whole) - len(scores)
	for i, score := range scores {
		if at := from + i; whole[at] != alone.Tokens[at] && score == alone.Scores[at] {
			return at + 1
		}
	}
	return 0
}

// tally adds one answer whose first difference is at this position, 0 for none.
func tally(at int, count, first, last *int) {
	if at == 0 {
		return
	}
	*count++
	if *first == 0 {
		*first = at
	}
	*first, *last = min(*first, at), max(*last, at)
}

// firstDifference is the position, from 1, of the first element that differs, or
// 0. Both have the same length: see wrongLength and asMany.
func firstDifference[T comparable](alone, other []T) int {
	for i, x := range alone {
		if x != other[i] {
			return i + 1
		}
	}
	return 0
}
