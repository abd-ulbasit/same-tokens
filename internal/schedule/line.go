// Package schedule keeps the line of requests that one model answers, several at a
// time. At each step it says which request reads which of its tokens, in which
// blocks of memory, has the engine calculate all of them in one go, and picks the
// next token of each answer. It exists so that who gets memory, who waits and who
// gives memory up is decided in one place.
//
// The line is in order of arrival, and a request stays in its place until its
// answer has its length. The first few run: only they hold blocks. The order of
// arrival is what makes sure that everybody finishes. The oldest is served first
// and is never pushed out for another, so it finishes, and then the next one is
// the oldest. For the same reason nobody starts before one that came earlier,
// also when it would fit and the earlier one does not.
//
// When a block is needed and none is free, the request that runs and arrived last
// is pushed out: it gives its blocks back and later reads its tokens again from
// the start. It keeps the tokens it has and its place in line. The last one,
// because it is the furthest from being served first, and nobody older waits for
// it. It may be the one that asks for the block.
//
// If this package were wrong, a request could read at a wrong position or in
// another request's blocks, and its answer would still look like an answer. Or
// its answer would depend on who else was there, which this project is built to
// prevent. Or blocks would never come back, or a request would wait for ever.
//
// A Line is used by one goroutine at a time, and its pool by nobody else.
package schedule

import (
	"fmt"
	"math"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

// Settings say how many are worked on at once.
type Settings struct {
	Together int // most requests that run at once
	Rows     int // most rows in one step, 0 for no limit
	Threads  int
	// BreakRule4 is the version that must fail: see choose.
	BreakRule4 bool
}

// Request is one question and how long its answer is to be.
type Request struct {
	ID       int
	Question []int
	Length   int
	// Temperature and Seed say how each new token is chosen: see answer.Choose.
	Temperature float64 // 0 or more. At 0 the seed does nothing
	Seed        uint64
	// Watch may be nil, and may give nil. It is asked once for every row, so
	// again for a position that is read again after a push-out. What it gives is
	// engine.Row.Watch. A row has scores, also among its layer values, only if
	// its token is the last one known when it is read.
	Watch func(position int) func(part string, layer int, numbers []float32)
}

// Token is one token of an answer, as soon as it is known.
type Token struct {
	ID, Token   int
	Fingerprint string
	Last        bool // the answer has its length: the request has left the line
}

// Part is what one step calculated for one request: Rows rows from Position on.
type Part struct{ ID, Position, Rows int }

// request is one that is in the line.
type request struct {
	Request
	known []int         // the question, and the answer so far
	want  int           // len(known) when the answer has its length
	next  int           // the position it reads next. Before it, its blocks hold all
	held  memory.Holder // nothing while it does not run, and while it waits for its first block
}

// Line is the requests that are not finished.
type Line struct {
	model    *engine.Model
	pool     *memory.Pool
	settings Settings
	line     []*request // in order of arrival
	running  int        // the first so many of line run
	failed   error      // of the step that failed. The books may be half written
	Pushed   int        // times a request that held blocks lost them
}

// New makes an empty line. All blocks of p are free, and they are the line's.
func New(m *engine.Model, p *memory.Pool, s Settings) *Line {
	return &Line{model: m, pool: p, settings: s}
}

// Len is the number of requests that are not finished.
func (l *Line) Len() int { return len(l.line) }

// Add puts r at the end of the line. It refuses what could never be answered:
// in the line it would hold up everybody behind it, or fail a step, and after
// that the answers of all the others are lost too.
func (l *Line) Add(r Request) error {
	if l.failed != nil {
		return fmt.Errorf("schedule: adding request %d after a step failed: %w", r.ID, l.failed)
	}
	if err := l.check(r); err != nil {
		return fmt.Errorf("schedule: adding request %d of %d tokens and length %d: %w",
			r.ID, len(r.Question), r.Length, err)
	}
	l.line = append(l.line, &request{
		Request: r,
		known:   slices.Clone(r.Question), // it grows, and is compared with labels
		want:    len(r.Question) + r.Length,
	})
	return nil
}

func (l *Line) check(r Request) error {
	// engine.Step would refuse the whole step, with everybody's rows.
	if err := Fits(r.Question, r.Length, l.model.Positions(), l.model.Vocabulary()); err != nil {
		return err
	}
	switch s := l.settings; {
	// answer.Choose would panic on it, in the middle of everybody's step.
	case !(r.Temperature >= 0) || math.IsInf(r.Temperature, 1): // the first half takes NaN too
		return fmt.Errorf("temperature %v, want a number of 0 or more", r.Temperature)
	case s.Together < 1 || s.Rows < 0 || s.Threads < 1:
		return fmt.Errorf("it could never run with %d requests at once, %d rows a step and %d threads",
			s.Together, s.Rows, s.Threads)
	case slices.ContainsFunc(l.line, func(other *request) bool { return other.ID == r.ID }):
		return fmt.Errorf("a request with this ID is in the line already")
	}
	// The last token of the answer is never read, so it needs no place.
	if need := l.blocksFor(len(r.Question) + r.Length - 1); need > l.pool.Blocks() {
		return fmt.Errorf("it needs %d blocks of %d positions, there are %d",
			need, l.pool.Positions(), l.pool.Blocks())
	}
	return nil
}

// Fits says whether a model of this size could ever answer a question with length
// new tokens, however much memory there is.
func Fits(question []int, length, positions, vocabulary int) error {
	switch {
	case len(question) == 0:
		return fmt.Errorf("a question of 0 tokens")
	case length < 1:
		return fmt.Errorf("length %d, want at least 1 token", length)
	// Written as a difference: the sum of the two could overflow.
	case length > positions-len(question):
		return fmt.Errorf("%d tokens and %d of the answer, the model has %d positions",
			len(question), length, positions)
	}
	if at := slices.IndexFunc(question, func(t int) bool { return t < 0 || t >= vocabulary }); at >= 0 {
		return fmt.Errorf("token %d at position %d: the model knows %d tokens", question[at], at, vocabulary)
	}
	return nil
}

// blocksFor is how many blocks so many positions take.
func (l *Line) blocksFor(positions int) int {
	return (positions + l.pool.Positions() - 1) / l.pool.Positions()
}
