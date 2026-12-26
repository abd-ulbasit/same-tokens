package fake

// What the fake of vLLM can be told to lie about. honestVLLM gives what an
// honest one does at each place, and a lie changes one. Each lie is made so that
// one check of the design's table fails and the others hold, where that can be.
//
// Most lies that change one line of a run do it "once since the server was
// idle": every run of the tool begins on an idle server, so every run has it.
// Not log-lacks-a-line, log-has-a-line-twice and log-line-of-another-server:
// each happens once for each server, and only when two requests generate
// together, so runs "alone" never have them.

import (
	"maps"
	"slices"
)

type vllmHabits struct {
	choose func(r *vllmRequest) int
	// cached is how many tokens of a new question are not read.
	cached func(r *vllmRequest) int
	push   func(l *vllmLine) // counts a push-out
	write  func(l *vllmLine, s vllmStep)
	// started runs when the log of the start is written, before anybody asks.
	started func(l *vllmLine)
	most    int // requests that run at once at most
}

func honestVLLM() vllmHabits {
	return vllmHabits{
		choose:  func(r *vllmRequest) int { return next(r.known) },
		cached:  func(*vllmRequest) int { return 0 },
		push:    func(l *vllmLine) { l.counters.pushed++ },
		write:   func(l *vllmLine, s vllmStep) { l.writeSteps(s) },
		started: func(*vllmLine) {},
		most:    1 << 30,
	}
}

// VLLMLies gives the names a fake of vLLM can be started with.
func VLLMLies() []string { return slices.Sorted(maps.Keys(vllmLies)) }

var vllmLies = map[string]func(l *vllmLine){
	"none": func(*vllmLine) {},

	// Two steps have one line: its sums are whole, but it is one line short.
	"log-lacks-a-line": func(l *vllmLine) {
		var held *vllmStep
		lacked := false
		l.write = func(l *vllmLine, s vllmStep) {
			switch {
			case !lacked && s.generating > 1 && len(l.running) > 0:
				held, lacked = &s, true
				return
			case held != nil:
				s.reads, s.context = s.reads+held.reads, s.context+held.context
				s.generating, s.generated = s.generating+held.generating, s.generated+held.generated
				held = nil
			}
			l.writeSteps(s)
		}
	},
	// One step has two lines, which share its sums: one line too many.
	"log-has-a-line-twice": func(l *vllmLine) {
		once := false
		l.write = func(l *vllmLine, s vllmStep) {
			if once || s.generating < 2 {
				l.writeSteps(s)
				return
			}
			once = true
			second := s
			second.reads, second.context = 0, 0
			second.generating, second.generated = s.generating/2, s.generated/2
			s.generating, s.generated = s.generating-second.generating, s.generated-second.generated
			l.writeSteps(s, second)
		}
	},
	"log-line-of-another-server": func(l *vllmLine) {
		once := false
		l.write = func(l *vllmLine, s vllmStep) {
			l.writeSteps(s)
			if !once && s.generating > 1 {
				once = true
				l.writeSteps(vllmStep{engine: 1, generating: 1, generated: 1})
			}
		}
	},
	// The second read of a push-out is written as one more token of a request
	// that was running, so that the other sums stay.
	"hides-a-read": func(l *vllmLine) {
		l.write = func(l *vllmLine, s vllmStep) {
			if s.again && l.done["hidden"] == 0 {
				l.done["hidden"] = 1
				s.reads, s.generating, s.generated = s.reads-1, s.generating+1, s.generated+1
			}
			l.writeSteps(s)
		}
	},
	// The second push-out is not counted. One stays, so that the run still has
	// somebody pushed out.
	"pushes-in-secret": func(l *vllmLine) {
		l.push = func(l *vllmLine) {
			if l.done["pushes"]++; l.done["pushes"] != 2 {
				l.counters.pushed++
			}
		}
	},
	// With too little memory 50 more are within what push-outs can lose, and
	// pass; 5,000 more do not.
	"reads-more":     func(l *vllmLine) { readsMore(l, 50) },
	"reads-far-more": func(l *vllmLine) { readsMore(l, 5000) },
	// One question more before anybody asked. A server cannot see when its log
	// is read, so it cannot put one between the second half it answered and the
	// reading before the next kill. A server that answered no second half is
	// killed with an empty log before it, and this one's is not.
	"asked-before-the-kill": func(l *vllmLine) {
		l.started = func(l *vllmLine) {
			r := l.add([]int{1, 2, 3}, 4)
			for r.left() > 0 {
				l.step()
			}
		}
	},
	"uses-cache": func(l *vllmLine) {
		l.cached = func(r *vllmRequest) int { return min(4, len(r.question)-1) }
	},
	"plans-ahead": func(l *vllmLine) { l.settings.async = "" },
	"cache-on":    func(l *vllmLine) { l.settings.prefixCache = "True" },
	"drafts": func(l *vllmLine) {
		l.settings.speculative = "SpeculativeConfig(method='ngram', num_speculative_tokens=5)"
	},
	// --max-num-batched-tokens 1 --max-num-seqs 1: one request at a time.
	"one-token": func(l *vllmLine) { l.settings.maxBatched, l.settings.maxSeqs, l.most = 1, 1, 1 },
	// auto gives float32.
	"other-format": func(l *vllmLine) { l.settings.dtype = "torch.float32" },
}

func readsMore(l *vllmLine, more int) {
	l.write = func(l *vllmLine, s vllmStep) {
		if s.reads > 0 && l.done["more"] == 0 {
			l.done["more"] = 1
			s.context += more
		}
		l.writeSteps(s)
	}
}
