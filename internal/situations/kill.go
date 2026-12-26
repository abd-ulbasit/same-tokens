package situations

// The kills: stream an answer, kill the server in the middle of it, and ask a
// new server for the rest.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// kills makes one kill for every question at every cut, both in rising order:
// judge reads "killed earlier" that way. The server that answers one second
// half is the one killed next, so N kills take N+1 starts.
//
// After an error it goes on with the next kill on a new server, with two
// exceptions: a new server did not come up, or a step used up a whole time
// limit. Either would likely happen again, and 144 kills would each cost up to
// that limit. The kills left out say so, so that no row passes without them.
func (s *session) kills(ctx context.Context) error {
	for _, cut := range s.plan.Cuts {
		for i := range s.plan.Questions {
			s.record.Kills = append(s.record.Kills, record.Kill{Question: i + 1, Cut: cut})
		}
	}
	var (
		all     = s.record.Kills
		next    int          // the kill to make next
		pending *record.Kill // killed, its second half not yet asked
		gaveUp  error
	)
	for gaveUp == nil && (next < len(all) || pending != nil) {
		err := s.onServer(ctx, s.plan.Memory, s.plan.Limit, func(r *running) *string {
			last := pending
			if pending != nil {
				gaveUp, pending = s.secondHalf(ctx, r, pending), nil
			}
			if gaveUp != nil || next == len(all) {
				// An error from stopping this server goes to what it last did.
				return &last.Problem
			}
			k := &all[next]
			next++
			gaveUp = s.firstHalf(ctx, r, k)
			if len(k.Received) >= k.Cut {
				pending = k
			}
			return &k.Problem
		})
		if err != nil {
			return err
		}
	}
	for i := next; i < len(all); i++ {
		note(&all[i].Problem, fmt.Errorf("not tried: %w", gaveUp))
	}
	return nil
}

// firstHalf streams the question on r and kills r when the cut-th token is
// there. It returns why no further kill should be made, or nil.
func (s *session) firstHalf(ctx context.Context, r *running, k *record.Kill) (giveUp error) {
	note(&k.Problem, r.doubt)
	if r.failed != nil {
		note(&k.Problem, r.failed)
		return gaveUpAfter(k, "a new server did not come up")
	}
	k.Start = r.info.Start
	// Not r.within: it cancels when the server has ended, and then what the
	// killed server had already sent could be left unread.
	limit := s.plan.AnswerLimit
	ctx, cancel := context.WithTimeoutCause(ctx, limit, fmt.Errorf("not done within %v", limit))
	defer cancel()

	killed := false
	kill := func() {
		if killed {
			return
		}
		killed = true
		end, err := killServer(r.process)
		note(&k.Problem, err)
		k.Signal, k.PortClosed = end.Signal, end.PortClosed
		// This look is the one that counts, and a later one may find no fault.
		if err == nil && !end.PortClosed {
			note(&k.Problem, notClosed(r.process.Port, end.Open))
		}
	}
	// Of a server with a log of its steps: before the question, and after its
	// death, below.
	before, stepsErr := r.stepsNow()
	note(&k.Problem, stepsErr)
	counted := 0 // the server's last count, the final event's included
	err := r.client.Stream(ctx, s.plan.Questions[k.Question-1], s.plan.Length, func(e client.Event) {
		heard(k, e)
		counted = e.Count
		if len(k.Received) >= k.Cut {
			kill()
		}
	})
	// How the stream ends says nothing after our kill. Before it, it does.
	if !killed {
		if err == nil {
			err = errors.New("its final event had arrived")
		}
		note(&k.Problem, fmt.Errorf("the stream ended with %d tokens, before the cut of %d and before the kill: %w",
			len(k.Received), k.Cut, r.why(ctx, err)))
		if counted > len(k.Received) {
			note(&k.Problem, fmt.Errorf("the server counted %d: tokens were lost, replace this question", counted))
		}
		if ctx.Err() != nil {
			giveUp = gaveUpAfter(k, "the stream took its whole time limit")
		}
	}
	kill()
	after, stepsErr := r.stepsNow()
	note(&k.Problem, stepsErr)
	// Both or neither: half of it would read as a log with nothing in it.
	if before != nil && after != nil {
		k.First = &record.FirstHalf{Before: *before, After: *after}
	}
	return giveUp
}

// heard writes down one event. Every token that came with it arrived. Counts has
// one entry for each event before the final one: the final event ends the whole
// answer, whether or not it holds a token, and a kill after it does not count.
func heard(k *record.Kill, e client.Event) {
	k.Received = append(k.Received, e.Tokens...)
	// The lines' own mark, not k.Start: the judge holds one against the other.
	k.Scores, k.Marked = append(k.Scores, e.Scores...), e.Start
	k.Cached = max(k.Cached, e.Cached)
	if e.Final {
		k.Final = true
		return
	}
	k.Counts = append(k.Counts, e.Count)
}

// secondHalf asks r, a new server, for the rest: the question and the tokens up
// to the cut. What arrived after the cut is not sent, or the kill and "finished
// by a new request" would ask different questions.
func (s *session) secondHalf(ctx context.Context, r *running, k *record.Kill) (giveUp error) {
	send := slices.Concat(s.plan.Questions[k.Question-1], k.Received[:k.Cut])
	ask := question{number: k.Question, send: send, length: s.plan.Length - k.Cut}
	began := time.Now()
	run := r.measure(ctx, record.Run{}, []question{ask}, 1, s.plan.AnswerLimit)
	k.Before, k.After = run.Before, run.After
	if len(run.Answers) == 1 {
		k.Rest = run.Answers[0]
	}
	if run.Problem != "" {
		note(&k.Problem, errors.New(run.Problem))
	}
	switch {
	case r.failed != nil:
		return gaveUpAfter(k, "a new server did not come up")
	case run.Problem != "" && time.Since(began) >= s.plan.AnswerLimit:
		return gaveUpAfter(k, "the second half took a whole time limit")
	}
	return nil
}

func gaveUpAfter(k *record.Kill, why string) error {
	return fmt.Errorf("after question %d at cut %d %s", k.Question, k.Cut, why)
}
