// Package situations puts a server through every situation of the table and
// writes down what it saw: the tokens sent and received, the server's counters
// before and after, its settings and whatever went wrong.
//
// It is the half of the tool that runs; package judge is the half that decides,
// from the record alone. So this package never judges: an answer of the wrong
// length, a counter that fell or a changed answer goes into the record as it
// came. If it were wrong, the record would describe an experiment that did not
// happen, say questions sent one at a time and written down as "together", and
// judge could not tell.
package situations

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// Plan says what to run.
type Plan struct {
	Kind                    client.Kind // the only place where this package learns which server it has
	Command                 []string
	Questions               [][]int
	Also                    []string // files of the server that Command does not name, for the head
	Length, AtOnce          int      // 128, 8
	Cuts                    []int
	Memory, LowMemory       int
	Limit                   int // the normal limit; Speed compares it with 1
	StartLimit, AnswerLimit time.Duration
	Logs                    string // folder for the servers' logs, never committed
}

// session is one run of the tool: the plan and the record that grows.
type session struct {
	plan    Plan
	record  record.Record
	checked bool // the head has been written once, to see that it can be
	logLate bool // a server's log was waited for to the limit, see lateWait
}

// Run puts the server through the situations, in the order of the table. What
// goes wrong is written into the record. It returns an error only when nothing
// useful can be recorded: the plan cannot be run, the first server cannot be
// started or ends before it is ready, the file would be refused, or ctx ended.
//
// The record's QuestionsSHA256 stays empty: a Plan holds only the numbers, so
// whoever read the questions from a file fills it in.
func Run(ctx context.Context, p Plan) (record.Record, error) {
	s := &session{plan: p}
	err := s.run(ctx)
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return record.Record{}, fmt.Errorf("running the situations: %w", err)
	}
	return s.record, nil
}

func (s *session) run(ctx context.Context) error {
	p := s.plan
	if err := p.check(); err != nil {
		return err
	}
	head, err := newHead(p)
	if err != nil {
		return err
	}
	s.record = record.Record{Head: head, Cuts: slices.Clone(p.Cuts)}
	if err := os.MkdirAll(p.Logs, 0o700); err != nil {
		return fmt.Errorf("making the folder for the logs: %w", err)
	}
	alone := p.alone()
	err = s.onServer(ctx, p.Memory, p.Limit, func(r *running) *string {
		s.measure(ctx, r, record.Run{Situation: record.Alone}, alone, 1)
		return s.lastProblem()
	})
	if err != nil {
		return err
	}
	// The second server, so that "again" is not the same process twice.
	together := func(r *running) {
		s.measure(ctx, r, record.Run{Situation: record.Together}, alone, p.AtOnce)
	}
	err = s.usual(ctx,
		func(r *running) { s.measure(ctx, r, record.Run{Situation: record.AloneAgain}, alone, 1) },
		together,
		together,
	)
	if err != nil {
		return err
	}
	err = s.onServer(ctx, p.LowMemory, p.Limit, func(r *running) *string {
		s.measure(ctx, r, record.Run{Situation: record.LowMemory}, alone, p.AtOnce)
		return s.lastProblem()
	})
	if err != nil {
		return err
	}
	var finished []func(*running)
	for _, cut := range p.Cuts {
		finished = append(finished, func(r *running) { s.finished(ctx, r, cut) })
	}
	if err := s.usual(ctx, finished...); err != nil {
		return err
	}
	return s.kills(ctx)
}

// usual makes runs, each of which adds one run to the record, on servers with
// the usual memory: all on one server, or, for a kind that uses again what it
// calculated, each on a new one, or a run could be answered out of what the run
// before it left.
func (s *session) usual(ctx context.Context, runs ...func(*running)) error {
	perServer := len(runs)
	if s.plan.Kind.Fresh {
		perServer = 1
	}
	for some := range slices.Chunk(runs, perServer) {
		err := s.onServer(ctx, s.plan.Memory, s.plan.Limit, func(r *running) *string {
			for _, run := range some {
				run(r)
			}
			return s.lastProblem()
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// lastProblem is the Problem of the newest run.
func (s *session) lastProblem() *string { return &s.record.Runs[len(s.record.Runs)-1].Problem }

func (p Plan) check() error {
	switch {
	case len(p.Questions) == 0 || slices.ContainsFunc(p.Questions, func(q []int) bool { return len(q) == 0 }):
		return errors.New("the plan needs questions, none of them empty")
	case p.Length < 1 || p.AtOnce < 1:
		return fmt.Errorf("length %d and %d at once must each be 1 or more", p.Length, p.AtOnce)
	case !rising(p.Cuts) || p.Cuts[0] < 1 || p.Cuts[len(p.Cuts)-1] >= p.Length:
		// judge refuses such a file as a whole, so say it before the long run.
		return fmt.Errorf("the cuts %v must be at least one, each more than the one before, from 1 to %d",
			p.Cuts, p.Length-1)
	case p.StartLimit <= 0 || p.AnswerLimit <= 0:
		return fmt.Errorf("the limits %v to start and %v for an answer must be more than 0", p.StartLimit, p.AnswerLimit)
	}
	return nil
}

// rising says that there are cuts and that each is more than the one before.
func rising(cuts []int) bool {
	for i := 1; i < len(cuts); i++ {
		if cuts[i] <= cuts[i-1] {
			return false
		}
	}
	return len(cuts) > 0
}

// alone is every question, asked for the whole length.
func (p Plan) alone() []question {
	asks := make([]question, len(p.Questions))
	for i, q := range p.Questions {
		asks[i] = question{number: i + 1, send: q, length: p.Length}
	}
	return asks
}

// onServer starts a server with this much memory and this limit, lets use have
// it and kills it, also when use panics. use returns where an error from
// stopping is to be written: by then only it knows which run, or kill, was the
// last on this server.
func (s *session) onServer(ctx context.Context, memory, limit int, use func(*running) *string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	first := len(s.record.Servers) == 0
	log := fmt.Sprintf("server-%d.log", len(s.record.Servers)+1)
	r := s.plan.start(ctx, memory, limit, log)
	r.logLate = &s.logLate
	var problem *string // nil until use has returned
	defer func() {
		if stopped := r.stop(); problem != nil {
			note(problem, stopped)
		}
	}()
	// A server that never came up at all is a wrong command, not a result. One
	// that takes too long is a result: the rows say so, with the limit.
	if first && r.gone() {
		return fmt.Errorf("the first server, log in %s: %w", log, r.failed)
	}
	if r.process != nil {
		s.record.Servers = append(s.record.Servers, r.info)
	}
	if !s.checked && r.failed == nil {
		s.checked = true
		if err := record.Write(io.Discard, record.Record{Head: s.record.Head}); err != nil {
			return err
		}
	}
	problem = use(r)
	return nil
}

// finished asks for the rest of each answer of "alone": the question and the
// first cut tokens are sent as one new request.
func (s *session) finished(ctx context.Context, r *running, cut int) {
	alone := s.record.Runs[0].Answers
	var asks []question
	var missing error
	for i, q := range s.plan.Questions {
		at := slices.IndexFunc(alone, func(a record.Answer) bool { return a.Question == i+1 })
		if at < 0 || len(alone[at].Tokens) < cut {
			if missing == nil {
				missing = fmt.Errorf("question %d: no answer of at least %d tokens when alone", i+1, cut)
			}
			continue
		}
		send := slices.Concat(q, alone[at].Tokens[:cut])
		asks = append(asks, question{number: i + 1, send: send, length: s.plan.Length - cut})
	}
	run := record.Run{Situation: record.Finished, Cut: cut}
	note(&run.Problem, missing)
	s.measure(ctx, r, run, asks, 1)
}
