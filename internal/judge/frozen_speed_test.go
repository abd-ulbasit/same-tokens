package judge_test

// The mistakes a speed file can have.

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

type speedCase struct {
	name    string
	want    judge.Code
	removes bool
	spoil   func(d *draw, s *record.Speed)
}

func (c speedCase) takesOut() bool { return c.removes }

func speed(name string, want judge.Code, spoil func(d *draw, s *record.Speed)) speedCase {
	return speedCase{name: name, want: want, spoil: spoil}
}

// onRound is a case of one run, on one of the rounds.
func onRound(c runCase) speedCase {
	return speedCase{name: "a round: " + c.name, want: c.want, removes: c.takesOut, spoil: func(d *draw, s *record.Speed) {
		if len(s.Rounds) > 0 {
			c.spoil(d, &s.Servers, &s.Rounds[d.rng.IntN(len(s.Rounds))].Run)
		}
	}}
}

// sized fixes 27 tokens written and 16 read, and calls that suit them.
func sized(d *draw, s *record.Speed) {
	d.lengths, d.length = []int{2, 9, 5}, 9
	*s = d.honestSpeed()
}

// calls sets the calls of one round with this limit, after sized.
func calls(name string, want judge.Code, limit, n int) speedCase {
	return speed(name, want, func(d *draw, s *record.Speed) {
		sized(d, s)
		of := []int{0, 3, 4, 7}
		if limit == 1 {
			of = []int{1, 2, 5, 6}
		}
		run := &s.Rounds[of[d.rng.IntN(4)]].Run
		run.After.Calls = run.Before.Calls + int64(n)
	})
}

// normal sets the limit of the four normal rounds and of their servers.
func normal(name string, want judge.Code, limit int) speedCase {
	return speed(name, want, func(d *draw, s *record.Speed) {
		sized(d, s)
		for _, i := range []int{0, 3, 4, 7} {
			s.Rounds[i].Limit, s.Servers[i].Limit, s.Servers[i].LargestStep = limit, limit, limit
		}
	})
}

// times sets the seconds of the normal and of the one-token round of each pair.
func times(name string, want judge.Code, normal, one [4]float64) speedCase {
	return speed(name, want, func(_ *draw, s *record.Speed) {
		if len(s.Rounds) < 8 {
			return
		}
		for pair := range 4 {
			a, b := pairAt(pair)
			s.Rounds[a].Run.Seconds, s.Rounds[b].Run.Seconds = normal[pair], one[pair]
		}
	})
}

func four(x float64) [4]float64 { return [4]float64{x, x, x, x} }

// timeCases: how long a round may be, and how far the four ratios may be apart.
func timeCases() []speedCase {
	odd := func(name string, seconds float64) speedCase {
		return speed(name, judge.Missing, func(d *draw, s *record.Speed) {
			if len(s.Rounds) > 0 {
				s.Rounds[d.rng.IntN(len(s.Rounds))].Run.Seconds = seconds
			}
		})
	}
	return []speedCase{
		odd("no time at all", 0), odd("less than half a nanosecond", 4e-10), odd("longer than a round can be", 1000000.000000001),
		times("half a nanosecond", judge.Counts, four(5e-10), four(5e-10)),
		times("the longest time", judge.Counts, four(1e6), four(1e6)),
		times("ratios exactly 1.5 apart", judge.Counts, four(1), [4]float64{2, 3, 2, 2}),
		times("ratios one nanosecond over", judge.TooNoisy, four(1), [4]float64{2, 3.000000001, 2, 2}),
		times("ratios one nanosecond under", judge.Counts, four(1), [4]float64{2, 2.999999999, 2, 2}),
		times("1.5 apart where floats round", judge.Counts, four(0.3), [4]float64{0.3, 0.45, 0.3, 0.3}),
		times("other normal times, 1.5 apart", judge.Counts, [4]float64{0.7, 0.9, 1.1, 1.3}, [4]float64{1.4, 2.7, 2.2, 2.6}),
		// Neighbours differ by less than 1.5, the ends by more.
		times("noisy from end to end", judge.TooNoisy, four(1), [4]float64{2, 2.5, 3.1, 2.5}),
		times("four different pairs", judge.Counts, [4]float64{2, 3, 5, 7}, [4]float64{4.2, 6.9, 12.5, 19}),
	}
}

// orderCases: eight rounds of "together", in their order, one normal limit above 1.
func orderCases() []speedCase {
	round := func(name string, spoil func(r *record.Round)) speedCase {
		return speed(name, judge.Rounds, func(d *draw, s *record.Speed) {
			if len(s.Rounds) > 0 {
				spoil(&s.Rounds[d.rng.IntN(len(s.Rounds))])
			}
		})
	}
	return []speedCase{
		{name: "seven rounds", want: judge.Rounds, removes: true, spoil: func(_ *draw, s *record.Speed) { s.Rounds = s.Rounds[:7] }},
		{name: "no rounds", want: judge.Rounds, removes: true, spoil: func(_ *draw, s *record.Speed) { s.Rounds = []record.Round{} }},
		speed("nine rounds", judge.Rounds, func(_ *draw, s *record.Speed) { s.Rounds = append(s.Rounds, s.Rounds[0]) }),
		round("another limit", func(r *record.Round) { r.Limit++ }),
		round("another situation", func(r *record.Round) { r.Run.Situation = record.Alone }),
		round("a cut", func(r *record.Round) { r.Run.Cut = 1 }),
		speed("two rounds in each other's place", judge.Rounds, func(_ *draw, s *record.Speed) {
			if len(s.Rounds) > 1 {
				s.Rounds[0], s.Rounds[1] = s.Rounds[1], s.Rounds[0]
			}
		}),
		normal("a normal limit of 1", judge.Rounds, 1),
		normal("a normal limit of 0", judge.Rounds, 0),
		normal("a normal limit of 2", judge.NotTogether, 2),
		normal("a normal limit just large enough", judge.Counts, 10),
		normal("a normal limit just too small", judge.NotTogether, 9),
		calls("normal, as many calls as an answer has tokens", judge.Counts, 512, 9),
		calls("normal, fewer calls than an answer has tokens", judge.NotTogether, 512, 8),
		calls("one a step, two tokens a call", judge.Counts, 1, 13),
		calls("one a step, less than two tokens a call", judge.NotTogether, 1, 14),
		calls("one a step, fewer calls than an answer has tokens", judge.NotTogether, 1, 8),
		speed("answers of no token", judge.Missing, func(_ *draw, s *record.Speed) { s.Length = 0 }),
		speed("answers of one token", judge.Counts, func(d *draw, s *record.Speed) {
			d.length = 1
			*s = d.honestSpeed()
		}),
	}
}

// serverCases: a new server for each round, warm, and set up as that of round 1.
func serverCases() []speedCase {
	warmed := func(name string, want judge.Code, written int64) speedCase {
		return speed(name, want, func(d *draw, s *record.Speed) {
			if len(s.Rounds) == 0 {
				return
			}
			run := &s.Rounds[d.rng.IntN(len(s.Rounds))].Run
			run.Before.Written, run.After.Written = written, written+run.After.Written-run.Before.Written
		})
	}
	all := []speedCase{
		warmed("warmed by 8 tokens", judge.Counts, warmUp), warmed("warmed by 7 tokens", judge.Missing, warmUp-1),
		speed("two rounds on one server", judge.SameStart, func(_ *draw, s *record.Speed) {
			if len(s.Rounds) > 3 {
				follow(&s.Rounds[0].Run, &s.Rounds[3].Run)
			}
		}),
		speed("two rounds that overlap", judge.Missing, func(d *draw, s *record.Speed) {
			if len(s.Rounds) > 3 {
				follow(&s.Rounds[0].Run, &s.Rounds[3].Run)
				overlap(&s.Rounds[3].Run, d.rng.IntN(6))
			}
		}),
	}
	settings := []struct {
		name  string
		spoil func(server *record.Server)
		every judge.Code // when every server has it
	}{
		{"build", func(x *record.Server) { x.Build = "build 2" }, judge.Counts},
		{"system info", func(x *record.Server) { x.Info = "other" }, judge.Counts},
		{"CPU library", func(x *record.Server) { x.Backend = "other" }, judge.Counts},
		{"memory", func(x *record.Server) { x.Memory++ }, judge.Counts},
		{"limit", func(x *record.Server) { x.Limit++ }, judge.NoSettings},
		{"largest step", func(x *record.Server) { x.LargestStep++ }, judge.NoSettings},
		{"no largest step", func(x *record.Server) { x.LargestStep = 0 }, judge.NoSettings},
		{"shared memory", func(x *record.Server) { x.SharedMemory = false }, judge.NoSettings},
		{"two streams", func(x *record.Server) { x.Streams = 2 }, judge.NoSettings},
		{"no stream", func(x *record.Server) { x.Streams = 0 }, judge.NoSettings},
	}
	for _, set := range settings {
		all = append(all,
			speed("one server with another "+set.name, judge.NoSettings, func(d *draw, s *record.Speed) {
				set.spoil(&s.Servers[d.rng.IntN(8)])
			}),
			speed("every server with another "+set.name, set.every, func(_ *draw, s *record.Speed) {
				for i := range s.Servers {
					set.spoil(&s.Servers[i])
				}
			}))
	}
	return all
}

const warmUp = 8

func speedCases() []speedCase {
	all := []speedCase{speed("honest price", judge.Counts, func(*draw, *record.Speed) {})}
	for _, c := range slices.Concat(everyRunCases(), pushedCases()) {
		all = append(all, onRound(c))
	}
	return slices.Concat(all, orderCases(), timeCases(), serverCases())
}
