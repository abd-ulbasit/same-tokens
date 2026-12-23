package judge

import (
	"fmt"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The honest record: 3 questions of 2, 5 and 9 tokens, answers of 8, cuts at 2,
// 4 and 6. Every run and every kill has a server of its own, and every counter
// starts above 0, so that a rule that forgets to subtract is noticed.
const (
	length  = 8
	longest = 9
)

var cuts = []int{2, 4, 6}

func question(q int) []int {
	sent := make([]int, []int{2, 5, longest}[q-1])
	for i := range sent {
		sent[i] = 100*q + i
	}
	return sent
}

func answer(q int) []int {
	tokens := make([]int, length)
	for i := range tokens {
		tokens[i] = 1000*q + i
	}
	return tokens
}

func addServer(r *record.Record, start string, memory int) {
	r.Servers = append(r.Servers, record.Server{Start: start, Memory: memory, Limit: 512, Build: "build 1", Info: "info",
		Backend: "cpu", LargestStep: 512, SharedMemory: true, Streams: 1})
}

// counters are what a server that did exactly the work of these answers would
// report before and after, one call per token written.
func counters(start string, answers []record.Answer) (before, after record.Counters) {
	before = record.Counters{Start: start, Calls: 1000, Read: 1000, Cached: 1000, Written: 1000, Pushed: 1000, Lost: 1000}
	after = before
	for _, a := range answers {
		after.Read += int64(len(a.Sent))
		after.Written += int64(len(a.Tokens))
		after.Calls += int64(len(a.Tokens))
	}
	return before, after
}

func honestRun(r *record.Record, situation string, cut int) record.Run {
	start := fmt.Sprintf("s%d", len(r.Servers))
	addServer(r, start, 4096)
	run := record.Run{Situation: situation, Cut: cut}
	for q := 1; q <= 3; q++ {
		run.Answers = append(run.Answers, record.Answer{Question: q,
			Sent: slices.Concat(question(q), answer(q)[:cut]), Tokens: answer(q)[cut:]})
	}
	run.Before, run.After = counters(start, run.Answers)
	return run
}

func honestKill(r *record.Record, q, cut int) record.Kill {
	killed, second := fmt.Sprintf("k%d-%d", q, cut), fmt.Sprintf("r%d-%d", q, cut)
	addServer(r, killed, 4096)
	addServer(r, second, 4096)
	k := record.Kill{Question: q, Cut: cut, Start: killed, Received: answer(q)[:cut+1], Signal: 9, PortClosed: true,
		Rest: record.Answer{Question: q, Sent: slices.Concat(question(q), answer(q)[:cut]), Tokens: answer(q)[cut:]}}
	for i := range k.Received {
		k.Counts = append(k.Counts, i+1)
	}
	k.Before, k.After = counters(second, []record.Answer{k.Rest})
	return k
}

func honest() record.Record {
	r := record.Record{Head: record.Head{Format: 1, Questions: 3, Length: length}, Cuts: slices.Clone(cuts)}
	alone := honestRun(&r, record.Alone, 0)
	again := honestRun(&r, record.AloneAgain, 0)
	first, second := honestRun(&r, record.Together, 0), honestRun(&r, record.Together, 0)
	for _, run := range []*record.Run{&first, &second} {
		run.After.Calls = run.Before.Calls + 8 // three at a time
	}
	low := honestRun(&r, record.LowMemory, 0)
	low.After.Pushed += 2
	low.After.Lost += 30
	r.Runs = []record.Run{alone, again, first, second, low}
	for _, cut := range cuts {
		r.Runs = append(r.Runs, honestRun(&r, record.Finished, cut))
	}
	for _, cut := range cuts {
		for q := 1; q <= 3; q++ {
			r.Kills = append(r.Kills, honestKill(&r, q, cut))
		}
	}
	return r
}

// Where the runs are in the honest record.
const (
	iAlone = iota
	iAgain
	iFirst
	iSecond
	iLow
	iFinished2
	iFinished4
	iFinished6
)

// kill is the kill of question q at the second cut, 4.
func kill(r *record.Record, q int) *record.Kill { return &r.Kills[3+q-1] }

func label(row Row) string {
	switch {
	case row.Run > 0:
		return fmt.Sprintf("%s#%d", row.Name, row.Run)
	case row.Cut != 0:
		return fmt.Sprintf("%s@%d", row.Name, row.Cut)
	}
	return row.Name
}

// expected are the rows of the honest record, in the order of the table.
var expected = []string{"alone, again", "together#1", "together#2", "too little memory",
	"finished by a new request@2", "finished by a new request@4", "finished by a new request@6",
	"killed@2", "killed@4", "killed@6"}

func labels(rows []Row) []string {
	var all []string
	for _, row := range rows {
		all = append(all, label(row))
	}
	return all
}

// refusals are the refused rows and their codes.
func refusals(t *testing.T, rows []Row) map[string]Code {
	t.Helper()
	found := map[string]Code{}
	for _, row := range rows {
		if (row.Code == Counts) != (row.Refused == "") {
			t.Errorf("%s: code %q with words %q", label(row), row.Code, row.Refused)
		}
		if row.Code != Counts {
			found[label(row)] = row.Code
			if row.Changed != 0 || row.First != 0 || row.Last != 0 || row.PerStep != 0 || row.PerCall != 0 || row.Pushed != 0 {
				t.Errorf("%s: a refused row carries numbers: %+v", label(row), row)
			}
		}
	}
	return found
}
