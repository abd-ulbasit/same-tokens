package main

// The questions go through the line of requests of package schedule, each alone
// or several at once. What each step calculated is written down as it happens:
// it is all another program has to see who was answered together with whom.

import (
	"fmt"
	"io"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/report"
	"github.com/abd-ulbasit/same-tokens/internal/schedule"
)

// now reads the clock for both ends of every time: when a question is sent, and
// when a step is done. makePool makes the blocks. Only a test replaces them.
var (
	now      = time.Now
	makePool = newPool
)

// answering is a run while it is being made.
type answering struct {
	o        options
	ask      report.Ask
	model    *engine.Model
	run      *report.Run
	progress io.Writer

	sent   []time.Time      // per question: when it joined the line
	values []*watchedValues // per question
	done   int              // questions that have their whole answer
}

// answerAll adds to r everything that comes from answering the questions.
func answerAll(r *report.Run, model *engine.Model, o options, ask report.Ask, progress io.Writer) error {
	n := len(ask.Questions)
	a := &answering{o: o, ask: ask, model: model, run: r, progress: progress,
		sent: make([]time.Time, n), values: make([]*watchedValues, n)}
	for i := range n {
		a.values[i] = newWatchedValues(i+1, ask.Watch)
	}
	r.Answers = make([]report.Answer, n)
	answer := a.eachAlone
	if o.together != 0 {
		answer = a.together
	}
	if err := answer(); err != nil {
		return err
	}
	for _, v := range a.values {
		if err := v.missing(o.sizes.Layers); err != nil {
			return fmt.Errorf("%s: %w", o.ask, err)
		}
		r.Values = append(r.Values, v.all()...)
	}
	r.Counted = report.Counted{Steps: model.Steps, Rows: model.Rows}
	// Read from the model, not from the flag: it says which path the sums took.
	if model.BreakRule1 {
		r.Broken = "rule 1"
	}
	return nil
}

// line makes a line of its own pool of so many blocks, for so many at once.
func (a *answering) line(together, blocks int) *schedule.Line {
	settings := schedule.Settings{Together: together, Rows: a.o.piece, Threads: a.o.threads}
	// The number Step is given: sums starts that many for a multiplication and
	// does not count which of them got work.
	a.run.Threads = settings.Threads
	return schedule.New(a.model, makePool(a.o.sizes, blocks), settings)
}

// eachAlone answers one question after the other, each with a line and a pool of
// its own. When they arrive does not count.
func (a *answering) eachAlone() error {
	for i, question := range a.ask.Questions {
		// The clock first: a person waits while the blocks are made, too.
		a.sent[i] = now()
		line := a.line(1, blocksFor(question, a.ask.Length))
		err := a.send(line, i)
		for err == nil && line.Len() > 0 {
			err = a.step(line)
		}
		if err != nil {
			return fmt.Errorf("%s: answering question %d of %d: %w", a.o.ask, i+1, len(a.ask.Questions), err)
		}
	}
	return nil
}

// together is the clock of the line. Before each step, everyone joins whose step
// has come; then the line takes one step. A turn without anybody in the line is
// written down as a step without parts, so the steps of the file count as
// Arrives does.
func (a *answering) together() error {
	line := a.line(a.o.together, a.o.blocks)
	a.run.Together, a.run.Blocks = a.o.together, a.o.blocks
	waiting := len(a.ask.Questions)
	for step := 0; waiting > 0 || line.Len() > 0; step++ {
		for i := range a.ask.Questions {
			if arrives(a.ask, i) != step {
				continue
			}
			a.sent[i] = now()
			if err := a.send(line, i); err != nil {
				return fmt.Errorf("%s: adding question %d before step %d: %w", a.o.ask, i+1, step, err)
			}
			waiting--
		}
		if line.Len() == 0 {
			a.run.Steps = append(a.run.Steps, [][3]int{})
			continue
		}
		if err := a.step(line); err != nil {
			return fmt.Errorf("%s: step %d with %d questions in the line: %w", a.o.ask, step, line.Len(), err)
		}
	}
	return nil
}

// arrives is the step before which question i joins the line. An ask without
// Arrives has everybody there from the start.
func arrives(ask report.Ask, i int) int {
	if len(ask.Arrives) == 0 {
		return 0
	}
	return ask.Arrives[i]
}

// send puts question i at the end of the line. Its clock is running by then.
func (a *answering) send(line *schedule.Line, i int) error {
	return line.Add(schedule.Request{
		ID: i + 1, Question: a.ask.Questions[i], Length: a.ask.Length, Watch: a.values[i].watch,
	})
}

// step takes one step of the line and writes down what came of it.
func (a *answering) step(line *schedule.Line) error {
	tokens, parts, err := line.Step()
	if err != nil {
		return err
	}
	// The time of every token of this step: now that all of the step is done.
	stepped := now()
	a.log(parts)
	for _, t := range tokens {
		a.note(t, stepped)
	}
	return nil
}

func (a *answering) log(parts []schedule.Part) {
	step, rows := make([][3]int, len(parts)), 0
	for i, p := range parts {
		step[i] = [3]int{p.ID, p.Position, p.Rows}
		rows += p.Rows
	}
	a.run.Steps = append(a.run.Steps, step)
	a.run.LargestStep = max(a.run.LargestStep, rows)
}

// note adds a token to its answer, with its time since the question was sent.
func (a *answering) note(t schedule.Token, stepped time.Time) {
	answer := &a.run.Answers[t.ID-1]
	answer.Tokens = append(answer.Tokens, t.Token)
	answer.Fingerprints = append(answer.Fingerprints, t.Fingerprint)
	seconds := stepped.Sub(a.sent[t.ID-1]).Seconds()
	if len(answer.Tokens) == 1 {
		answer.First = seconds
	}
	if !t.Last {
		return
	}
	answer.Last = seconds
	a.done++
	// Together, the questions do not finish in their order: say how many have.
	of := ""
	if a.o.together != 0 {
		of = fmt.Sprintf(", %d of %d done", a.done, len(a.ask.Questions))
	}
	fmt.Fprintf(a.progress, "question %d of %d: %d tokens read, %d written, %.2f s%s\n",
		t.ID, len(a.ask.Questions), len(a.ask.Questions[t.ID-1]), len(answer.Tokens), seconds, of)
}
