package schedule

import (
	"fmt"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/answer"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

// Step calculates one step: it plans who reads what, has the engine calculate
// all those rows in one call, and then picks the tokens that are now known. It
// gives the tokens and the parts in the order of the line. It fails on an empty
// line. After any error the Line is not to be used again.
func (l *Line) Step() ([]Token, []Part, error) {
	if l.failed != nil {
		return nil, nil, fmt.Errorf("schedule: a step after one that failed: %w", l.failed)
	}
	tokens, parts, err := l.step()
	if err != nil {
		l.failed = err
		return nil, nil, fmt.Errorf("schedule: %w", err)
	}
	return tokens, parts, nil
}

func (l *Line) step() ([]Token, []Part, error) {
	if len(l.line) == 0 {
		return nil, nil, fmt.Errorf("a step of an empty line")
	}
	p := l.plan()
	scores, err := l.model.Step(p.rows, l.settings.Threads)
	if err != nil {
		return nil, nil, fmt.Errorf("a step of %d requests: %w", len(p.parts), err)
	}
	// Only now, with every row calculated: a block may be called full, and a
	// request may give its blocks back.
	var tokens []Token
	done := 0 // rows of the parts seen so far
	for i, r := range p.of {
		done += p.parts[i].Rows
		r.next += p.parts[i].Rows
		if r.next%l.pool.Positions() == 0 {
			l.pool.Fill(&r.held)
		}
		if r.next == len(r.known) {
			tokens = append(tokens, l.choose(r, scores[done-1]))
		}
	}
	// In every step, not only in tests: wrong books mean wrong answers later.
	if err := l.checkBooks(); err != nil {
		return nil, nil, fmt.Errorf("after a step of %d requests: %w", len(p.parts), err)
	}
	return tokens, p.parts, nil
}

// choose takes the next token of r from the scores of its last known one. A
// request whose answer is complete gives its blocks back and leaves the line.
func (l *Line) choose(r *request, scores []float32) Token {
	// Rule 4: the position counts from the first token of the question, so who
	// carries the answer on in a new request gets the same random numbers.
	position := len(r.known)
	if l.settings.BreakRule4 {
		position -= len(r.Question) // from this request's first new token
	}
	token := answer.Choose(scores, r.Temperature, r.Seed, position)
	t := Token{ID: r.ID, Token: token, Fingerprint: answer.Fingerprint(scores)}
	r.known = append(r.known, t.Token)
	if len(r.known) == r.want {
		t.Last = true
		l.pool.Stop(&r.held)
		l.line = slices.DeleteFunc(l.line, func(other *request) bool { return other == r })
		l.running--
	}
	return t
}

// checkBooks holds the pool's books against what the requests hold.
func (l *Line) checkBooks() error {
	holders := make([]*memory.Holder, len(l.line))
	for i, r := range l.line {
		holders[i] = &r.held
	}
	return l.pool.Check(holders)
}
