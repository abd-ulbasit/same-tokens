package judge

import (
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The sentences of our engine's rules, pinned as TestWords pins the others.
func TestEngineWords(t *testing.T) {
	run := func(i int, spoil func(x *record.Run)) func(r *record.Record) {
		return func(r *record.Record) { spoil(&r.Runs[i]) }
	}
	// Kill 3 is that of question 1 at cut 4; its engine answered kill 2 before.
	killOf := func(i int, spoil func(k *record.Kill)) func(r *record.Record) {
		return func(r *record.Record) { spoil(&r.Kills[i]) }
	}
	const q1 = "question 1: "
	for _, c := range []struct {
		row   string
		spoil func(r *record.Record)
		want  string
	}{
		{first, run(iFirst, func(x *record.Run) { x.After.Cached = 1 }),
			"the file holds a number that this server does not say"},
		{first, run(iFirst, func(x *record.Run) { x.After.Counted = nil }),
			"the server did not say how many questions it took and rows it calculated"},
		{first, run(iFirst, func(x *record.Run) { x.After.Counted.Asked, x.After.Counted.Rows = -1, -2 }),
			"the engine's counts fell or are below 0: -1 questions and -2 rows after 0 and 0"},
		{first, run(iFirst, func(x *record.Run) {
			x.Before.Counted.Asked, x.Before.Counted.Rows = 1, 2
			x.Before.Calls, x.Before.Read, x.Before.Written, x.Before.Pushed = 3, 4, 5, 6
			x.After.Calls, x.After.Read, x.After.Written, x.After.Pushed = 30, 80, 29, 6
		}), "the engine had worked before this run, start a new one: questions 1, rows 2, steps 3, read 4, written 5, push-outs 6"},
		{first, run(iFirst, func(x *record.Run) { x.Answers[1].Start = "e9" }),
			`question 2: the answer carries the start mark "e9", the counters are of "s2"`},
		{first, run(iFirst, func(x *record.Run) { x.After.Counted.Asked = 4 }),
			"the engine took 4 questions, we asked 3: somebody else used it"},
		{finished, run(iFinished4, func(x *record.Run) { x.After.Counted.Rows -= 2 }),
			"2 rows fewer than the questions and answers need: the engine used blocks it had kept"},
		{finished, run(iFinished4, func(x *record.Run) { x.After.Counted.Rows += 2 }),
			"2 rows more than the questions and answers explain"},
		{first, run(iFirst, func(x *record.Run) { x.After.Calls = 13 }),
			"24 tokens written in 13 steps: the requests were not served together"},
		{low, run(iLow, func(x *record.Run) { x.After.Counted.Rows = 95 }),
			"2 rows fewer than the questions and answers need: the engine used blocks it had kept"},
		{low, run(iLow, func(x *record.Run) { x.After.Counted.Rows = 97 + 80 }),
			"80 rows calculated again after 2 push-outs, the longest question has 40: nobody is sure to have begun its answer"},
		{low, func(r *record.Record) { *r = usual().block(0, 2, 16).record() },
			"questions 1 and 3, with their answers, begin with the same 16 tokens: one could find the other's blocks"},
		{killed, killOf(3, func(k *record.Kill) { k.Marked = "e9" }),
			q1 + `the lines before the kill carry the start mark "e9", the engine killed was "e3"`},
		{killed, run(iFinished4, func(x *record.Run) { x.Answers[0].Start = "e3" }),
			`question 1: the engine that was killed had answered the run "finished by a new request": it may have kept blocks of it`},
		{killed, killOf(1, func(k *record.Kill) { k.Marked = "e3" }),
			q1 + "the start mark of the engine that was killed stands in 2 first halves: it may have kept blocks of another"},
		{killed, killOf(1, func(k *record.Kill) { k.Rest.Start = "e3" }),
			q1 + "the engine that was killed had answered 2 second halves: it may have kept blocks of them"},
		{killed, func(r *record.Record) {
			addEngine(r, "own", 256)
			r.Kills[3].Start, r.Kills[3].Marked, r.Kills[7].Rest.Start = "own", "own", "own"
		}, q1 + "the engine that was killed answered a second half that did not come before its kill"},
		// Its own second half carries the mark, and no other does.
		{killed, func(r *record.Record) {
			addEngine(r, "own", 256)
			r.Kills[3].Start, r.Kills[3].Marked, r.Kills[3].After.Start = "own", "own", "own"
		}, q1 + "the engine that was killed answered a second half that did not come before its kill"},
		{killed, killOf(2, func(k *record.Kill) { k.After.Start = "e9" }),
			q1 + "the second half of question 3 carries the mark of the engine that was killed only in part"},
		{killed, killOf(2, func(k *record.Kill) { k.Before.Calls, k.After.Calls = 1, 9 }),
			q1 + "the earlier second half, of question 3 at cut 2, does not count, so it cannot show what the killed engine had kept: the engine had worked before this run, start a new one: questions 0, rows 0, steps 1, read 0, written 0, push-outs 0"},
		{killed, killOf(2, func(k *record.Kill) { k.Rest.Sent = nil }),
			q1 + "the earlier second half, of question 3 at cut 2, does not count, so it cannot show what the killed engine had kept: question 3: no answer to the tokens that had to be sent: make the run again"},
		{killed, killOf(2, func(k *record.Kill) { k.Received = k.Received[:1] }),
			q1 + "the earlier second half, of question 3 at cut 2, does not count, so it cannot show what the killed engine had kept: 1 tokens arrived before the kill, the cut needs 2: make the run again"},
		{killed, func(r *record.Record) { *r = usual().block(0, 2, 16).record() },
			q1 + "the engine that was killed had answered a request that begins with the same 16 tokens"},
		{first, func(r *record.Record) { server(r, iFirst).Broken = "rule 1" },
			"the rule that is broken on purpose of this server differs from that of the one that answered alone"},
		{first, func(r *record.Record) { r.Speaks = "other" },
			`the judge has no rules for a server that speaks "other"`},
		{first, func(r *record.Record) { r.Unsaid = []string{"Lost"} },
			`the file says that a server that speaks "engine" does not say ["Lost"], it must be ["Cached" "Lost" "Drafts" "LargestStep" "SharedMemory" "Streams"]`},
		{first, run(iFirst, func(x *record.Run) { x.Answers[1].Scores = nil }),
			"question 2: not one fingerprint of 16 small hex digits for each token"},
		{killed, killOf(3, func(k *record.Kill) { k.Scores = nil }),
			q1 + "not one fingerprint of 16 small hex digits for each token that arrived before the kill"},
		// Of two answers with a token that no fingerprint explains, the first is named.
		{first, run(iFirst, func(x *record.Run) { x.Answers[1].Tokens[3]++; x.Answers[2].Tokens[0]++ }),
			"question 2: another token at position 4, and the same fingerprint there: the tokens or the fingerprints are wrong"},
		{first, run(iAgain, func(x *record.Run) { x.Answers[1].Scores[2], x.Answers[2].Scores[6] = otherPrint, otherPrint }),
			"no row can be compared: 2 of 3 answers had other scores when asked again with nobody else there, the first at position 3: no difference can be told from this"},
		{first, run(iFirst, func(x *record.Run) { x.Before.Start, x.After.Start = "gone", "gone" }),
			"the server of this run is not in the list of servers: make the run again"},
		{first, func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Build = ""
			}
		}, "nothing to compare with: alone: the engine does not say its build"},
		{first, func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Broken = "nonsense"
			}
		}, `nothing to compare with: alone: the engine says it breaks "nonsense", which no engine knows`},
		{first, func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Info = "conditions program=x system=y broken=1"
			}
		}, `nothing to compare with: alone: the engine says it breaks "" and its conditions are "conditions program=x system=y broken=1", the two must say the same`},
		{first, func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Build = "program=OTHER system=y"
			}
		}, `nothing to compare with: alone: the build of the engine says "program=OTHER", which is no word of its conditions "conditions program=x system=y"`},
		{killed, killOf(2, func(k *record.Kill) { k.Problem = "no answer" }),
			q1 + "the earlier second half, of question 3 at cut 2, does not count, so it cannot show what the killed engine had kept: the run stopped early: no answer"},
		{killed, killOf(2, func(k *record.Kill) { k.Rest.Tokens[1]++ }),
			q1 + "the earlier second half, of question 3 at cut 2, does not count, so it cannot show what the killed engine had kept: question 3: another token at position 4, and the same fingerprint there: the tokens or the fingerprints are wrong"},
	} {
		r := engineHonest()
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
	s := honestSpeed()
	s.Speaks = "engine"
	const want = `the judge has this price for llama.cpp alone, not for a server that speaks "engine" and does not say []`
	if got := Speed(s).Refused; got != want {
		t.Errorf("speed: got %q, want %q", got, want)
	}
}
