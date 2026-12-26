package judge

import (
	"fmt"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// killRule is a rule of the first half of a kill that only one kind of server
// has. question is what was sent for it.
type killRule func(b base, k record.Kill, question []int) *refusal

// killSignal is the signal that cannot be caught, so the server had no say.
const killSignal = 9

// killed judges the kills at one cut: every question, every rule. The refusal
// names the first question that fails.
func (b base) killed(row Row) (Row, *refusal) {
	var answers []record.Answer
	for _, a := range b.alone {
		k, why := b.oneKill(a.Question, row.Cut)
		if why == nil {
			why = b.judgeKill(k, a.Sent)
		}
		if why != nil {
			why.words = fmt.Sprintf("question %d: %s", a.Question, why.words)
			return row, why
		}
		// Compared as its tokens are: what arrived up to the cut, then the rest.
		whole := k.Rest
		whole.Scores = slices.Concat(k.Scores[:min(row.Cut, len(k.Scores))], k.Rest.Scores)
		answers = append(answers, whole)
	}
	why := b.compare(&row, answers, 0)
	return row, why
}

func (b base) oneKill(question, cut int) (record.Kill, *refusal) {
	var found []record.Kill
	for _, k := range b.record.Kills {
		if k.Question == question && k.Cut == cut {
			found = append(found, k)
		}
	}
	if len(found) != 1 {
		return record.Kill{}, refuse(Missing, "%d kills at this cut, want 1: make the run again", len(found))
	}
	return found[0], nil
}

// judgeKill asks first whether the kill was one, then whether what arrived can be
// used, then holds the second half to the rules of a run.
func (b base) judgeKill(k record.Kill, question []int) *refusal {
	for _, rule := range []func(record.Kill) *refusal{
		stoppedBeforeAnyToken, notKilled, stillAnswers, stoppedKill, cachedKill, b.killedTooLate, lostToken, firstPartShort,
		// In this order: a mark that two servers share is also not known to be
		// either of them, and "another start mark is needed" is what helps.
		b.sameStart, b.killedServer,
	} {
		if why := rule(k); why != nil {
			return why
		}
	}
	for _, rule := range b.kind.first {
		if why := rule(b, k, question); why != nil {
			return why
		}
	}
	return b.secondHalf(k, question)
}

// secondHalf holds what the new server answered to the rules of a run, one of
// one answer. question is what was sent for the kill, and at least the cut of
// it must have arrived.
func (b base) secondHalf(k record.Kill, question []int) *refusal {
	// What arrived after the cut is not sent: the control did not send it either.
	want := []record.Answer{{Question: k.Question, Sent: slices.Concat(question, k.Received[:k.Cut])}}
	rest := record.Run{Before: k.Before, After: k.After, Answers: []record.Answer{k.Rest}}
	return firstRefusal(b.hold(rest, want, k.Cut), b.oneAtATime()...)
}

// secondHalfRefused says why the second half of a kill does not count by itself,
// or nil. A later kill of the server that answered it rests on it, and what was
// refused vouches for nothing. The other rules of a kill are about the server of
// its first half, not this one.
func (b base) secondHalfRefused(before record.Kill) *refusal {
	why := stoppedKill(before)
	if why == nil {
		why = firstPartShort(before)
	}
	if why == nil {
		why = b.secondHalf(before, b.alone[before.Question-1].Sent)
	}
	if why == nil {
		why = differences(&Row{}, b.alone[before.Question-1:before.Question], []record.Answer{before.Rest})
	}
	return why
}

// stoppedBeforeAnyToken comes before the rules about the kill: a server that
// never answered was not killed, and the problem says why.
func stoppedBeforeAnyToken(k record.Kill) *refusal {
	if len(k.Received) == 0 {
		return stoppedKill(k)
	}
	return nil
}

// stoppedKill comes after notKilled and stillAnswers: either of them can be the
// cause of the problem that was then written down.
func stoppedKill(k record.Kill) *refusal {
	return stopped(subject{run: record.Run{Problem: k.Problem}})
}

// notKilled says how the server ended: server.Kill gives the signal, -1 when no
// signal ended the program, and 0 is left when Kill never ran.
func notKilled(k record.Kill) *refusal {
	if k.Signal == killSignal {
		return nil
	}
	how := fmt.Sprintf("signal %d ended the server, not our kill", k.Signal)
	switch k.Signal {
	case -1:
		how = "the server ended by itself, no signal ended it"
	case 0:
		how = "the server was never killed, Kill did not run"
	}
	if k.Problem != "" {
		return refuse(NotKilled, "%s: see its log. The run noted: %s", how, k.Problem)
	}
	return refuse(NotKilled, "%s: see its log", how)
}

// stillAnswers refuses also when nothing was seen to answer, for example because
// no look was possible. Only the run knows which it was, so its note is passed on.
func stillAnswers(k record.Kill) *refusal {
	if k.PortClosed {
		return nil
	}
	const what = "the port was not seen to close after the kill: something may still be serving there"
	if k.Problem != "" {
		return refuse(StillAnswers, "%s. The run noted: %s", what, k.Problem)
	}
	return refuse(StillAnswers, "%s", what)
}

func cachedKill(k record.Kill) *refusal {
	if k.Cached != 0 {
		return refuse(Cached, "the server took %d tokens from its cache: turn the prompt cache off", k.Cached)
	}
	return nil
}

// killedTooLate first looks for a lost token: with an incomplete character the
// answer ends before enough has arrived, and "replace this question" is what
// helps then.
func (b base) killedTooLate(k record.Kill) *refusal {
	if n := len(k.Counts); n > 0 && k.Counts[n-1] > len(k.Received) {
		return lostToken(k)
	}
	if k.Final || len(k.Received) >= b.record.Length {
		return refuse(KilledTooLate, "the answer had finished before the kill")
	}
	return nil
}

// lostToken holds our count against the server's, event by event. Each event
// carries one token, so event i has count i.
func lostToken(k record.Kill) *refusal {
	lost := len(k.Counts) != len(k.Received)
	for i, count := range k.Counts {
		lost = lost || count != i+1
	}
	if lost {
		return refuse(LostToken, "%d tokens arrived in %d events that do not count 1, 2, 3: replace this question", len(k.Received), len(k.Counts))
	}
	return nil
}

func firstPartShort(k record.Kill) *refusal {
	if len(k.Received) < k.Cut {
		return refuse(Missing, "%d tokens arrived before the kill, the cut needs %d: make the run again", len(k.Received), k.Cut)
	}
	return nil
}

func (b base) killedServer(k record.Kill) *refusal {
	s := subject{alone: b.server}
	s.server, s.known = findServer(b.record, k.Start)
	return noServer(s)
}

// sameStart wants a server to be killed only once, and the second half answered
// by one that had not been killed: not for this question, not for an earlier one
// at this cut, and not anywhere earlier in the file.
func (b base) sameStart(k record.Kill) *refusal {
	killed, before := 0, true
	for _, other := range b.record.Kills {
		if other.Start == k.Start {
			killed++
		}
		before = before && !(other.Question == k.Question && other.Cut == k.Cut)
		if other.Start == k.Before.Start && (before || other.Cut == k.Cut && other.Question <= k.Question) {
			return refuse(SameStart, "the second half was answered by the server of start mark %s, killed for question %d at cut %d: that server was not ended",
				other.Start, other.Question, other.Cut)
		}
	}
	if killed > 1 {
		return refuse(SameStart, "the server of start mark %s is listed as killed twice", k.Start)
	}
	return nil
}
