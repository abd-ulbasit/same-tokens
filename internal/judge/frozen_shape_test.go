package judge_test

// Runs that share a server, and files that are not those of one whole run.

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// follow puts run b on the server of run a, with the counters going on where
// those of a stopped, as when one server is asked twice.
func follow(a, b *record.Run) {
	counted := func(c *record.Counters) []*int64 {
		return []*int64{&c.Calls, &c.Read, &c.Cached, &c.Written, &c.Pushed, &c.Lost, &c.Drafts}
	}
	from, before, after := counted(&a.After), counted(&b.Before), counted(&b.After)
	for i := range from {
		*after[i] += *from[i] - *before[i]
		*before[i] = *from[i]
	}
	b.Before.Start, b.After.Start = a.Before.Start, a.Before.Start
}

// overlap takes 1 off one counter of a run, at its start and its end.
func overlap(run *record.Run, counter int) {
	for _, c := range []*record.Counters{&run.Before, &run.After} {
		at := []*int64{&c.Calls, &c.Read, &c.Cached, &c.Written, &c.Pushed, &c.Lost, &c.Drafts}[counter]
		*at = max(*at-1, 0)
	}
}

// ownRunCases: on one server a run starts where the one before it ended.
func ownRunCases() []tableCase {
	pairs := []struct {
		name         string
		first, later int
	}{{"the two together runs", atFirst, atSecond}, {"two finished runs", atFinished, atFinished + 1}}
	var all []tableCase
	for _, p := range pairs {
		all = append(all, tableCase1(p.name+" on one server", judge.Counts, func(_ *draw, r *record.Record) {
			if p.later < len(r.Runs) {
				follow(&r.Runs[p.first], &r.Runs[p.later])
			}
		}))
		for counter, name := range []string{"calls", "read", "cached", "written", "pushed", "lost", "drafts"} {
			all = append(all, tableCase1(p.name+" overlap in "+name, judge.Missing, func(_ *draw, r *record.Record) {
				if p.later >= len(r.Runs) {
					return
				}
				// A counter that is 0 cannot be 1 lower: the first run ends at 1.
				if counter == 6 {
					r.Runs[p.first].After.Drafts = 1
				}
				follow(&r.Runs[p.first], &r.Runs[p.later])
				overlap(&r.Runs[p.later], counter)
			}))
		}
	}
	return append(all, tableCase1("alone, again on the server of alone", judge.SameStart, func(_ *draw, r *record.Record) {
		follow(&r.Runs[atAlone], &r.Runs[atAgain])
	}))
}

// addRun and addKill add what nobody asked for.
func addRun(name, situation string, cut int) tableCase {
	return tableCase1(name, judge.Missing, func(d *draw, r *record.Record) {
		if len(r.Runs) > 0 {
			run := r.Runs[d.rng.IntN(len(r.Runs))]
			run.Situation, run.Cut = situation, cut
			r.Runs = append(r.Runs, run)
		}
	})
}

func addKill(name string, question func(d *draw) int, cut func(d *draw) int) tableCase {
	return tableCase1(name, judge.Missing, func(d *draw, r *record.Record) {
		r.Kills = append(r.Kills, record.Kill{Question: question(d), Cut: cut(d), Signal: 9})
	})
}

// cutsTo sets the list of cuts and leaves the runs as they are.
func cutsTo(name string, cuts func(length int) []int) tableCase {
	return tableCase1(name, judge.Missing, func(d *draw, r *record.Record) { r.Cuts = cuts(d.length) })
}

// shapeCases: every run and kill that was asked for, once, and nothing else.
func shapeCases() []tableCase {
	first := func(*draw) int { return 2 }
	all := []tableCase{
		addRun("a run of an unknown situation", "other", 0),
		addRun("alone at a cut", record.Alone, 2),
		addRun("together at a cut", record.Together, 2),
		addRun("finished at a cut not asked for", record.Finished, 3),
		addRun("finished without a cut", record.Finished, 0),
		addRun("a third together run", record.Together, 0),
		addKill("a kill at a cut not asked for", func(*draw) int { return 1 }, func(*draw) int { return 3 }),
		addKill("a kill of question 0", func(*draw) int { return 0 }, first),
		addKill("a kill of one question too many", func(d *draw) int { return len(d.lengths) + 1 }, first),
		addKill("a second kill of the last question", func(d *draw) int { return len(d.lengths) }, first),
		cutsTo("no cut", func(int) []int { return []int{} }),
		cutsTo("a cut of 0", func(int) []int { return []int{0, 2, 7} }),
		cutsTo("a cut at the end", func(n int) []int { return []int{2, n} }),
		cutsTo("a cut listed twice", func(n int) []int { return []int{2, n - 2, 2} }),
		tableCase1("one question more in the head", judge.Missing, func(_ *draw, r *record.Record) { r.Questions++ }),
		tableCase1("one question less in the head", judge.Missing, func(_ *draw, r *record.Record) { r.Questions-- }),
		tableCase1("alone sent nothing", judge.Missing, func(_ *draw, r *record.Record) {
			if len(r.Runs[atAlone].Answers) > 0 {
				r.Runs[atAlone].Answers[0].Sent = []int{}
			}
		}),
		tableCase{name: "nothing asked", want: judge.Missing, removes: true, spoil: func(_ *draw, r *record.Record) {
			r.Questions, r.Kills = 0, []record.Kill{}
			for i := range r.Runs {
				r.Runs[i].Answers = []record.Answer{}
			}
		}},
		tableCase1("longer answers in the head", judge.WrongLength, func(_ *draw, r *record.Record) { r.Length++ }),
		tableCase1("shorter answers in the head", judge.WrongLength, func(_ *draw, r *record.Record) { r.Length-- }),
	}
	for name, at := range []string{"alone", "alone, again", "together 1", "together 2", "too little memory", "finished"} {
		twice := tableCase1(at+" twice", judge.Missing, func(_ *draw, r *record.Record) {
			if name < len(r.Runs) {
				r.Runs = append(r.Runs, r.Runs[name])
			}
		})
		all = append(all, twice, tableCase{name: at + " left out", want: judge.Missing, removes: true, spoil: func(_ *draw, r *record.Record) {
			if name < len(r.Runs) {
				r.Runs = slices.Delete(r.Runs, name, name+1)
			}
		}})
	}
	// The first and the last cut that leave two parts.
	return append(all,
		tableCase{name: "a cut after the first token", want: judge.Counts, shape: func(s *shape) { s.cuts = []int{1, s.length - 2} },
			spoil: func(*draw, *record.Record) {}},
		tableCase{name: "a cut before the last token", want: judge.Counts, shape: func(s *shape) { s.cuts = []int{2, s.length - 1} },
			spoil: func(d *draw, r *record.Record) {
				for i := range r.Kills {
					if k := &r.Kills[i]; k.Cut == d.length-1 {
						arrived(k, k.Cut)
					}
				}
			}})
}
