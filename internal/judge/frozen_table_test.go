package judge_test

// The mistakes a table file can have.

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

type tableCase struct {
	name    string
	want    judge.Code
	shape   func(s *shape) // numbers that the case needs, nil for any
	removes bool
	spoil   func(d *draw, r *record.Record)
}

func (c tableCase) takesOut() bool { return c.removes }

func tableCase1(name string, want judge.Code, spoil func(d *draw, r *record.Record)) tableCase {
	return tableCase{name: name, want: want, spoil: spoil}
}

// onRun is a case of one run, at a place in the file.
func onRun(at func(d *draw) int, where string, c runCase) tableCase {
	return tableCase{name: where + ": " + c.name, want: c.want, removes: c.takesOut, spoil: func(d *draw, r *record.Record) {
		if i := at(d); i < len(r.Runs) {
			c.spoil(d, &r.Servers, &r.Runs[i])
		}
	}}
}

// onRest is the same for the second half of a kill: a run of one answer.
func onRest(c runCase) tableCase {
	return tableCase1("second half: "+c.name, c.want, func(d *draw, r *record.Record) {
		if len(r.Kills) == 0 {
			return
		}
		k := &r.Kills[d.rng.IntN(len(r.Kills))]
		run := record.Run{Before: k.Before, After: k.After, Answers: []record.Answer{k.Rest}}
		c.spoil(d, &r.Servers, &run)
		k.Before, k.After, k.Problem = run.Before, run.After, run.Problem
		k.Rest = run.Answers[0]
	})
}

func at(i int) func(*draw) int { return func(*draw) int { return i } }

func anyFinished(d *draw) int { return atFinished + d.rng.IntN(2) }

// situationCases are every rule of a run in every situation that has it.
func situationCases() []tableCase {
	places := []struct {
		name  string
		at    func(*draw) int
		rules []runCase
	}{
		{"alone", at(atAlone), slices.Concat(everyRunCases(), notAloneCases(), pushedCases())},
		{"alone, again", at(atAgain), slices.Concat(everyRunCases(), notAloneCases(), pushedCases())},
		{"together, run 1", at(atFirst), slices.Concat(everyRunCases(), pushedCases())},
		{"together, run 2", at(atSecond), slices.Concat(everyRunCases(), pushedCases())},
		{"too little memory", at(atLow), everyRunCases()},
		{"finished", anyFinished, slices.Concat(everyRunCases(), notAloneCases(), pushedCases())},
	}
	var all []tableCase
	for _, place := range places {
		for _, c := range place.rules {
			all = append(all, onRun(place.at, place.name, c))
		}
	}
	for _, c := range slices.Concat(everyRunCases(), notAloneCases(), pushedCases()) {
		// A second half has one answer: it cannot lack it or have it twice.
		if !c.takesOut && c.name != "an answer twice" {
			all = append(all, onRest(c))
		}
	}
	return all
}

func notAloneCases() []runCase {
	calls := func(name string, want judge.Code, more int64) runCase {
		return edit(name, want, func(run *record.Run) {
			run.After.Calls = run.Before.Calls + run.After.Written - run.Before.Written + more
		})
	}
	return []runCase{calls("one call too few to be alone", judge.NotAlone, -1), calls("one call more", judge.Counts, 1)}
}

func pushedCases() []runCase {
	return []runCase{
		edit("one request pushed out", judge.PushedOut, func(run *record.Run) { run.After.Pushed++ }),
		edit("one token lost", judge.PushedOut, func(run *record.Run) { run.After.Lost++ }),
	}
}

// servers changes a setting of one server, or of all of them.
func servers(name string, want judge.Code, which func(d *draw) int, spoil func(s *record.Server)) tableCase {
	return tableCase1(name, want, func(d *draw, r *record.Record) {
		at := which(d)
		for i := range r.Servers {
			if at < 0 || i == at {
				spoil(&r.Servers[i])
			}
		}
	})
}

func every(*draw) int { return -1 }

// settingCases: what servers of one table must share, and what a row needs.
func settingCases() []tableCase {
	fields := []struct {
		name  string
		spoil func(s *record.Server)
	}{
		{"build", func(s *record.Server) { s.Build = "build 2" }},
		{"system info", func(s *record.Server) { s.Info = "other" }},
		{"CPU library", func(s *record.Server) { s.Backend = "other" }},
		{"limit", func(s *record.Server) { s.Limit++ }},
		{"largest step", func(s *record.Server) { s.LargestStep-- }},
		{"shared memory", func(s *record.Server) { s.SharedMemory = false }},
		{"streams", func(s *record.Server) { s.Streams++ }},
	}
	var all []tableCase
	for _, f := range fields {
		for _, place := range []struct {
			name string
			at   int
		}{{"alone", atAlone}, {"together", atSecond}, {"finished", atFinished}} {
			all = append(all, servers(place.name+": another "+f.name, judge.NoSettings, at(place.at), f.spoil))
		}
		// The kills' servers stand between those of the runs in the list.
		all = append(all, servers("a kill: another "+f.name, judge.NoSettings, func(d *draw) int { return 7 + d.rng.IntN(12) }, f.spoil))
	}
	return append(all,
		servers("another memory", judge.Counts, at(atSecond), func(s *record.Server) { s.Memory++ }),
		servers("no shared memory anywhere", judge.NoSettings, every, func(s *record.Server) { s.SharedMemory = false }),
		servers("no stream anywhere", judge.NoSettings, every, func(s *record.Server) { s.Streams = 0 }),
		servers("two streams everywhere", judge.NoSettings, every, func(s *record.Server) { s.Streams = 2 }),
		servers("no largest step anywhere", judge.NoSettings, every, func(s *record.Server) { s.LargestStep = 0 }),
		servers("a largest step of 1 everywhere", judge.Counts, every, func(s *record.Server) { s.LargestStep = 1 }),
		servers("a largest step of 1 alone", judge.NoSettings, at(atAlone), func(s *record.Server) { s.LargestStep = 1 }),
		servers("a largest step of 1 in one run", judge.NoSettings, at(atFirst), func(s *record.Server) { s.LargestStep = 1 }),
	)
}

// sizes fixes the numbers: 27 tokens written, 16 read, 43 calculated.
func sizes(s *shape) { s.lengths, s.length, s.cuts = []int{2, 9, 5}, 9, []int{2, 7} }

// togetherCases: a run is together with exactly this many calls and no more.
func togetherCases() []tableCase {
	calls := func(name string, want judge.Code, step, calls int) tableCase {
		return tableCase{name: name, want: want, shape: sizes, spoil: func(d *draw, r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].LargestStep = step
			}
			run := &r.Runs[atFirst+d.rng.IntN(2)]
			run.After.Calls = run.Before.Calls + int64(calls)
		}}
	}
	return []tableCase{
		// 27 - 2*9 = 9, and 2*43/10 rounded up is 9. With 9 it is 10, rounded down 9.
		calls("together, just enough", judge.Counts, 10, 9),
		// 2*43/86 is exactly 1, and 2*43/85 is a little over, with 1 left.
		calls("together, a need of one, met by one", judge.Counts, 86, 13),
		calls("together, a little over one, one is not enough", judge.NotTogether, 85, 13),
		calls("together, one call too many", judge.NotTogether, 10, 10),
		calls("together, a smaller step", judge.NotTogether, 9, 9),
		// 2*43/43 is exactly 2.
		calls("together, exact division, enough", judge.Counts, 43, 12),
		calls("together, exact division, one too many", judge.NotTogether, 43, 13),
		calls("together, as many calls as an answer has tokens", judge.Counts, 512, 9),
		calls("together, fewer calls than an answer has tokens", judge.NotTogether, 512, 8),
		calls("apart, two tokens a call", judge.Counts, 1, 13),
		calls("apart, less than two tokens a call", judge.NotTogether, 1, 14),
		calls("apart, fewer calls than an answer has tokens", judge.NotTogether, 1, 8),
	}
}

// memoryCases: the tokens lost for each push-out, against the longest question.
func memoryCases() []tableCase {
	lost := func(name string, want judge.Code, pushed, over int64) tableCase {
		return tableCase1(name, want, func(d *draw, r *record.Record) {
			run := &r.Runs[atLow]
			run.After.Pushed = run.Before.Pushed + pushed
			run.After.Lost = run.Before.Lost + pushed*int64(d.longest()) + over
		})
	}
	return []tableCase{
		lost("nobody pushed out", judge.NotPushedOut, 0, 0),
		lost("tokens lost and nobody pushed out", judge.NotPushedOut, 0, 9),
		lost("one push, one more than the longest", judge.Counts, 1, 1),
		lost("one push, as many as the longest", judge.PushedTooEarly, 1, 0),
		lost("three pushes, just more than the longest", judge.Counts, 3, 1),
		lost("three pushes, as many as the longest", judge.PushedTooEarly, 3, 0),
		lost("three pushes, one fewer", judge.PushedTooEarly, 3, -1),
		tableCase1("pushed out and nothing lost", judge.PushedTooEarly, func(_ *draw, r *record.Record) {
			run := &r.Runs[atLow]
			run.After.Pushed, run.After.Lost = run.Before.Pushed+2, run.Before.Lost
		}),
	}
}

// changed gives another token at one position of one answer of a run.
func changed(name string, i func(d *draw) int, position func(d *draw, n int) int) tableCase {
	return tableCase1(name, judge.Counts, func(d *draw, r *record.Record) {
		if at := i(d); at < len(r.Runs) {
			a := one(d, &r.Runs[at])
			if len(a.Tokens) > 0 {
				a.Tokens[position(d, len(a.Tokens))]++
			}
		}
	})
}

// compareCases: what counts as changed, and where.
func compareCases() []tableCase {
	positions := map[string]func(d *draw, n int) int{
		"first":  func(*draw, int) int { return 0 },
		"last":   func(_ *draw, n int) int { return n - 1 },
		"random": func(d *draw, n int) int { return d.rng.IntN(n) },
	}
	var all []tableCase
	for _, name := range []string{"first", "last", "random"} {
		at1 := positions[name]
		for _, run := range []struct {
			name string
			at   func(*draw) int
		}{{"together 1", at(atFirst)}, {"together 2", at(atSecond)}, {"too little memory", at(atLow)}, {"finished", anyFinished}} {
			all = append(all, changed(run.name+" changed at the "+name+" token", run.at, at1))
		}
		control := changed("alone, again changed at the "+name+" token", at(atAgain), at1)
		control.want = judge.ControlChanged
		all = append(all, control, onRest(ofAnswer("changed at the "+name+" token", judge.Counts, func(a *record.Answer) {
			if n := len(a.Tokens); n > 0 {
				a.Tokens[map[string]int{"first": 0, "last": n - 1, "random": n / 2}[name]]++
			}
		})))
	}
	// The earliest and the latest change are found in whichever answer they are.
	for _, order := range []struct {
		name         string
		first, later int // the position in the first and in the last answer, from the end when negative
	}{{"the earlier change in the later answer", -1, 0}, {"the later change in the later answer", 0, -1}} {
		all = append(all, tableCase1("two answers, "+order.name, judge.Counts, func(_ *draw, r *record.Record) {
			answers := r.Runs[atFirst].Answers
			if len(answers) < 2 {
				return
			}
			for i, position := range []int{order.first, order.later} {
				tokens := answers[i*(len(answers)-1)].Tokens
				if len(tokens) > 0 {
					tokens[(position+len(tokens))%len(tokens)]++
				}
			}
		}))
	}
	// The calls of alone stood still.
	return append(all, onRun(at(atAlone), "alone", edit("no call counted", judge.NotAlone, func(run *record.Run) {
		run.After.Calls = run.Before.Calls
	})))
}

func tableCases() []tableCase {
	return slices.Concat([]tableCase{tableCase1("honest", judge.Counts, func(*draw, *record.Record) {})},
		situationCases(), settingCases(), togetherCases(), memoryCases(), compareCases(),
		ownRunCases(), shapeCases(), killCases(), sameStartCases())
}
