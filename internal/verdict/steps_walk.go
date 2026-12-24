// The log of steps, question by question: when a question may have rows, where
// they may start, and what it may jump over.

package verdict

import (
	"encoding/binary"
	"fmt"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// asking is what the log has shown of one question up to the step being judged.
type asking struct {
	tokens     []int        // the question and then its answer
	asked, end int          // tokens of the question; rows it needs, question + length - 1
	next       int          // the position after its last row: where it goes on
	high       int          // the position after the highest row it ever had
	last       int          // the step of its last row
	calculated map[int]bool // positions it had a row at
	held       map[int]bool // blocks it filled and, as far as the log shows, still has
}

// walk goes through the log in order.
type walk struct {
	asked     Asked
	run       report.Run
	questions []*asking
	// done holds the beginnings of the blocks that were calculated to their last
	// row in an earlier step, by any question.
	done  map[string]bool
	parts int // of all steps, for PerStep
	seen  Seen
}

func newWalk(asked Asked, run report.Run) *walk {
	w := &walk{asked: asked, run: run, done: map[string]bool{}}
	for i, question := range asked.Questions {
		w.questions = append(w.questions, &asking{
			tokens: append(append([]int{}, question...), run.Answers[i].Tokens...),
			asked:  len(question), end: len(question) + asked.Lengths[i] - 1,
			calculated: map[int]bool{}, held: map[int]bool{},
		})
	}
	return w
}

// beginning is the tokens of q from 0 to before end: what a block that ends
// there holds. Two blocks hold the same when these are equal.
func (q *asking) beginning(end int) string {
	var key []byte // 8 bytes a token
	for _, token := range q.tokens[:end] {
		key = binary.LittleEndian.AppendUint64(key, uint64(token))
	}
	return string(key)
}

// known is how many tokens of q there are before this step: the question, and
// one more for each row from the question's last token on.
func (q *asking) known() int { return max(q.asked, q.high+1) }

func (w *walk) step(step int, parts [][3]int) error {
	if len(parts) == 0 {
		return w.empty(step)
	}
	w.seen.Steps++
	w.parts += len(parts)
	w.forgetWhoMissed(parts)
	var full []string
	for _, part := range parts {
		q, position, rows := w.questions[part[0]-1], part[1], part[2]
		if err := w.when(step, part[0]); err != nil {
			return err
		}
		if err := w.nextPart(step, part[0], position, rows); err != nil {
			return err
		}
		w.rows(q, step, position, rows)
		if after := position + rows; after%w.asked.Positions == 0 {
			q.held[position/w.asked.Positions] = true
			full = append(full, q.beginning(after))
		}
	}
	if err := w.blocks(step, parts); err != nil {
		return err
	}
	// Only now: a block filled in this step cannot be shared in it.
	for _, beginning := range full {
		w.done[beginning] = true
	}
	return nil
}

// empty allows a step without rows only while nobody who has arrived waits.
func (w *walk) empty(step int) error {
	for i, q := range w.questions {
		if w.asked.Arrives[i] <= step && q.next < q.end {
			return fmt.Errorf("step %d is empty: question %d has arrived and is not finished, want a row for somebody", step, i+1)
		}
	}
	return nil
}

// forgetWhoMissed: a question without rows in a step may have been pushed out,
// which the log need not show, so its blocks no longer surely are its own.
func (w *walk) forgetWhoMissed(parts [][3]int) {
	there := map[int]bool{}
	for _, part := range parts {
		there[part[0]] = true
	}
	for i, q := range w.questions {
		if !there[i+1] {
			clear(q.held)
		}
	}
}

// when checks that a question has a part only between its arrival and its last
// row. Alone, arrivals do not count and the questions go one after another.
func (w *walk) when(step, question int) error {
	q := w.questions[question-1]
	if q.next == q.end {
		return fmt.Errorf("step %d: question %d had its last row, at position %d, want no more", step, question, q.end-1)
	}
	if w.run.Together != 0 {
		if arrives := w.asked.Arrives[question-1]; step < arrives {
			return fmt.Errorf("step %d: question %d is there, want not before step %d, when it arrives", step, question, arrives)
		}
		return nil
	}
	for i, earlier := range w.questions[:question-1] {
		if earlier.next < earlier.end {
			return fmt.Errorf("step %d: question %d in a run alone, want question %d finished first", step, question, i+1)
		}
	}
	return nil
}

// nextPart checks where a part starts and how far it reaches. A start that is
// not where the question stopped is a jump: it shared blocks, or it was pushed
// out.
func (w *walk) nextPart(step, question, position, rows int) error {
	q, size := w.questions[question-1], w.asked.Positions
	// Not position+rows > known: a huge position would overflow.
	if known := q.known(); position > known-rows {
		return fmt.Errorf("step %d: question %d: %d rows from position %d, want none after position %d, the last token it knows",
			step, question, rows, position, known-1)
	}
	if position == q.next {
		return nil
	}
	if w.run.Together == 0 || position%size != 0 {
		return fmt.Errorf("step %d: question %d goes on at position %d, want %d, or in a run together the start of a block of %d",
			step, question, position, q.next, size)
	}
	from := q.next
	if position < q.next || q.next%size != 0 {
		// It lost its blocks: it starts again at 0 and shares up to here. It cannot
		// have had a row in the step just before. A push-out frees at most the
		// blocks its victim held, and who pushed takes one, so the victim cannot
		// start again in the same step, and that step has a row for somebody. No
		// empty step can stand between: none is allowed while a question is not
		// finished. So forgetWhoMissed has forgotten its blocks already.
		if q.last == step-1 {
			return fmt.Errorf("step %d: question %d goes on at position %d, not %d, so it was pushed out: want no row in step %d",
				step, question, position, q.next, step-1)
		}
		from = 0
		w.seen.Pushed++
		if q.high >= q.asked {
			w.seen.PushedInAnswer++
		}
	}
	return w.jumpOver(step, question, from, position)
}

// jumpOver counts the blocks between from and to, each of which somebody must
// have calculated whole in an earlier step, with the same tokens from 0 on.
func (w *walk) jumpOver(step, question, from, to int) error {
	q, size := w.questions[question-1], w.asked.Positions
	for end := from + size; end <= to; end += size {
		if !w.done[q.beginning(end)] {
			return fmt.Errorf("step %d: question %d jumps over positions %d to %d, "+
				"want them calculated in an earlier step by a question with the same tokens from 0 to %d",
				step, question, end-size, end-1, end-1)
		}
		// A row at its last position: it calculated that block to its end.
		if q.calculated[end-1] {
			w.seen.Found++
		} else {
			w.seen.Shared++
		}
	}
	return nil
}

// rows moves the question on and counts what it calculated before.
func (w *walk) rows(q *asking, step, position, rows int) {
	q.last = step
	w.seen.Rows += rows
	for p := position; p < position+rows; p++ {
		if q.calculated[p] {
			w.seen.Again++
		}
		q.calculated[p] = true
	}
	q.next = position + rows
	q.high = max(q.high, q.next)
}

// end checks that every question had all its rows.
func (w *walk) end() (Seen, error) {
	for i, q := range w.questions {
		if q.next != q.end {
			return Seen{}, fmt.Errorf("the log ends after %d steps: question %d is at position %d, want rows up to position %d",
				len(w.run.Steps), i+1, q.next, q.end-1)
		}
	}
	// Every question had a row, so there was a step.
	w.seen.PerStep = float64(w.parts) / float64(w.seen.Steps)
	return w.seen, nil
}
