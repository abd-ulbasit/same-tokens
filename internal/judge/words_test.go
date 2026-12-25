package judge

import (
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// Each refusal is a sentence a person acts on, so each is pinned here, with its
// numbers and, for a kill, the first question at fault.
func TestWords(t *testing.T) {
	run := func(i int, spoil func(x *record.Run)) func(r *record.Record) {
		return func(r *record.Record) { spoil(&r.Runs[i]) }
	}
	killOf := func(q int, spoil func(k *record.Kill)) func(r *record.Record) {
		return func(r *record.Record) { spoil(kill(r, q)) }
	}
	for _, c := range []struct {
		row   string
		spoil func(r *record.Record)
		want  string
	}{
		{record.Alone, run(iAlone, func(x *record.Run) { x.After.Calls-- }),
			"23 calls for 24 tokens: something ran beside it"},
		{again, run(iAlone, func(x *record.Run) { x.After.Calls-- }),
			"nothing to compare with: alone: 23 calls for 24 tokens: something ran beside it"},
		{again, run(iAgain, func(x *record.Run) { x.Problem = "no answer in 10 minutes" }),
			"no row can be compared: alone, again: the run stopped early: no answer in 10 minutes"},
		{again, run(iAgain, func(x *record.Run) { x.Answers[1].Tokens = change(x.Answers[1].Tokens, 3) }),
			"no row can be compared: 1 of 3 answers changed when asked again with nobody else there, the first at position 3: no difference can be told from this"},
		{again, func(r *record.Record) { onServerOf(r, iAgain, iAlone, 0) },
			"no row can be compared: alone, again: the server is the one that answered alone: start a new one"},
		{first, run(iFirst, func(x *record.Run) { x.Answers = x.Answers[:2] }),
			"2 answers, not one for each question: make the run again"},
		{first, run(iFirst, func(x *record.Run) { x.Answers[1].Sent = nil }),
			"question 2: no answer to the tokens that had to be sent: make the run again"},
		{first, run(iFirst, func(x *record.Run) { x.Answers[1].Tokens = x.Answers[1].Tokens[:5] }),
			"question 2: 5 new tokens, want 8"},
		{finished, run(iFinished4, func(x *record.Run) { x.Answers[1].Tokens = x.Answers[1].Tokens[:3] }),
			"question 2: 3 new tokens, want 4"},
		{first, run(iFirst, func(x *record.Run) { x.After.Cached++ }),
			"the server took tokens from its cache: turn the prompt cache off"},
		{first, run(iFirst, func(x *record.Run) { x.After.Drafts = 1 }),
			"the server guessed ahead: turn speculative decoding off"},
		{first, run(iFirst, func(x *record.Run) { x.After.Start = "other" }),
			"the counters are not from one start of the server: it restarted or was replaced"},
		{first, run(iFirst, func(x *record.Run) { x.Before.Start, x.After.Start = "gone", "gone" }),
			"the server of this run is not in the list of servers: make the run again"},
		{first, func(r *record.Record) { server(r, iFirst).Build = "build 2" },
			"the build of this server differs from that of the one that answered alone"},
		{first, func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].SharedMemory = false
			}
		}, "the log must show the largest step, one shared memory and 1 stream: start llama.cpp with -kvu -lv 4"},
		{first, func(r *record.Record) { s := server(r, iFirst); s.Info = "x" },
			"the system info of this server differs from that of the one that answered alone"},
		{first, func(r *record.Record) { s := server(r, iFirst); s.Backend = "x" },
			"the CPU library of this server differs from that of the one that answered alone"},
		{first, func(r *record.Record) { s := server(r, iFirst); s.Limit = 7 },
			"the limit of this server differs from that of the one that answered alone"},
		{first, func(r *record.Record) { s := server(r, iFirst); s.LargestStep = 7 },
			"the largest step of this server differs from that of the one that answered alone"},
		{first, func(r *record.Record) { s := server(r, iFirst); s.SharedMemory = false },
			"the shared memory of this server differs from that of the one that answered alone"},
		{first, func(r *record.Record) { s := server(r, iFirst); s.Streams = 7 },
			"the number of streams of this server differs from that of the one that answered alone"},
		{first, run(iFirst, func(x *record.Run) { x.After.Read += 2 }),
			"the server counted 18 read and 24 written, we sent 16 and got 24: if more, somebody else used it; if fewer, it did not work on or count all of ours"},
		{first, run(iFirst, func(x *record.Run) { x.After.Written -= 4 }),
			"the server counted 16 read and 20 written, we sent 16 and got 24: if more, somebody else used it; if fewer, it did not work on or count all of ours"},
		{"together#2", func(r *record.Record) { r.Runs[iSecond] = r.Runs[iFirst] },
			`the counters overlap those of run 3 of the file, "together": this is not a run of its own, make the run again`},
		{first, run(iFirst, func(x *record.Run) { x.After.Calls = x.Before.Calls + 24 }),
			"24 tokens written in 24 calls with a largest step of 512: the requests were not served together"},
		{first, run(iFirst, func(x *record.Run) { x.After.Pushed++ }),
			"a request was pushed out although there should be room: give the server more memory"},
		{low, run(iLow, func(x *record.Run) { x.After.Pushed = x.Before.Pushed }),
			"nobody was pushed out: lower -low-memory"},
		{low, run(iLow, func(x *record.Run) { x.After.Lost -= 12 }),
			"18 tokens lost in 2 push-outs, the longest question has 9: nobody is sure to have begun its answer"},
		{finished, func(r *record.Record) { r.Runs = append(r.Runs, r.Runs[iFinished4]) },
			"2 runs of this situation in the file, want 1: make the run again"},
		{again, func(r *record.Record) { r.Runs = append(r.Runs, record.Run{Situation: "tired"}) },
			`the file is not that of one whole run: a run of "tired" at cut 0, which was not asked for: make the run again`},
		{again, func(r *record.Record) { r.Cuts = append(r.Cuts, 8) },
			"the file is not that of one whole run: the cuts must be listed once each, from 1 to 7, and there must be one: make the run again"},
		{killed, killOf(2, func(k *record.Kill) { k.Received = nil; k.Problem = "time limit" }),
			"question 2: the run stopped early: time limit"},
		{killed, func(r *record.Record) { kill(r, 2).Counts, kill(r, 3).Signal = nil, 15 },
			"question 2: 5 tokens arrived in 0 events that do not count 1, 2, 3: replace this question"},
		{killed, killOf(2, func(k *record.Kill) { k.Signal = 15 }),
			"question 2: signal 15 ended the server, not our kill: see its log"},
		{killed, killOf(2, func(k *record.Kill) { k.PortClosed = false }),
			"question 2: the port was not seen to close after the kill: something may still be serving there"},
		{killed, killOf(2, func(k *record.Kill) { k.PortClosed, k.Problem = false, "port 7 still answers" }),
			"question 2: the port was not seen to close after the kill: something may still be serving there. The run noted: port 7 still answers"},
		{killed, killOf(2, func(k *record.Kill) { k.Cached = 3 }),
			"question 2: the server took 3 tokens from its cache: turn the prompt cache off"},
		{killed, killOf(2, func(k *record.Kill) { k.Final = true }),
			"question 2: the answer had finished before the kill"},
		{killed, killOf(2, func(k *record.Kill) { arrived(k, 3) }),
			"question 2: 3 tokens arrived before the kill, the cut needs 4: make the run again"},
		{killed, killOf(2, func(k *record.Kill) { k.Before.Start, k.After.Start = k.Start, k.Start }),
			"question 2: the second half was answered by the server of start mark k2-4, killed for question 2 at cut 4: that server was not ended"},
		{killed, func(r *record.Record) { kill(r, 2).Start = kill(r, 1).Start },
			"question 1: the server of start mark k1-4 is listed as killed twice"},
		{killed, func(r *record.Record) { r.Kills = append(r.Kills, *kill(r, 2)) },
			"question 2: 2 kills at this cut, want 1: make the run again"},
		{killed, func(r *record.Record) { r.Kills = append(r.Kills, record.Kill{Question: 9, Cut: 4}) },
			"the file is not that of one whole run: a kill of question 9 at cut 4, which was not asked for: make the run again"},
	} {
		r := honest()
		c.spoil(&r)
		got := "(no such row)"
		for _, row := range Table(r) {
			if label(row) == c.row {
				got = row.Refused
			}
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.row, got, c.want)
		}
	}
}

// The gate and the tests use the codes, so their spelling is part of the judge.
// These two are for the price.
func TestCodesOfThePrice(t *testing.T) {
	if Rounds != "rounds" || TooNoisy != "too-noisy" {
		t.Errorf("codes %q and %q", Rounds, TooNoisy)
	}
}
