package judge

// Which rules hold for which kind of server, in one place. What a server does
// not say cannot be judged by its number, so each kind has its own rules, and a
// kind that is not here has none: no row of it counts.

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// kind is what the judge knows about one sort of server. The lists are in the
// order in which they are asked: the first rule that fails gives the code.
type kind struct {
	unsaid []string // what Head.Unsaid must be, word for word
	prints bool     // every new token has a fingerprint of its scores; else none has
	every  []rule   // of every run
	// exact are asked once nobody may have been pushed out: of every run but
	// "too little memory".
	exact    []rule
	together []rule // of "together", after exact
	// low are the rules of "too little memory", given the longest question. A
	// kind with no way to tell the tokens lost has none, and cannot count there.
	low   func(int) []rule
	first []killRule // of the first half of a kill, after those of every kind
}

// kinds are llama.cpp, under the empty name, our engine and vLLM. The names are
// those of record.Head.Speaks.
var kinds = map[string]kind{
	"": {
		every:    everyRun(),
		together: []rule{noSettings, notTogether},
		low:      func(longest int) []rule { return []rule{notPushedOut, pushedTooEarly(longest)} },
	},
	"engine": {
		unsaid: []string{"Cached", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"},
		prints: true,
		// For llama.cpp's "cached" stand counted and newEngine here, and the sum
		// in exact; for its "drafts" stands saidNothing.
		every: []rule{stopped, missing, wrongLength, restarted, ownRun, saidNothing, counted, newEngine, fingerprinted,
			noServer, saysItsPath, ownMarks, otherTraffic, askedOnce},
		exact:    []rule{rowsAddUp},
		together: []rule{twoPerStep},
		low:      func(longest int) []rule { return []rule{notPushedOut, ownBlocksOnly, againTooFew(longest)} },
		first:    []killRule{markOfKill, scoresOfKill, nothingKept},
	},
	"vllm": {
		unsaid: []string{"CachedEach", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"},
		// For llama.cpp's "cached" and "drafts" stand cacheCounted here, and what
		// the log says after noServer.
		every: []rule{stopped, missing, wrongLength, restarted, belowZero, ownRun, unsaidEmpty, everyStepLogged, cacheCounted,
			noServer, vllmSettings, noPrefixCache, noGuessing, otherTraffic, everyReadExplained, everyTokenPlaced},
		exact:    []rule{everyContextTokenOnce},
		together: []rule{twoPerStep},
		// The one entry that names rules for the tokens lost, taken from the log.
		low:   func(longest int) []rule { return []rule{notPushedOut, lostInLog(longest)} },
		first: []killRule{logOfKill},
	},
}

// kindOf finds the rules for a file, and refuses a file whose list of what was
// not said is not the one of its kind: a number would be read that means
// nothing, or one would be passed over that the rules need.
func kindOf(h record.Head) (kind, *refusal) {
	k, known := kinds[h.Speaks]
	if !known {
		return kind{}, refuse(NotSaid, "the judge has no rules for a server that speaks %q", h.Speaks)
	}
	if !slices.Equal(h.Unsaid, k.unsaid) {
		return kind{}, refuse(NotSaid, "the file says that a server that speaks %q does not say %q, it must be %q",
			h.Speaks, h.Unsaid, k.unsaid)
	}
	return k, nil
}

// all are the rules of every run of this kind, and then those given.
func (b base) all(after ...rule) []rule { return slices.Concat(b.kind.every, after) }

// oneAtATime are the rules of a run whose questions went one at a time.
func (b base) oneAtATime(before ...rule) []rule {
	return slices.Concat(b.kind.every, before, []rule{notAlone, pushedOut}, b.kind.exact)
}
