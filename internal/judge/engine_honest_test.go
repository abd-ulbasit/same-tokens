package judge

// An honest record of our engine, by hand. 3 questions of 16, 40 and 20 tokens,
// answers of 8, cuts at 2, 4 and 6. Nothing is found again, so a run calculates
// read + written - answers rows: 76 + 24 - 3 = 97 for the whole questions.
//
// Every new token has a fingerprint that depends on the question and the place
// alone, so the same answer has the same scores everywhere.
//
// Every run has a new engine. The kills go as the tool makes them: an engine
// answers one second half and is then the next one killed.

import (
	"fmt"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// sizes are how long the three questions are: one ends on a block's border.
var sizes = []int{16, 40, 20}

func tokens(from, n int) []int {
	all := make([]int, n)
	for i := range all {
		all[i] = from + i
	}
	return all
}

// asked are the questions and the answers of one engine record.
type asked struct{ questions, answers [][]int }

func usual() asked {
	var a asked
	for q, size := range sizes {
		a.questions = append(a.questions, tokens(100*(q+1), size))
		a.answers = append(a.answers, tokens(1000*(q+1), length))
	}
	return a
}

// engineCounters are what a new engine reports around exactly the work of these
// answers, one step per token written. Before it, it has counted nothing.
func engineCounters(start string, answers []record.Answer) (before, after record.Counters) {
	before = record.Counters{Start: start, Counted: &record.Counted{}}
	after = before
	counted := record.Counted{Asked: int64(len(answers))}
	for _, a := range answers {
		after.Calls += int64(len(a.Tokens))
		after.Read += int64(len(a.Sent))
		after.Written += int64(len(a.Tokens))
		counted.Rows += int64(len(a.Sent) + len(a.Tokens) - 1)
	}
	after.Counted = &counted
	return before, after
}

func addEngine(r *record.Record, start string, memory int) {
	r.Servers = append(r.Servers, record.Server{Start: start, Memory: memory, Build: "program=x system=y", Info: "conditions program=x system=y"})
}

// answered is the answer to one question from after its first cut tokens.
func (a asked) answered(q, cut int, start string) record.Answer {
	return record.Answer{Question: q, Sent: slices.Concat(a.questions[q-1], a.answers[q-1][:cut]),
		Tokens: slices.Clone(a.answers[q-1][cut:]), Scores: prints(q, 0)[cut:], Start: start}
}

func (a asked) run(r *record.Record, situation string, cut int) record.Run {
	start := fmt.Sprintf("s%d", len(r.Servers))
	addEngine(r, start, 256)
	run := record.Run{Situation: situation, Cut: cut}
	for q := 1; q <= len(a.questions); q++ {
		run.Answers = append(run.Answers, a.answered(q, cut, start))
	}
	run.Before, run.After = engineCounters(start, run.Answers)
	return run
}

// kills adds them in the tool's order. Engine e0 is killed first; e1 answers its
// second half and is killed next, and so on.
func (a asked) kills(r *record.Record) {
	n := 0
	addEngine(r, "e0", 256)
	for _, cut := range cuts {
		for q := 1; q <= len(a.questions); q++ {
			killed, second := fmt.Sprintf("e%d", n), fmt.Sprintf("e%d", n+1)
			n++
			addEngine(r, second, 256)
			k := record.Kill{Question: q, Cut: cut, Start: killed, Marked: killed, Signal: 9, PortClosed: true,
				Received: slices.Clone(a.answers[q-1][:cut+1]), Scores: prints(q, 0)[:cut+1], Rest: a.answered(q, cut, second)}
			for i := range k.Received {
				k.Counts = append(k.Counts, i+1)
			}
			k.Before, k.After = engineCounters(second, []record.Answer{k.Rest})
			r.Kills = append(r.Kills, k)
		}
	}
}

func (a asked) record() record.Record {
	r := record.Record{Head: record.Head{Format: 1, Questions: len(a.questions), Length: length, Speaks: "engine",
		Unsaid: []string{"Cached", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"}}, Cuts: slices.Clone(cuts)}
	alone := a.run(&r, record.Alone, 0)
	again := a.run(&r, record.AloneAgain, 0)
	first, second := a.run(&r, record.Together, 0), a.run(&r, record.Together, 0)
	for _, run := range []*record.Run{&first, &second} {
		run.After.Calls = run.Before.Calls + 10 // 24 tokens in 10 steps
	}
	low := a.run(&r, record.LowMemory, 0)
	low.After.Pushed += 2
	low.After.Counted.Rows += 90 // more than 2 push-outs of the longest question, 40
	r.Runs = []record.Run{alone, again, first, second, low}
	for _, cut := range cuts {
		r.Runs = append(r.Runs, a.run(&r, record.Finished, cut))
	}
	a.kills(&r)
	return r
}

func engineHonest() record.Record { return usual().record() }
