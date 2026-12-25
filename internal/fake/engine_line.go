package fake

// The fake of our engine calculates nothing but keeps the books of the real one:
// a line in order of arrival, blocks of 16 positions that a later request with
// the same beginning finds again, and push-outs of the youngest. It follows
// "How a step is planned" in docs/milestones/3-interfaces.md and is written
// apart from package schedule, so that the two can be held against each other.
//
// Simpler than the real one: a block holds no numbers, only its tokens; a step
// has no limit of rows, as the engine without -piece; and there is no model, the
// rule in rule.go writes the tokens. None of these changes a count that the tool
// reads.

import (
	"fmt"
	"hash/fnv"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

const blockSize = 16

type engineBlock struct {
	label   []int // the tokens from position 0 to the end of the block; nil: never shared
	users   int
	filling bool
}

type engineRequest struct {
	id         int
	known      []int // the question, then the answer so far
	question   int   // how many of them are the question
	want       int   // len(known) when the answer has its length
	next       int   // the position it reads next
	held       []*engineBlock
	calculated int // positions that were calculated once, also if lost since
	pushes     int
	out        chan wire.Token // one value for each token, then closed
}

type engineLine struct {
	together int
	blocks   []*engineBlock // all of them
	free     []*engineBlock // those nobody uses; the first is taken next
	line     []*engineRequest
	running  int // the first so many of line run
	company  bool
	fast     bool       // the sums take the fast path
	said     wire.State // what /state says, counted where it happens
	engineHabits
}

// written is a token that waits to be sent, and whether its answer ends with it.
type written struct {
	to    *engineRequest
	token wire.Token
	last  bool
}

func newEngineLine(together, blocks int) *engineLine {
	l := &engineLine{together: together, engineHabits: honestEngine()}
	l.allocate(blocks)
	return l
}

func (l *engineLine) allocate(blocks int) {
	l.blocks = make([]*engineBlock, blocks)
	for i := range l.blocks {
		l.blocks[i] = &engineBlock{}
	}
	l.free = slices.Clone(l.blocks)
}

func (l *engineLine) add(r *engineRequest) {
	l.said.Questions++
	l.said.Read += r.question
	r.id = l.said.Questions
	l.line = append(l.line, r)
}

type enginePart struct {
	r    *engineRequest
	rows int
}

// plan says who reads how many of its tokens in the next step.
func (l *engineLine) plan() (parts []enginePart) {
	for i := 0; i < len(l.line) && i < l.together; i++ {
		r := l.line[i]
		if i == l.running {
			// It starts when the free blocks hold all it has to read.
			if (len(r.known)+blockSize-1)/blockSize > len(l.free) {
				break
			}
			l.running++
		}
		if !l.room(r, i) {
			if i >= l.running {
				break // pushed out itself
			}
			continue // waits for a block that another is filling
		}
		parts = append(parts, enginePart{r, min(len(r.known), len(r.held)*blockSize) - r.next})
	}
	return parts
}

// room sees to it that r, the i-th in line, has a block for its next position.
func (l *engineLine) room(r *engineRequest, i int) bool {
	for r.next == len(r.held)*blockSize {
		var label []int // none for a block that holds the last known token
		if end := r.next + blockSize; end < len(r.known) {
			label = r.known[:end]
			if b := l.find(label); b != nil {
				if b.filling {
					return false
				}
				if b.users == 0 {
					l.free = slices.DeleteFunc(l.free, func(x *engineBlock) bool { return x == b })
				}
				b.users++
				r.held, r.next = append(r.held, b), end
				continue
			}
		}
		for len(l.free) == 0 {
			l.running--
			l.pushOut(l.line[l.running])
			if i >= l.running {
				return false
			}
		}
		b := l.free[0]
		l.free = l.free[1:]
		*b = engineBlock{label: slices.Clone(label), users: 1, filling: true}
		r.held = append(r.held, b)
	}
	return true
}

func (l *engineLine) find(label []int) *engineBlock {
	for _, b := range l.blocks {
		if b.label != nil && slices.Equal(b.label, label) {
			return b
		}
	}
	return nil
}

// pushOut takes the blocks of r, which reads them again later from position 0.
func (l *engineLine) pushOut(r *engineRequest) {
	if len(r.held) > 0 {
		l.release(r)
		l.said.Pushed++
		r.pushes++
	}
	r.next = 0
}

func (l *engineLine) release(r *engineRequest) {
	if last := r.held[len(r.held)-1]; last.filling {
		last.label, last.filling = nil, false
	}
	for _, b := range slices.Backward(r.held) {
		b.users--
		switch {
		case b.users > 0:
		case b.label == nil:
			l.free = slices.Insert(l.free, 0, b)
		default:
			l.free = append(l.free, b)
		}
	}
	r.held = nil
}

// step calculates one step and gives the tokens that are now known.
func (l *engineLine) step() (out []written) {
	parts := l.plan()
	if len(parts) == 0 {
		return nil
	}
	l.said.Steps++
	total := 0
	for _, p := range parts {
		for position := p.r.next; position < p.r.next+p.rows; position++ {
			l.said.Rows += l.count(l, p.r, position)
		}
		total += p.rows
	}
	l.company = l.running > 1
	for _, p := range parts {
		r := p.r
		r.next += p.rows
		r.calculated = max(r.calculated, r.next)
		if r.next%blockSize == 0 {
			r.held[len(r.held)-1].filling = false
		}
		if r.next == len(r.known) {
			out = append(out, l.take(r, total))
		}
	}
	l.called(l)
	return out
}

// take writes the next token of r, of a step of so many rows.
func (l *engineLine) take(r *engineRequest, rows int) written {
	token, print := l.choose(l, r, rows)
	t := wire.Token{Position: len(r.known), Token: token, Fingerprint: print, Engine: l.said.Engine}
	r.known = append(r.known, token)
	l.said.Written++
	last := len(r.known) == r.want
	if last {
		l.release(r)
		l.line = slices.DeleteFunc(l.line, func(x *engineRequest) bool { return x == r })
		l.running--
		l.ended(l, r)
	}
	return written{r, t, last}
}

// scores stands for the fingerprint of all scores after these tokens. Another
// salt is another result of the sums for the same tokens.
func scores(known []int, salt string) string {
	h := fnv.New64a()
	fmt.Fprint(h, known, salt)
	return fmt.Sprintf("%016x", h.Sum64())
}

// sums is what the model says after r.known in a step of so many rows. The real
// fast path multiplies four rows at a time, so what a row gets depends on how
// many are there with it. Here: other scores, the same token, from four rows on.
// So the same question alone twice agrees, and most answers with company do not.
func sums(l *engineLine, r *engineRequest, rows int) (int, string) {
	salt := ""
	if l.fast && rows >= 4 {
		salt = "four at a time"
	}
	return next(r.known), scores(r.known, salt)
}
