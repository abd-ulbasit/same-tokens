package judge

// The first half of a kill of our engine. The engine dies before it can say its
// rows, so no sum covers what it did then. Instead the file must show that there
// was no kept block for it to find.

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// markOfKill holds the lines that arrived before the kill against the engine
// that was killed.
func markOfKill(_ base, k record.Kill, _ []int) *refusal {
	if k.Marked != k.Start {
		return refuse(OtherEngine, "the lines before the kill carry the start mark %q, the engine killed was %q", k.Marked, k.Start)
	}
	return nil
}

// stands lists every place of the file where a start mark stands: the runs, and
// by their place in the file the kills whose first half or second half carry it.
// The list of servers is left out: every engine is in it.
func stands(r record.Record, mark string) (runs []string, first, second []int) {
	for _, run := range r.Runs {
		answered := slices.ContainsFunc(run.Answers, func(a record.Answer) bool { return a.Start == mark })
		if answered || run.Before.Start == mark || run.After.Start == mark {
			runs = append(runs, run.Situation)
		}
	}
	for i, k := range r.Kills {
		if k.Start == mark || k.Marked == mark {
			first = append(first, i)
		}
		if k.Before.Start == mark || k.After.Start == mark || k.Rest.Start == mark {
			second = append(second, i)
		}
	}
	return runs, first, second
}

// nothingKept stands for the sum in the first half of a kill. The mark of the
// engine that is killed may stand in its own first half and, in the whole of it,
// in one second half before, whose request with its answer begins with another
// block. It may stand nowhere else. Requests that are not in the file are not
// seen.
func nothingKept(b base, k record.Kill, question []int) *refusal {
	runs, first, second := stands(b.record, k.Start)
	self := slices.IndexFunc(b.record.Kills, func(o record.Kill) bool { return o.Question == k.Question && o.Cut == k.Cut })
	switch {
	case len(runs) > 0:
		return refuse(Cached, "the engine that was killed had answered the run %q: it may have kept blocks of it", runs[0])
	case len(first) > 1:
		return refuse(Cached, "the start mark of the engine that was killed stands in %d first halves: it may have kept blocks of another",
			len(first))
	case len(second) == 0:
		return nil
	case len(second) > 1:
		return refuse(Cached, "the engine that was killed had answered %d second halves: it may have kept blocks of them", len(second))
	case second[0] >= self:
		return refuse(Cached, "the engine that was killed answered a second half that did not come before its kill")
	}
	before := b.record.Kills[second[0]]
	if before.Before.Start != k.Start || before.After.Start != k.Start || before.Rest.Start != k.Start {
		return refuse(Cached, "the second half of question %d carries the mark of the engine that was killed only in part",
			before.Question)
	}
	return b.nothingToFind(before, question, k.Received)
}

// nothingToFind says whether the one second half that the killed engine had
// answered can have left a block for this question and what arrived of it.
func (b base) nothingToFind(before record.Kill, question, received []int) *refusal {
	// It speaks for the killed engine only if it counts in its own row: then that
	// engine was new, did this work alone, and the file holds all of it.
	// The other rules of a kill are about the engine of its first half, not this one.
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
	if why != nil {
		return refuse(Cached, "the earlier second half, of question %d at cut %d, does not count, so it cannot show what the killed engine had kept: %s",
			before.Question, before.Cut, why.words)
	}
	kept, ok := firstBlock(before.Rest.Sent, before.Rest.Tokens)
	mine, ok2 := firstBlock(question, received)
	if ok && ok2 && kept == mine {
		return refuse(Cached, "the engine that was killed had answered a request that begins with the same %d tokens", blockSize)
	}
	return nil
}
