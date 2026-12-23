package judge

import (
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// Each refusal of a price is a sentence a person acts on, so each is pinned.
func TestSpeedWords(t *testing.T) {
	for _, c := range []struct {
		spoil func(s *record.Speed)
		want  string
	}{
		{func(s *record.Speed) { s.Rounds = s.Rounds[:7] },
			"7 rounds, want 8: run the speed comparison again"},
		{func(s *record.Speed) { s.Rounds[2].Limit = 512 },
			"round 3 has limit 512: the order must be normal, 1, 1, normal, normal, 1, 1, normal, with one normal limit above 1"},
		{func(s *record.Speed) { s.Length = 0 },
			"0 tokens per answer: run the speed comparison again"},
		{func(s *record.Speed) { s.Rounds[2].Run.Before.Start, s.Rounds[2].Run.After.Start = "s0", "s0" },
			`round 3: the counters overlap those of run 1 of the file, "together": this is not a run of its own, make the run again`},
		{func(s *record.Speed) {
			x := &s.Rounds[2].Run
			x.Before = s.Rounds[1].Run.After
			x.After = x.Before
			x.After.Calls, x.After.Read, x.After.Written = x.Before.Calls+8, x.Before.Read+16, x.Before.Written+24
		}, "round 3: the server is the one of round 2: start a new one for each round"},
		{func(s *record.Speed) { s.Servers[1].Build = "build 2" },
			"round 2: the build of this server is not that of round 1 with a limit of 1"},
		{func(s *record.Speed) {
			for i := range s.Servers {
				s.Servers[i].LargestStep = 0
			}
		}, "round 1: the log must show the largest step, one shared memory and 1 stream: start llama.cpp with -kvu -lv 4"},
		{func(s *record.Speed) { s.Servers[3].LargestStep = 64 },
			"round 4: the log shows a largest step of 64, want 512: llama.cpp lowers it to -b or to the memory when they are smaller"},
		{func(s *record.Speed) { s.Rounds[5].Run.Situation = record.LowMemory },
			`round 6 is "too little memory" at cut 0, want "together" at cut 0: run the speed comparison again`},
		{func(s *record.Speed) { written(&s.Rounds[6].Run, 7) },
			"round 7: 7 tokens were written before it, 8 warm-up questions write 8 or more: run the speed comparison again"},
		{func(s *record.Speed) { s.Rounds[4].Run.Seconds = -1 },
			"round 5: -1 seconds is not a time that was measured: run the speed comparison again"},
		{seconds([4]float64{1, 1, 1, 1}, [4]float64{2, 4, 2, 2}),
			"the highest of the four ratios, 4.00, is over 1.5 times the lowest, 2.00: stop whatever else is running and measure again"},
	} {
		s := quiet()
		c.spoil(&s)
		if got := Speed(s).Refused; got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

// The shortest and the longest of what is accepted.
func TestSpeedAtTheEnds(t *testing.T) {
	for _, c := range []struct {
		name    string
		seconds float64
		code    Code
	}{
		{"one nanosecond", 1e-9, Counts},
		{"the longest", 1e6, Counts},
		{"one nanosecond longer", 1e6 + 1e-9, Missing},
	} {
		s := quiet()
		for i := range s.Rounds {
			s.Rounds[i].Run.Seconds = c.seconds
		}
		refusedPriceWith(t, c.name, Speed(s), c.code)
	}

	// Answers of one token: 3 written, in 1 call.
	s := quiet()
	s.Length = 1
	for i := range s.Rounds {
		x := &s.Rounds[i].Run
		for q := range x.Answers {
			x.Answers[q].Tokens = x.Answers[q].Tokens[:1]
		}
		x.After.Written, x.After.Calls = x.Before.Written+3, x.Before.Calls+1
	}
	refusedPriceWith(t, "answers of one token", Speed(s), Counts)
}
