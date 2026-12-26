package judge

// The rules of vLLM. It has a counter for almost all that the judge asks, but
// none for the tokens that a push-out lost. Its log has them: a line for each
// step says how many requests the step read, how many context tokens it
// calculated, and how many requests it gave their next token. So the lines are
// added up, and each sum is held against counters that are made elsewhere. Both
// are still two pages of one program, not two witnesses.
//
// "lost" is the one number that only limits hold: after a push-out no counter
// says how many context tokens there had to be. The row counts with any number
// of tokens lost above (longest question * push-outs) and up to ((longest
// question + length) * push-outs). So a wrong line can make "too little memory"
// count although nobody had begun an answer. It still cannot change how many
// answers differ, and it decides nothing in another row.
//
// Every sum here is of numbers from a file, which may be anything. So each is
// first held to be 0 or more and not fallen, and none is added to another.

import (
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// belowZero comes right after restarted, which holds each counter after a run to
// be no less than before it. So no difference of two can wrap around.
func belowZero(s subject) *refusal {
	c := s.run.Before
	if min(c.Calls, c.Read, c.Cached, c.Written, c.Pushed, c.Lost, c.Drafts) < 0 {
		return refuse(Restarted, "a counter is below 0 before the run")
	}
	return nil
}

// unsaidEmpty refuses a number where vLLM says none. It has a counter of the
// tokens taken from its cache, so only the count of each answer is unsaid.
func unsaidEmpty(s subject) *refusal {
	a, b := s.run.After, s.run.Before
	said := a.Lost != 0 || b.Lost != 0 || a.Drafts != 0 || b.Drafts != 0 ||
		s.server.LargestStep != 0 || s.server.SharedMemory || s.server.Streams != 0
	for _, answer := range s.run.Answers {
		said = said || answer.Cached != 0
	}
	if said {
		return refuse(NotSaid, "the file holds a number that this server does not say")
	}
	return nil
}

// fell says that a sum of the log is below 0 before, or less after than before.
func fell(before, after record.Steps) bool {
	return min(before.Lines, before.Reads, before.Context, before.Next) < 0 || after.Lines < before.Lines ||
		after.Reads < before.Reads || after.Context < before.Context || after.Next < before.Next
}

// everyStepLogged wants, since the server started and at both readings, one line
// for each step it counted and none of another shape.
func everyStepLogged(s subject) *refusal {
	for _, c := range []record.Counters{s.run.Before, s.run.After} {
		if c.Steps == nil {
			return refuse(LogDiffers, "the file has no sums of the server's log: make the run again")
		}
		if c.Steps.Lines != c.Calls || c.Steps.Odd != 0 {
			return refuse(LogDiffers, "%d steps counted, the log has %d lines for them and %d of them odd: a line is missing, doubled, cut off, of another shape or of another server: find out why in the server's log, then make the run again",
				c.Calls, c.Steps.Lines, c.Steps.Odd)
		}
	}
	if fell(*s.run.Before.Steps, *s.run.After.Steps) {
		return refuse(LogDiffers, "a sum of the server's log fell or is below 0: find out why in the server's log, then make the run again")
	}
	return nil
}

// cacheCounted wants both counters of the cache at 0: a cache that is off is
// never asked.
func cacheCounted(s subject) *refusal {
	if s.run.Before.Cached != 0 || s.run.After.Cached != 0 {
		return refuse(Cached, "the server's counters of its prefix cache are not 0: turn the prefix cache off")
	}
	return nil
}

// said is the value of a word in the settings, when it is there exactly once and
// not empty.
func said(info, word string) (string, bool) {
	var values []string
	for _, field := range strings.Fields(info) {
		if value, found := strings.CutPrefix(field, word+"="); found {
			values = append(values, value)
		}
	}
	if len(values) != 1 || values[0] == "" {
		return "", false
	}
	return values[0], true
}

// vllmSettings wants every word the judge reads or shows, and the two that make
// the rows what they are called: the steps the command allows, and no step
// planned before the one before it is done.
func vllmSettings(s subject) *refusal {
	if s.features == "" {
		return refuse(NoSettings, "the file does not name the processor's features: make the run on Linux on amd64, on a processor with avx2 or newer")
	}
	if s.server.Build == "" {
		return refuse(NoSettings, "the file does not say the server's build: make the run again")
	}
	for _, word := range []string{"dtype", "max_seq_len", "seed", "enable_prefix_caching", "speculative_config",
		"max_num_batched_tokens", "async_scheduling"} {
		if _, ok := said(s.server.Info, word); !ok {
			return refuse(NoSettings, "the server's log does not say %s exactly once: start vLLM 0.36.0 with the flags of the command, --max-num-batched-tokens 2048 and --no-async-scheduling among them", word)
		}
	}
	step, _ := said(s.server.Info, "max_num_batched_tokens")
	ahead, _ := said(s.server.Info, "async_scheduling")
	if step != "2048" || ahead != "False" {
		return refuse(NoSettings, "the server says max_num_batched_tokens=%s and async_scheduling=%s: start it with --max-num-batched-tokens 2048 and --no-async-scheduling", step, ahead)
	}
	return nil
}

// noPrefixCache reads the log, because the counters cannot show it alone: after
// a push-out vLLM books a request's cache nowhere.
func noPrefixCache(s subject) *refusal {
	if value, _ := said(s.server.Info, "enable_prefix_caching"); value != "False" {
		return refuse(Cached, "the log does not say that the prefix cache is off: start vLLM with --no-enable-prefix-caching")
	}
	return nil
}

func noGuessing(s subject) *refusal {
	if value, _ := said(s.server.Info, "speculative_config"); value != "None" {
		return refuse(Drafts, "the server guessed ahead: turn speculative decoding off")
	}
	return nil
}

// everyReadExplained wants one read for each question, and one more for each
// push-out.
func everyReadExplained(s subject) *refusal {
	reads := s.run.After.Steps.Reads - s.run.Before.Steps.Reads
	pushed := s.run.After.Pushed - s.run.Before.Pushed
	if reads-int64(len(s.want)) != pushed {
		return refuse(LogDiffers, "the log has %d reads for %d questions and %d push-outs, each of which gives one read: a line is wrong, or somebody else used the server: find out why in the server's log, then make the run again", reads, len(s.want), pushed)
	}
	return nil
}

// everyTokenPlaced wants every token written to come from a read, which gives
// one, or from a later step of its request.
func everyTokenPlaced(s subject) *refusal {
	reads := s.run.After.Steps.Reads - s.run.Before.Steps.Reads
	next := s.run.After.Steps.Next - s.run.Before.Steps.Next
	written := s.run.After.Written - s.run.Before.Written
	if written-reads != next {
		return refuse(LogDiffers, "%d tokens written, the log gives %d from reads and %d from later steps: it does not add up, find out why in the server's log, then make the run again", written, reads, next)
	}
	return nil
}

// extraContext is how many more context tokens the log has than the server read. Both
// are 0 or more, so this cannot wrap.
func extraContext(s subject) int64 {
	return s.run.After.Steps.Context - s.run.Before.Steps.Context - (s.run.After.Read - s.run.Before.Read)
}

// everyContextTokenOnce is for the runs where nobody may be pushed out.
func everyContextTokenOnce(s subject) *refusal {
	switch extra := extraContext(s); {
	case extra < 0:
		return refuse(Cached, "%d context tokens fewer than were read, although the log says that the prefix cache is off: another cache gave them, or a line is wrong: find out why in the server's log, then make the run again", -extra)
	case extra > 0:
		return refuse(Uncounted, "%d context tokens more than were read, although nobody was pushed out: find out why in the server's log, then make the run again", extra)
	}
	return nil
}

// lostInLog works out the tokens lost, which no counter has. A request that is
// read again calculates one token it had not calculated before, so one for each
// push-out is taken off. It holds them between two limits.
func lostInLog(longest int) rule {
	return func(s subject) *refusal {
		pushed := s.run.After.Pushed - s.run.Before.Pushed
		extra := extraContext(s)
		if extra < 0 {
			return everyContextTokenOnce(s)
		}
		lost := extra - pushed // both are 0 or more, so this cannot wrap
		// Then the log is wrong, and more memory would not help.
		if lost < 0 {
			return refuse(PushedTooEarly, "%d context tokens more than were read in %d push-outs, each of which reads at least one more: it does not add up, find out why in the server's log, then make the run again", extra, pushed)
		}
		if !moreEach(lost, pushed, longest) {
			return refuse(PushedTooEarly, "%d tokens lost in %d push-outs, the longest question has %d: nobody is sure to have begun its answer: raise -low-memory",
				lost, pushed, longest)
		}
		if moreEach(lost, pushed, longest+s.length) {
			return refuse(Uncounted, "%d tokens lost in %d push-outs: each can lose no more than a question of %d tokens and an answer of %d: it does not add up, find out why in the server's log, then make the run again",
				lost, pushed, longest, s.length)
		}
		return nil
	}
}
