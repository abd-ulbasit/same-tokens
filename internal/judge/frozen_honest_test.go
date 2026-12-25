package judge_test

// Honest files of llama.cpp for the frozen verdicts. They stand apart from the
// honest records of the other tests on purpose: those may be changed, these texts
// may not.

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

type shape struct {
	lengths []int // of the questions, at least 3 of them
	length  int   // of an answer
	cuts    []int // two
}

func randomShape(rng *rand.Rand) shape {
	s := shape{length: 8 + rng.IntN(5)}
	for range 3 + rng.IntN(2) {
		s.lengths = append(s.lengths, 2+rng.IntN(10))
	}
	s.cuts = []int{2, s.length - 2}
	return s
}

// Where the runs are.
const (
	atAlone = iota
	atAgain
	atFirst
	atSecond
	atLow
	atFinished // and the one after it
)

func (s shape) question(q int) []int {
	sent := make([]int, s.lengths[q-1])
	for i := range sent {
		sent[i] = 100*q + i
	}
	return sent
}

func (s shape) longest() int { return slices.Max(s.lengths) }

func (s shape) written() int64 { return int64(len(s.lengths) * s.length) }

// read is the number of tokens in all the questions.
func (s shape) read() (all int64) {
	for _, n := range s.lengths {
		all += int64(n)
	}
	return all
}

func (d *draw) answer(q int) []int {
	tokens := make([]int, d.length)
	for i := range tokens {
		tokens[i] = 1000*q + 40*i + d.rng.IntN(30)
	}
	return tokens
}

func server(start string) record.Server {
	return record.Server{Start: start, Memory: 4096, Limit: 512, Build: "build 1", Info: "info",
		Backend: "cpu", LargestStep: 512, SharedMemory: true, Streams: 1}
}

// counters are those of a server that did exactly the work of these answers, one
// call for each token written. Each starts from a number of its own, so that a
// rule that takes one counter for another is noticed.
func (d *draw) counters(start string, answers []record.Answer) (before, after record.Counters) {
	from := func(base int) int64 { return int64(base + d.rng.IntN(1000)) }
	before = record.Counters{Start: start, Calls: from(2000), Read: from(3000), Cached: from(4000),
		Written: from(5000), Pushed: from(6000), Lost: from(7000)}
	after = before
	for _, a := range answers {
		after.Read += int64(len(a.Sent))
		after.Written += int64(len(a.Tokens))
		after.Calls += int64(len(a.Tokens))
	}
	return before, after
}

func (d *draw) run(r *record.Record, answers [][]int, situation string, cut int) record.Run {
	start := fmt.Sprintf("s%d", len(r.Servers))
	r.Servers = append(r.Servers, server(start))
	run := record.Run{Situation: situation, Cut: cut, Seconds: 1}
	for i, tokens := range answers {
		run.Answers = append(run.Answers, record.Answer{Question: i + 1,
			Sent: slices.Concat(d.question(i+1), tokens[:cut]), Tokens: slices.Clone(tokens[cut:])})
	}
	run.Before, run.After = d.counters(start, run.Answers)
	return run
}

func (d *draw) kill(r *record.Record, tokens []int, q, cut int) record.Kill {
	killed, second := fmt.Sprintf("k%d-%d", q, cut), fmt.Sprintf("r%d-%d", q, cut)
	r.Servers = append(r.Servers, server(killed), server(second))
	k := record.Kill{Question: q, Cut: cut, Start: killed, Received: slices.Clone(tokens[:cut+1]), Signal: 9, PortClosed: true,
		Rest: record.Answer{Question: q, Sent: slices.Concat(d.question(q), tokens[:cut]), Tokens: slices.Clone(tokens[cut:])}}
	for i := range k.Received {
		k.Counts = append(k.Counts, i+1)
	}
	k.Before, k.After = d.counters(second, []record.Answer{k.Rest})
	return k
}

func (d *draw) head() record.Head {
	return record.Head{Format: 1, System: "a system", Processor: "a processor", Command: []string{"llama-server", "-kvu"},
		QuestionsSHA256: "aa", Questions: len(d.lengths), Length: d.length}
}

func (d *draw) honest() record.Record {
	r := record.Record{Head: d.head(), Cuts: slices.Clone(d.cuts)}
	var answers [][]int
	for q := range d.lengths {
		answers = append(answers, d.answer(q+1))
	}
	for _, name := range []string{record.Alone, record.AloneAgain, record.Together, record.Together, record.LowMemory} {
		r.Runs = append(r.Runs, d.run(&r, answers, name, 0))
	}
	for _, at := range []int{atFirst, atSecond} {
		r.Runs[at].After.Calls = r.Runs[at].Before.Calls + int64(d.length) // all at once
	}
	low := &r.Runs[atLow]
	low.After.Pushed += 2
	low.After.Lost += int64(2*d.longest() + 5)
	r.Servers[atLow].Memory = 512
	for _, cut := range d.cuts {
		r.Runs = append(r.Runs, d.run(&r, answers, record.Finished, cut))
	}
	for _, cut := range d.cuts {
		for q := range d.lengths {
			r.Kills = append(r.Kills, d.kill(&r, answers[q], q+1, cut))
		}
	}
	return r
}

// limits of the eight rounds: normal 1 1 normal normal 1 1 normal.
var frozenLimits = [8]int{512, 1, 1, 512, 512, 1, 1, 512}

// honestSpeed has four different ratios, the highest at most 1.4 times the lowest.
func (d *draw) honestSpeed() record.Speed {
	s := record.Speed{Head: d.head()}
	r := record.Record{}
	var answers [][]int
	for q := range d.lengths {
		answers = append(answers, d.answer(q+1))
	}
	ratios := []float64{2, 2.25, 2.5, 2.75}
	d.rng.Shuffle(4, func(i, j int) { ratios[i], ratios[j] = ratios[j], ratios[i] })
	for i, limit := range frozenLimits {
		run := d.run(&r, answers, record.Together, 0)
		r.Servers[i].Limit, r.Servers[i].LargestStep = limit, limit
		run.After.Calls = run.Before.Calls + int64(d.length)
		s.Rounds = append(s.Rounds, record.Round{Limit: limit, Run: run})
	}
	for pair := range 4 {
		normal, one := pairAt(pair)
		s.Rounds[normal].Run.Seconds = float64(4+d.rng.IntN(20)) / 4
		s.Rounds[one].Run.Seconds = s.Rounds[normal].Run.Seconds * ratios[pair]
	}
	s.Servers = r.Servers
	return s
}

// pairAt says which round of a pair is the normal one and which has one token a step.
func pairAt(pair int) (normal, one int) {
	normal, one = 2*pair, 2*pair+1
	if frozenLimits[normal] == 1 {
		normal, one = one, normal
	}
	return normal, one
}
