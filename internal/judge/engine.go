package judge

// The rules of our engine. It has no count of tokens taken from its cache, and
// it keeps what it calculated on purpose. So the rule against a cache is not a
// counter here: every run has a new engine, and the rows it calculated are held
// against the rows its questions need. Its counts of steps and rows are taken
// on trust.

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// blockSize is how many tokens the engine keeps as one. Another request finds
// a block only if it has the same tokens from the first to the block's last. A
// file cannot say the number; a test of package own pins it on the engine.
const blockSize = 16

// saidNothing refuses a number where the kind says that none is given: such a
// file was not written by the tool, and the number would be passed over.
func saidNothing(s subject) *refusal {
	a, b := s.run.After, s.run.Before
	said := a.Cached != 0 || b.Cached != 0 || a.Lost != 0 || b.Lost != 0 || a.Drafts != 0 || b.Drafts != 0 ||
		s.server.LargestStep != 0 || s.server.SharedMemory || s.server.Streams != 0
	for _, answer := range s.run.Answers {
		said = said || answer.Cached != 0
	}
	if said {
		return refuse(NotSaid, "the file holds a number that this server does not say")
	}
	return nil
}

func counted(s subject) *refusal {
	if s.run.Before.Counted == nil || s.run.After.Counted == nil {
		return refuse(NotSaid, "the server did not say how many questions it took and rows it calculated")
	}
	return nil
}

// newEngine refuses an engine that was asked before: it may have kept blocks
// that this run's questions then found.
func newEngine(s subject) *refusal {
	if before := s.run.Before.Counted; before.Asked != 0 || before.Rows != 0 {
		return refuse(Cached, "the engine had taken %d questions and calculated %d rows before this run: start a new one",
			before.Asked, before.Rows)
	}
	return nil
}

// ownMarks holds the mark in each answer's lines against the engine that was
// counted: another one's answer was not counted by these numbers.
func ownMarks(s subject) *refusal {
	for _, a := range s.run.Answers {
		if a.Start != s.run.Before.Start {
			return refuse(OtherEngine, "question %d: the answer carries the start mark %q, the counters are of %q",
				a.Question, a.Start, s.run.Before.Start)
		}
	}
	return nil
}

func askedOnce(s subject) *refusal {
	asked := s.run.After.Counted.Asked - s.run.Before.Counted.Asked
	if asked != int64(len(s.run.Answers)) {
		return refuse(OtherTraffic, "the engine took %d questions, we asked %d: somebody else used it", asked, len(s.run.Answers))
	}
	return nil
}

// rowsOver is how many rows the engine calculated beyond one for each token.
// The last token of an answer is never calculated: it is only chosen.
func rowsOver(s subject) int64 {
	over := s.run.After.Counted.Rows - s.run.Before.Counted.Rows
	for _, a := range s.run.Answers {
		over -= int64(len(a.Sent) + len(a.Tokens) - 1)
	}
	return over
}

// rowsAddUp is the sum: where nobody is pushed out, every token is calculated
// exactly once. A row fewer was taken from a kept block.
func rowsAddUp(s subject) *refusal {
	switch over := rowsOver(s); {
	case over < 0:
		return refuse(Cached, "%d rows fewer than the questions and answers need: the engine used blocks it had kept", -over)
	case over > 0:
		return refuse(Uncounted, "%d rows more than the questions and answers explain", over)
	}
	return nil
}

// firstBlock is what the engine keeps of the start of a request, or false when
// the request is shorter than a block and nothing can be found again.
func firstBlock(sent, answer []int) ([blockSize]int, bool) {
	all := slices.Concat(sent, answer)
	if len(all) < blockSize {
		return [blockSize]int{}, false
	}
	return [blockSize]int(all[:blockSize]), true
}

// ownBlocksOnly is for "too little memory", where a request that was pushed out
// finds blocks again and the sum cannot be exact. No two requests may begin
// with the same block; then what is found again is a request's own.
func ownBlocksOnly(s subject) *refusal {
	seen := map[[blockSize]int]int{}
	for _, a := range s.run.Answers {
		block, whole := firstBlock(a.Sent, a.Tokens)
		if !whole {
			continue
		}
		if other, found := seen[block]; found {
			return refuse(Cached, "questions %d and %d, with their answers, begin with the same %d tokens: one could find the other's blocks",
				other, a.Question, blockSize)
		}
		seen[block] = a.Question
	}
	return nil
}

// againTooFew takes the rows calculated more than once for the tokens lost,
// which the engine does not count. What a request found again of its own only
// makes the number smaller, so the limit is never passed by it.
func againTooFew(longest int) rule {
	return func(s subject) *refusal {
		again, pushed := rowsOver(s), s.run.After.Pushed-s.run.Before.Pushed
		if again < 0 {
			return refuse(Cached, "%d rows fewer than the questions and answers need: the engine used blocks it had kept", -again)
		}
		if !moreEach(again, pushed, longest) {
			return refuse(PushedTooEarly, "%d rows calculated again after %d push-outs, the longest question has %d: nobody is sure to have begun its answer",
				again, pushed, longest)
		}
		return nil
	}
}

// twoPerStep is the rule of "together" for a server that counts its steps: at
// least 2 tokens written per step. A request writes at most one token per step,
// so fewer steps than an answer has tokens cannot be.
func twoPerStep(s subject) *refusal {
	steps := s.run.After.Calls - s.run.Before.Calls
	written := s.run.After.Written - s.run.Before.Written
	// Divided, not doubled: 2 * steps could overflow.
	if steps < int64(s.length) || steps > written/2 {
		return refuse(NotTogether, "%d tokens written in %d steps: the requests were not served together", written, steps)
	}
	return nil
}

// markOfKill holds the lines that arrived before the kill against the engine
// that was killed.
func markOfKill(_ base, k record.Kill, _ []int) *refusal {
	if k.Marked != k.Start {
		return refuse(OtherEngine, "the lines before the kill carry the start mark %q, the engine killed was %q", k.Marked, k.Start)
	}
	return nil
}

// nothingKept stands for the sum in the first half of a kill: the engine dies
// before it can say its rows. So the file must show that there was no block to
// find. The engine answered no run, and at most one second half before, whose
// request with its answer begins with another block. Requests that are not in
// the file are not seen.
func nothingKept(b base, k record.Kill, question []int) *refusal {
	for _, run := range b.record.Runs {
		if run.Before.Start == k.Start || run.After.Start == k.Start {
			return refuse(Cached, "the engine that was killed had answered the run %q: it may have kept blocks of it", run.Situation)
		}
	}
	var earlier []record.Kill
	for _, other := range b.record.Kills {
		if other.Before.Start == k.Start {
			earlier = append(earlier, other)
		}
	}
	switch {
	case len(earlier) == 0:
		return nil
	case len(earlier) > 1:
		return refuse(Cached, "the engine that was killed had answered %d second halves: it may have kept blocks of them", len(earlier))
	}
	return b.nothingToFind(earlier[0], question, k.Received)
}

// nothingToFind says whether the one second half that the killed engine had
// answered can have left a block for this question and what arrived of it.
func (b base) nothingToFind(before record.Kill, question, received []int) *refusal {
	was, now := before.Before.Counted, before.After.Counted
	if was == nil || now == nil || was.Asked != 0 || was.Rows != 0 || now.Asked != 1 || before.After.Start != before.Before.Start {
		return refuse(Cached, "the engine that was killed was not new when it answered the second half of question %d, or took more than that",
			before.Question)
	}
	// Without the whole of that request we cannot know what was kept of it.
	sent := b.alone[before.Question-1].Sent
	whole := len(before.Received) >= before.Cut && len(before.Rest.Tokens) == b.record.Length-before.Cut &&
		slices.Equal(before.Rest.Sent, slices.Concat(sent, before.Received[:before.Cut]))
	if !whole {
		return refuse(Cached, "what the engine that was killed had answered for question %d is not in the file", before.Question)
	}
	kept, ok := firstBlock(before.Rest.Sent, before.Rest.Tokens)
	mine, ok2 := firstBlock(question, received)
	if ok && ok2 && kept == mine {
		return refuse(Cached, "the engine that was killed had answered a request that begins with the same %d tokens", blockSize)
	}
	return nil
}
