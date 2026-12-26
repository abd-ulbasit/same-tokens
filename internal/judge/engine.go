package judge

// The rules of our engine. It has no count of tokens taken from its cache, and
// it keeps what it calculated on purpose. So the rule against a cache is not a
// counter here: every run has a new engine, and the rows it calculated are held
// against the rows its questions need. Its counts of steps, rows and push-outs
// (Pushed) are taken on trust.

import (
	"fmt"
	"slices"
	"strings"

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

// counted wants both counts, 0 or more and not fallen: nothing is calculated
// with them before that, or a number far below 0 could wrap around to a good one.
func counted(s subject) *refusal {
	b, a := s.run.Before.Counted, s.run.After.Counted
	if b == nil || a == nil {
		return refuse(NotSaid, "the server did not say how many questions it took and rows it calculated")
	}
	if b.Asked < 0 || b.Rows < 0 || a.Asked < b.Asked || a.Rows < b.Rows {
		return refuse(Restarted, "the engine's counts fell or are below 0: %d questions and %d rows after %d and %d",
			a.Asked, a.Rows, b.Asked, b.Rows)
	}
	return nil
}

// unused says that an engine had done nothing when these counters were read.
func unused(c record.Counters) bool {
	n := c.Counted
	return n != nil && n.Asked == 0 && n.Rows == 0 && c.Calls == 0 && c.Read == 0 && c.Written == 0 && c.Pushed == 0
}

// newEngine refuses an engine that had worked before: it may have kept blocks
// that this run's questions then found. It comes after counted.
func newEngine(s subject) *refusal {
	if b := s.run.Before; !unused(b) {
		return refuse(Cached, "the engine had worked before this run, start a new one: questions %d, rows %d, steps %d, read %d, written %d, push-outs %d",
			b.Counted.Asked, b.Counted.Rows, b.Calls, b.Read, b.Written, b.Pushed)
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

// marks is the word the engine puts at the end of its conditions for each rule
// it can be told to break. These are all the values it knows.
var marks = map[string]string{"": "", "rule 1": fastMark, "rule 4": " broken=4"}

// saysWrong tells what is wrong with what an engine says of itself, or "". It
// says twice which rule it breaks: by name, and at the end of its conditions.
// So a file from which one of the two was taken is seen. One from which both
// were taken reads as the safe path: only the gate, which asks which path each
// table is of, can see that. The build is words that package own takes from the
// conditions, so each must stand there.
func saysWrong(s record.Server) string {
	build, conditions := strings.Fields(s.Build), strings.Fields(s.Info)
	if len(build) == 0 {
		return "the engine does not say its build"
	}
	for _, word := range build {
		if !slices.Contains(conditions, word) {
			return fmt.Sprintf("the build of the engine says %q, which is no word of its conditions %q", word, s.Info)
		}
	}
	mark, known := marks[s.Broken]
	if !known {
		return fmt.Sprintf("the engine says it breaks %q, which no engine knows", s.Broken)
	}
	if !strings.HasSuffix(s.Info, mark) || strings.Contains(strings.TrimSuffix(s.Info, mark), "broken=") {
		return fmt.Sprintf("the engine says it breaks %q and its conditions are %q, the two must say the same", s.Broken, s.Info)
	}
	return ""
}

// saysItsPath comes after noServer, which makes sure of an entry to read.
func saysItsPath(s subject) *refusal {
	if why := saysWrong(s.server); why != "" {
		return refuse(NoSettings, "%s", why)
	}
	return nil
}
