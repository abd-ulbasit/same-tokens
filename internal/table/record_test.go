package table

import (
	"fmt"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// small is a made-up results file: 3 questions, answers of 4 tokens, cuts at 1
// and 2. With a largest step of 512 some answers change and one kill loses a
// token. With 1 nothing changes and nobody is pushed out.
func small(step int) record.Record {
	r := record.Record{Head: head(step), Cuts: []int{1, 2}}
	r.Questions, r.Length, r.Servers = 3, 4, nil
	alone, again := smallRun(&r, step, record.Alone, 0), smallRun(&r, step, record.AloneAgain, 0)
	r.Runs = []record.Run{alone, again}
	for range 2 {
		run := smallRun(&r, step, record.Together, 0)
		run.After.Calls = run.Before.Calls + 4 // as many as an answer has tokens
		if step > 1 {
			run.Answers[0].Tokens = []int{10, 11, 99, 13}
		}
		r.Runs = append(r.Runs, run)
	}
	low := smallRun(&r, step, record.LowMemory, 0)
	if step > 1 {
		low.After.Pushed, low.After.Lost = 1, 7
	}
	r.Runs = append(r.Runs, low)
	for _, cut := range r.Cuts {
		r.Runs = append(r.Runs, smallRun(&r, step, record.Finished, cut))
		for q := 1; q <= 3; q++ {
			r.Kills = append(r.Kills, smallKill(&r, step, q, cut))
		}
	}
	if step > 1 {
		r.Kills[4].Counts = []int{1, 2, 4} // question 2, cut 2
	}
	return r
}

func smallAnswer(q, cut int) record.Answer {
	question := [][]int{{1, 2}, {3, 4, 5}, {6, 7}}[q-1]
	tokens := []int{10 * q, 10*q + 1, 10*q + 2, 10*q + 3}
	return record.Answer{Question: q, Sent: slices.Concat(question, tokens[:cut]), Tokens: tokens[cut:]}
}

// smallServer adds a server and gives its start mark.
func smallServer(r *record.Record, step int) string {
	s := head(step).Servers[0]
	s.Start, s.SharedMemory, s.Streams = fmt.Sprintf("s%d", len(r.Servers)), true, 1
	r.Servers = append(r.Servers, s)
	return s.Start
}

// counted is what a server that did only this work, one call for each token
// written, would report before and after.
func counted(start string, answers ...record.Answer) (before, after record.Counters) {
	before.Start, after.Start = start, start
	for _, a := range answers {
		after.Read += int64(len(a.Sent))
		after.Written += int64(len(a.Tokens))
		after.Calls += int64(len(a.Tokens))
	}
	return before, after
}

func smallRun(r *record.Record, step int, situation string, cut int) record.Run {
	run := record.Run{Situation: situation, Cut: cut, Answers: []record.Answer{
		smallAnswer(1, cut), smallAnswer(2, cut), smallAnswer(3, cut)}}
	run.Before, run.After = counted(smallServer(r, step), run.Answers...)
	return run
}

func smallKill(r *record.Record, step, q, cut int) record.Kill {
	whole, rest := smallAnswer(q, 0).Tokens, smallAnswer(q, cut)
	k := record.Kill{Question: q, Cut: cut, Start: smallServer(r, step), Received: whole[:cut+1],
		Counts: []int{1, 2, 3}[:cut+1], Signal: 9, PortClosed: true, Rest: rest}
	k.Before, k.After = counted(smallServer(r, step), rest)
	return k
}
