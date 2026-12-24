// The log of steps: which rows of which question each step of a run
// calculated. It is all the engine says about answering several questions at
// once, so who was together, who shared a block and who was pushed out is worked
// out here, and a log that cannot be true is refused. If this were wrong, a run
// that never shared memory, or calculated each question alone, could pass as one
// that did.
//
// The rules are those of docs/milestones/3-interfaces.md, "Rules of the judge",
// and one that follows from how a step is planned: rows are only of tokens the
// question knows. This file holds what goes in and comes out and the rules about
// a step by itself and the totals. steps_walk.go follows each question from step
// to step. steps_blocks.go counts blocks.

package verdict

import (
	"fmt"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// Asked is what the log of steps is judged against. All lists have one entry per
// question. Arrives is not looked at in a run with each question alone.
type Asked struct {
	Questions        [][]int
	Lengths, Arrives []int
	Positions        int // per block: 16, and other sizes in the random orders
}

// Seen is worked out from Run.Steps, never taken from the engine's word.
type Seen struct {
	Steps, Rows    int     // empty steps not counted
	PerStep        float64 // requests per step, on average
	Shared         int     // blocks a question jumped over and had never calculated itself
	Found          int     // blocks it jumped over and had calculated before: its own, found again
	Pushed         int     // times a question lost its blocks, as far as the log shows it
	PushedInAnswer int     // of those, after its first token was known
	Again          int     // rows at positions the question had calculated before
	Crowded        int     // steps that read more blocks, counted for each question, than there are
}

// Steps works out what happened in a run from its log of steps. An error says
// that the log cannot be true; the Seen that comes with it means nothing. Steps
// are numbered from 0, as in Arrives, and questions from 1.
//
// Pushed can be too low, never too high: a push-out that comes back where it
// was, or that shares more than it lost, looks like waiting or sharing.
func Steps(asked Asked, run report.Run) (Seen, error) {
	if err := askedAndAnswered(asked, run); err != nil {
		return Seen{}, err
	}
	for step, parts := range run.Steps {
		if err := oneStep(asked, run.Together, step, parts); err != nil {
			return Seen{}, err
		}
	}
	if err := totals(run); err != nil {
		return Seen{}, err
	}
	w := newWalk(asked, run)
	for step, parts := range run.Steps {
		if err := w.step(step, parts); err != nil {
			return Seen{}, err
		}
	}
	return w.end()
}

// askedAndAnswered checks what the walk relies on: that each question has its
// lists, and each answer the length that was asked for.
func askedAndAnswered(asked Asked, run report.Run) error {
	n := len(asked.Questions)
	if n == 0 || asked.Positions < 1 {
		return fmt.Errorf("judging a log of %d questions with %d positions per block: want at least 1 of each", n, asked.Positions)
	}
	if len(asked.Lengths) != n || (run.Together != 0 && len(asked.Arrives) != n) {
		return fmt.Errorf("judging a log of %d questions with %d lengths and %d arrivals: want one of each per question",
			n, len(asked.Lengths), len(asked.Arrives))
	}
	if len(run.Answers) != n {
		return fmt.Errorf("judging a log: %d answers, want one for each of %d questions", len(run.Answers), n)
	}
	for i, answer := range run.Answers {
		if len(asked.Questions[i]) == 0 || asked.Lengths[i] < 1 {
			return fmt.Errorf("judging a log: question %d has %d tokens and a length of %d, want at least 1 of each",
				i+1, len(asked.Questions[i]), asked.Lengths[i])
		}
		if len(answer.Tokens) != asked.Lengths[i] || len(answer.Fingerprints) != asked.Lengths[i] {
			return fmt.Errorf("judging a log: question %d has %d tokens and %d fingerprints, want %d of each",
				i+1, len(answer.Tokens), len(answer.Fingerprints), asked.Lengths[i])
		}
	}
	return nil
}

// oneStep checks what a step must be on its own: who is in it and what a part
// can be. A run alone has Together 0 and exactly one question in every step.
func oneStep(asked Asked, together, step int, parts [][3]int) error {
	if together == 0 && len(parts) != 1 {
		return fmt.Errorf("step %d: %d questions in a run alone, want exactly 1", step, len(parts))
	}
	if together != 0 && len(parts) > together {
		return fmt.Errorf("step %d: %d questions, want at most %d together", step, len(parts), together)
	}
	seen := map[int]bool{}
	for _, part := range parts {
		question, position, rows := part[0], part[1], part[2]
		if question < 1 || question > len(asked.Questions) {
			return fmt.Errorf("step %d: question %d, want 1 to %d", step, question, len(asked.Questions))
		}
		if seen[question] {
			return fmt.Errorf("step %d: question %d is there twice, want once at most", step, question)
		}
		seen[question] = true
		// Not position+rows: a huge number of rows would overflow.
		if position < 0 || rows < 1 || rows > asked.Positions-position%asked.Positions {
			return fmt.Errorf("step %d: question %d: %d rows from position %d, want 1 row or more inside one block of %d",
				step, question, rows, position, asked.Positions)
		}
	}
	return nil
}

// totals counts again what the engine says it counted itself.
func totals(run report.Run) error {
	var counted report.Counted
	largest := 0
	for _, parts := range run.Steps {
		rows := 0
		for _, part := range parts {
			rows += part[2]
		}
		if len(parts) > 0 {
			counted.Steps++
		}
		counted.Rows += rows
		largest = max(largest, rows)
	}
	if run.LargestStep != largest {
		return fmt.Errorf("the log: the run says largest_step %d, the most rows in one step are %d", run.LargestStep, largest)
	}
	if run.Counted != counted {
		return fmt.Errorf("the log: the run counted %d steps and %d rows, the log has %d and %d",
			run.Counted.Steps, run.Counted.Rows, counted.Steps, counted.Rows)
	}
	return nil
}
