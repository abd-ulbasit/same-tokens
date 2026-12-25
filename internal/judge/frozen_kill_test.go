package judge_test

// The mistakes the first half of a kill can have.

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// arrived sets what a kill got, one token in each event.
func arrived(k *record.Kill, n int) {
	all := slices.Concat(k.Received[:min(k.Cut, len(k.Received))], k.Rest.Tokens)
	k.Received, k.Counts = make([]int, n), make([]int, n)
	for i := range n {
		if k.Received[i] = 9; i < len(all) {
			k.Received[i] = all[i]
		}
		k.Counts[i] = i + 1
	}
}

func onKill(name string, want judge.Code, spoil func(d *draw, k *record.Kill)) tableCase {
	return tableCase1("a kill: "+name, want, func(d *draw, r *record.Record) {
		if len(r.Kills) > 0 {
			spoil(d, &r.Kills[d.rng.IntN(len(r.Kills))])
		}
	})
}

// recount changes the count of one event, or of the last.
func recount(name string, last bool, by int) tableCase {
	return onKill(name, judge.LostToken, func(d *draw, k *record.Kill) {
		if n := len(k.Counts); n > 0 {
			at := n - 1
			if !last {
				at = d.rng.IntN(n - 1)
			}
			k.Counts[at] += by
		}
	})
}

func signal(number int) tableCase {
	return onKill("another signal", judge.NotKilled, func(_ *draw, k *record.Kill) { k.Signal = number })
}

func killCases() []tableCase {
	plain := func(name string, want judge.Code, spoil func(k *record.Kill)) tableCase {
		return onKill(name, want, func(_ *draw, k *record.Kill) { spoil(k) })
	}
	all := []tableCase{
		{name: "a kill left out", want: judge.Missing, removes: true, spoil: func(d *draw, r *record.Record) {
			if n := len(r.Kills); n > 0 {
				at := d.rng.IntN(n)
				r.Kills = slices.Delete(r.Kills, at, at+1)
			}
		}},
		tableCase1("a kill twice", judge.Missing, func(d *draw, r *record.Record) {
			if n := len(r.Kills); n > 0 {
				r.Kills = append(r.Kills, r.Kills[d.rng.IntN(n)])
			}
		}),
		plain("never started", judge.Stopped, func(k *record.Kill) { *k = record.Kill{Question: k.Question, Cut: k.Cut, Problem: "time limit"} }),
		plain("nothing arrived, no signal", judge.NotKilled, func(k *record.Kill) { arrived(k, 0); k.Signal = 0 }),
		plain("nothing arrived", judge.Missing, func(k *record.Kill) { arrived(k, 0) }),
		signal(-1), signal(0), signal(2), signal(8), signal(10), signal(15),
		plain("another signal and a problem", judge.NotKilled, func(k *record.Kill) { k.Signal, k.Problem = 15, "the stream ended" }),
		plain("still answers", judge.StillAnswers, func(k *record.Kill) { k.PortClosed = false }),
		plain("still answers, with a problem", judge.StillAnswers, func(k *record.Kill) { k.PortClosed, k.Problem = false, "port busy" }),
		plain("a problem", judge.Stopped, func(k *record.Kill) { k.Problem = "time limit" }),
		plain("took from the cache", judge.Cached, func(k *record.Kill) { k.Cached = 1 }),
		plain("took 15 from the cache", judge.Cached, func(k *record.Kill) { k.Cached = 15 }),
		plain("took 16 from the cache", judge.Cached, func(k *record.Kill) { k.Cached = 16 }),
		plain("took 17 from the cache", judge.Cached, func(k *record.Kill) { k.Cached = 17 }),
		plain("took 32 from the cache", judge.Cached, func(k *record.Kill) { k.Cached = 32 }),
		plain("a final event", judge.KilledTooLate, func(k *record.Kill) { k.Final = true }),
		onKill("one token short of the end", judge.Counts, func(d *draw, k *record.Kill) { arrived(k, d.length-1) }),
		onKill("every token", judge.KilledTooLate, func(d *draw, k *record.Kill) { arrived(k, d.length) }),
		onKill("more than every token", judge.KilledTooLate, func(d *draw, k *record.Kill) { arrived(k, d.length+1) }),
		onKill("every token in one event", judge.KilledTooLate, func(d *draw, k *record.Kill) { arrived(k, d.length); k.Counts = []int{d.length} }),
		plain("just the first part arrived", judge.Counts, func(k *record.Kill) { arrived(k, k.Cut) }),
		plain("one token short of the first part", judge.Missing, func(k *record.Kill) { arrived(k, k.Cut-1) }),
		// A count over what arrived is a lost token, also when the answer had ended.
		plain("a final event and a lost token", judge.LostToken, func(k *record.Kill) {
			arrived(k, k.Cut+1)
			k.Counts[k.Cut]++
			k.Final = true
		}),
		plain("one event, a final one, counting two", judge.LostToken, func(k *record.Kill) {
			arrived(k, 1)
			k.Counts[0], k.Final = 2, true
		}),
		recount("a count one too high", false, 1),
		recount("a count one too low", false, -1),
		recount("the last count one too high", true, 1),
		recount("the last count one too low", true, -1),
		plain("a count missing", judge.LostToken, func(k *record.Kill) { k.Counts = k.Counts[:max(len(k.Counts)-1, 0)] }),
		plain("a count too many", judge.LostToken, func(k *record.Kill) { k.Counts = append(k.Counts, len(k.Counts)+1) }),
		plain("a killed server that is not listed", judge.NoSettings, func(k *record.Kill) { k.Start = "gone" }),
		onKill("another token before the cut, sent on", judge.Counts, func(d *draw, k *record.Kill) {
			at := d.rng.IntN(k.Cut)
			if at < len(k.Received) && len(k.Rest.Sent) >= k.Cut {
				k.Received[at]++
				k.Rest.Sent[len(k.Rest.Sent)-k.Cut+at]++
			}
		}),
		plain("another token before the cut, not sent on", judge.Missing, func(k *record.Kill) {
			if len(k.Received) > 0 {
				k.Received[0]++
			}
		}),
		plain("another token after the cut", judge.Counts, func(k *record.Kill) {
			if n := len(k.Received); n > 0 {
				k.Received[n-1]++
			}
		}),
	}
	return all
}

// secondOn answers the second half of one kill with the server that was killed
// for another. The kills stand cut by cut, question by question; 2 cuts.
func secondOn(name string, want judge.Code, kill, killed func(questions int) int, swap bool) tableCase {
	return tableCase1("the second half from a server killed "+name, want, func(d *draw, r *record.Record) {
		q := len(d.lengths)
		i, j := kill(q), killed(q)
		if max(i, j) >= len(r.Kills) {
			return
		}
		r.Kills[i].Before.Start, r.Kills[i].After.Start = r.Kills[j].Start, r.Kills[j].Start
		if swap {
			r.Kills[i], r.Kills[j] = r.Kills[j], r.Kills[i]
		}
	})
}

// sameStartCases: which server may answer the second half.
func sameStartCases() []tableCase {
	fixed := func(cut, question int) func(int) int { return func(q int) int { return cut*q + question } }
	return []tableCase{
		secondOn("for this very kill", judge.SameStart, fixed(1, 1), fixed(1, 1), false),
		secondOn("for an earlier question", judge.SameStart, fixed(1, 2), fixed(1, 0), false),
		secondOn("at an earlier cut", judge.SameStart, fixed(1, 0), fixed(0, 2), false),
		secondOn("for an earlier question that stands later", judge.SameStart, fixed(1, 2), fixed(1, 0), true),
		secondOn("for a later question that stands earlier", judge.SameStart, fixed(1, 0), fixed(1, 2), true),
		secondOn("later, for a later question", judge.Counts, fixed(1, 0), fixed(1, 1), false),
		secondOn("later, at a later cut", judge.Counts, fixed(0, 2), fixed(1, 0), false),
		tableCase1("one server killed twice", judge.SameStart, func(d *draw, r *record.Record) {
			if n := len(r.Kills); n > 1 {
				i := d.rng.IntN(n - 1)
				r.Kills[i+1].Start = r.Kills[i].Start
			}
		}),
	}
}
