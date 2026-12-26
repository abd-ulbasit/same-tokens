package judge

// The first half of a kill of vLLM. A server that was killed gives no counters,
// but its log is still there. It is read before the question is sent and after
// the death, and must show one read of exactly that question.

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// logOfKill holds the two readings of the log against the question and against
// what arrived.
func logOfKill(b base, k record.Kill, question []int) *refusal {
	if k.First == nil {
		return refuse(LogDiffers, "the file has no sums of the log of the server that was killed: make the run again")
	}
	known, why := b.loggedBefore(k)
	if why != nil {
		return why
	}
	if k.First.Before != known {
		return refuse(LogDiffers, "before the question, the log of the server that was killed did not stand where the file's last request to it left it, or at nothing if there was none: something else was asked of it, or a reading is wrong: find out why in its log, then make the run again")
	}
	return oneReadInLog(*k.First, question, len(k.Received))
}

// loggedBefore is where the log of the killed server stood after the last
// request that the file says it answered: the second half of an earlier kill,
// which must count by itself, or nothing at all. It may stand nowhere else in
// the file.
func (b base) loggedBefore(k record.Kill) (record.Steps, *refusal) {
	runs, first, second := stands(b.record, k.Start)
	self := slices.IndexFunc(b.record.Kills, func(o record.Kill) bool { return o.Question == k.Question && o.Cut == k.Cut })
	if len(runs) == 0 && len(first) == 1 {
		if len(second) == 0 {
			return record.Steps{}, nil
		}
		if len(second) == 1 && second[0] < self {
			e := b.record.Kills[second[0]]
			if why := b.secondHalfRefused(e); why != nil {
				return record.Steps{}, refuse(LogDiffers, "the earlier second half, of question %d at cut %d, does not count, so it cannot show what the killed server's log held: %s",
					e.Question, e.Cut, why.words)
			}
			// Counting, it has one start mark before and after, and a log. The mark
			// could still stand in its answer alone.
			if e.Before.Start == k.Start {
				return *e.After.Steps, nil
			}
		}
	}
	return record.Steps{}, refuse(LogDiffers, "the server that was killed stands elsewhere in the file: what its log held before the question is not known: make the run again")
}

// oneReadInLog wants between the two readings: one read, of exactly the question,
// one token from each later step, and a line for every token that arrived. vLLM
// writes the line before a token can leave.
func oneReadInLog(f record.FirstHalf, question []int, arrived int) *refusal {
	if fell(f.Before, f.After) || f.Before.Odd != 0 || f.After.Odd != 0 {
		return refuse(LogDiffers, "a sum of the log of the killed server fell or is below 0, or it has an odd line: find out why in its log, then make the run again")
	}
	lines, reads := f.After.Lines-f.Before.Lines, f.After.Reads-f.Before.Reads
	context, next := f.After.Context-f.Before.Context, f.After.Next-f.Before.Next
	switch {
	case reads != 1:
		return refuse(LogDiffers, "the killed server's log has %d reads, we sent 1 question: find out why in its log, then make the run again", reads)
	case context < int64(len(question)):
		return refuse(Cached, "the killed server's log has only %d context tokens for a question of %d: a cache gave the others, or a line is wrong: find out why in its log, then make the run again", context, len(question))
	case context > int64(len(question)):
		return refuse(Uncounted, "the killed server's log has %d context tokens for a question of %d: find out why in its log, then make the run again", context, len(question))
	case next != lines-1:
		return refuse(LogDiffers, "the killed server's log has %d steps and %d tokens from later steps, not one for each step but the first: find out why in its log, then make the run again", lines, next)
	case lines < int64(arrived):
		return refuse(LogDiffers, "%d tokens arrived, the killed server's log has only %d steps: find out why in its log, then make the run again", arrived, lines)
	}
	return nil
}
