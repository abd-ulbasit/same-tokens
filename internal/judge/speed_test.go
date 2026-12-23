package judge

import (
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// limits of the eight rounds of the honest price: normal 1 1 normal normal 1 1 normal.
var limits = [8]int{512, 1, 1, 512, 512, 1, 1, 512}

// honestSpeed is a price where every number can be worked out by hand. 24 tokens
// a round. The normal rounds take 2, 3, 4 and 6 seconds, and the one-token
// rounds 2, 2.5, 3 and 3.5 times their partner, so that any other pairing, or a
// mean of all four, gives another number.
func honestSpeed() record.Speed {
	s := record.Speed{Head: record.Head{Format: 1, Questions: 3, Length: length}}
	seconds := [8]float64{2, 4, 7.5, 3, 4, 12, 21, 6}
	r := record.Record{Head: s.Head}
	for i, limit := range limits {
		run := honestRun(&r, record.Together, 0)
		server := &r.Servers[i]
		server.Limit, server.LargestStep = limit, limit
		run.After.Calls = run.Before.Calls + 8 // three at a time
		run.Seconds = seconds[i]
		s.Rounds = append(s.Rounds, record.Round{Limit: limit, Run: run})
	}
	s.Servers = r.Servers
	return s
}

// half is the lie half-speed: with one token per step every round takes twice as long.
func half() record.Speed {
	s := honestSpeed()
	for i, limit := range limits {
		s.Rounds[i].Run.Seconds = map[int]float64{512: 2, 1: 4}[limit]
	}
	return s
}

func TestSpeedHonest(t *testing.T) {
	// Tokens per second: 12, 8, 6, 4 and 6, 3.2, 2, 8/7. Ratios 2, 2.5, 3, 3.5.
	// The one-token rates are 6, 3.2, 2, 8/7, so their middle is 2.6.
	// 3.5 / 2 is over the noise limit, so this one is refused; see quiet below.
	if got := Speed(honestSpeed()); got.Code != TooNoisy {
		t.Errorf("got %+v", got)
	}
	want := Price{Normal: 7, One: 2.6, Ratio: 2.75, Low: 2.5, High: 3}
	if got := Speed(quiet()); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got, want := Speed(half()), (Price{Normal: 12, One: 6, Ratio: 2, Low: 2, High: 2}); got != want {
		t.Errorf("half speed: got %+v, want %+v", got, want)
	}
}

// quiet is the honest price with ratios 2.5, 2.5, 3, 3.
func quiet() record.Speed {
	s := honestSpeed()
	s.Rounds[1].Run.Seconds, s.Rounds[6].Run.Seconds = 5, 18
	return s
}

// seconds sets the normal round and the one-token round of each of the four pairs.
func seconds(normal, one [4]float64) func(s *record.Speed) {
	return func(s *record.Speed) {
		for pair := range 4 {
			a, b := 2*pair, 2*pair+1
			if limits[a] == 1 {
				a, b = b, a
			}
			s.Rounds[a].Run.Seconds, s.Rounds[b].Run.Seconds = normal[pair], one[pair]
		}
	}
}

func refusedPriceWith(t *testing.T, name string, got Price, code Code) {
	t.Helper()
	if code == Counts {
		if got.Code != Counts || got.Refused != "" || got.Ratio == 0 {
			t.Errorf("%s: %+v, want a price", name, got)
		}
		return
	}
	if want := (Price{Code: code, Refused: got.Refused}); got != want || got.Refused == "" {
		t.Errorf("%s: %+v, want %q and no numbers", name, got, code)
	}
}

func TestNoise(t *testing.T) {
	four := func(x float64) [4]float64 { return [4]float64{x, x, x, x} }
	for _, c := range []struct {
		name        string
		normal, one [4]float64
		code        Code
	}{
		{"exactly 1.5", four(1), [4]float64{2, 3, 2, 2}, Counts},
		{"one nanosecond over", four(1), [4]float64{2, 3.000000001, 2, 2}, TooNoisy},
		{"one nanosecond under", four(1), [4]float64{2, 2.999999999, 2, 2}, Counts},
		// 1.5 * 0.3 is 0.44999999999999996 as a float64.
		{"exactly 1.5, where floats round", four(1), [4]float64{0.3, 0.45, 0.3, 0.3}, Counts},
		{"exactly 1.5, other normal times", [4]float64{0.7, 0.9, 1.1, 1.3}, [4]float64{1.4, 2.7, 2.2, 2.6}, Counts},
		// Neighbours differ by less than 1.5, the ends by more.
		{"a slow climb", four(1), [4]float64{2, 2.5, 3, 3.5}, TooNoisy},
		{"the highest comes first", four(1), [4]float64{3.1, 2, 2, 2}, TooNoisy},
		{"uneven speed: one round three times slower", four(2), [4]float64{4, 12, 4, 4}, TooNoisy},
		{"all rounds slower alike", [4]float64{1, 3, 9, 27}, [4]float64{2, 6, 18, 54}, Counts},
	} {
		s := honestSpeed()
		seconds(c.normal, c.one)(&s)
		refusedPriceWith(t, c.name, Speed(s), c.code)
	}
}

func TestSpeedRules(t *testing.T) {
	type spoil = func(s *record.Speed, x *record.Run, server *record.Server)
	// Each is made to a normal round and to a one-token round.
	both := []struct {
		name  string
		code  Code
		spoil spoil
	}{
		{"a problem", Stopped, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Problem = "time limit" }},
		{"a question missing", Missing, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Answers = x.Answers[:2] }},
		{"a question doubled", Missing, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Answers[2] = x.Answers[1] }},
		{"no seconds", Missing, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Seconds = 0 }},
		{"seconds below 0", Missing, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Seconds = -1 }},
		{"seconds not a number", Missing, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Seconds = math.NaN() }},
		{"seconds without end", Missing, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Seconds = math.Inf(1) }},
		{"seconds beyond counting", Missing, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Seconds = 2e6 }},
		{"less than a nanosecond", Missing, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Seconds = 1e-10 }},
		{"a short answer", WrongLength, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Answers[1].Tokens = x.Answers[1].Tokens[1:] }},
		{"two start marks", Restarted, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.After.Start = "other" }},
		{"cached", Cached, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.After.Cached++ }},
		{"drafts", Drafts, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.After.Drafts = 1 }},
		{"other traffic", OtherTraffic, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.After.Read++ }},
		{"server not in the list", NoSettings, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Before.Start, x.After.Start = "gone", "gone" }},
		{"another build", NoSettings, func(_ *record.Speed, _ *record.Run, v *record.Server) { v.Build = "build 2" }},
		{"other info", NoSettings, func(_ *record.Speed, _ *record.Run, v *record.Server) { v.Info = "x" }},
		{"another library", NoSettings, func(_ *record.Speed, _ *record.Run, v *record.Server) { v.Backend = "x" }},
		{"another limit", NoSettings, func(_ *record.Speed, _ *record.Run, v *record.Server) { v.Limit++ }},
		{"another largest step", NoSettings, func(_ *record.Speed, _ *record.Run, v *record.Server) { v.LargestStep++ }},
		{"another memory", NoSettings, func(_ *record.Speed, _ *record.Run, v *record.Server) { v.Memory++ }},
		{"memory not shared", NoSettings, func(_ *record.Speed, _ *record.Run, v *record.Server) { v.SharedMemory = false }},
		{"two streams", NoSettings, func(_ *record.Speed, _ *record.Run, v *record.Server) { v.Streams = 2 }},
		{"no warm-up", Missing, func(_ *record.Speed, x *record.Run, _ *record.Server) { written(x, 0) }},
		{"a warm-up too short", Missing, func(_ *record.Speed, x *record.Run, _ *record.Server) { written(x, 7) }},
		{"the shortest warm-up", Counts, func(_ *record.Speed, x *record.Run, _ *record.Server) { written(x, 8) }},
		{"another situation", Rounds, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Situation = record.LowMemory }},
		{"a cut", Rounds, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.Cut = 4 }},
		{"somebody pushed out", PushedOut, func(_ *record.Speed, x *record.Run, _ *record.Server) { x.After.Pushed++ }},
	}
	for _, round := range []int{0, 1, 7} {
		for _, c := range both {
			s := quiet()
			c.spoil(&s, &s.Rounds[round].Run, &s.Servers[round])
			got := Speed(s)
			name := fmt.Sprintf("round %d, %s", round+1, c.name)
			refusedPriceWith(t, name, got, c.code)
			// Round 1 is the measure: a change to it shows in a later round.
			if round != 0 && c.code != Counts && !strings.HasPrefix(got.Refused, fmt.Sprintf("round %d", round+1)) {
				t.Errorf("%s: words %q", name, got.Refused)
			}
		}
	}
}

// written sets the tokens written before the round began, and keeps its own.
func written(x *record.Run, before int64) {
	x.After.Written += before - x.Before.Written
	x.Before.Written = before
}

// roundCalls sets the calls of one round: 8 fit its 24 tokens of length 8.
func roundCalls(round int, calls int64) func(s *record.Speed) {
	return func(s *record.Speed) { s.Rounds[round].Run.After.Calls = s.Rounds[round].Run.Before.Calls + calls }
}

func TestSpeedTogether(t *testing.T) {
	// 16 read and 24 written with a step of 512: 2 requests per step allow 11 calls.
	for _, c := range []struct {
		name  string
		round int
		calls int64
		code  Code
	}{
		{"normal, 2 per step", 0, 11, Counts}, {"normal, under 2 per step", 0, 12, NotTogether},
		{"last normal, under 2 per step", 7, 12, NotTogether},
		{"one token, 2 per call", 1, 12, Counts}, {"one token, under 2 per call", 1, 13, NotTogether},
		{"last one-token, under 2 per call", 6, 13, NotTogether},
		{"as many calls as an answer has tokens", 1, 8, Counts}, {"fewer calls than that", 1, 7, NotTogether},
		{"normal, fewer calls than that", 3, 7, NotTogether},
	} {
		s := quiet()
		roundCalls(c.round, c.calls)(&s)
		refusedPriceWith(t, c.name, Speed(s), c.code)
	}
}

func TestSpeedRounds(t *testing.T) {
	for _, c := range []struct {
		name  string
		spoil func(s *record.Speed)
		code  Code
	}{
		{"none", func(s *record.Speed) { s.Rounds = nil }, Rounds},
		{"too few", func(s *record.Speed) { s.Rounds = s.Rounds[:7] }, Rounds},
		{"too many", func(s *record.Speed) { s.Rounds = append(s.Rounds, s.Rounds[7]) }, Rounds},
		{"wrong order", func(s *record.Speed) { s.Rounds[2], s.Rounds[3] = s.Rounds[3], s.Rounds[2] }, Rounds},
		{"A B A B", func(s *record.Speed) { s.Rounds[2].Limit, s.Rounds[3].Limit = 512, 1 }, Rounds},
		{"two normals", func(s *record.Speed) { s.Rounds[7].Limit = 256 }, Rounds},
		{"a third limit for one", func(s *record.Speed) { s.Rounds[6].Limit = 2 }, Rounds},
		{"normal is 1", func(s *record.Speed) {
			for i := range s.Rounds {
				s.Rounds[i].Limit = 1
				s.Servers[i].Limit, s.Servers[i].LargestStep = 1, 1
			}
		}, Rounds},
		{"normal is 2", func(s *record.Speed) {
			for i, limit := range limits {
				if limit != 1 {
					s.Rounds[i].Limit, s.Servers[i].Limit, s.Servers[i].LargestStep = 2, 2, 2
					roundCalls(i, 8)(s) // 24 - 2*8 is 8, and 2*40/2 is 40: not 2 per step
				}
			}
		}, NotTogether},
		{"a normal round with another step than its limit everywhere", func(s *record.Speed) {
			for i, limit := range limits {
				if limit != 1 {
					s.Servers[i].LargestStep = 256
				}
			}
		}, NoSettings},
		{"one server for two rounds", func(s *record.Speed) {
			// Round 4 goes on where round 1 stopped.
			x, before := &s.Rounds[3].Run, s.Rounds[0].Run.After
			x.Before, x.After = before, before
			x.After.Calls += 8
			x.After.Read += 16
			x.After.Written += 24
		}, SameStart},
		{"one round stored twice", func(s *record.Speed) { s.Rounds[3].Run = s.Rounds[0].Run }, Missing},
		{"the same start mark twice in the list", func(s *record.Speed) { s.Servers = append(s.Servers, s.Servers[2]) }, NoSettings},
		{"no length", func(s *record.Speed) {
			s.Length = 0
			for i := range s.Rounds {
				x := &s.Rounds[i].Run
				for q := range x.Answers {
					x.Answers[q].Tokens = nil
				}
				x.After.Written, x.After.Calls = x.Before.Written, x.Before.Calls
			}
		}, Missing},
		{"other tokens sent in a later round", func(s *record.Speed) {
			x := &s.Rounds[5].Run
			x.Answers[1].Sent = change(x.Answers[1].Sent, 1)
		}, Missing},
		{"no questions", func(s *record.Speed) { s.Questions = 0 }, Missing},
		// Not judged here: the tables do that.
		{"a changed answer", func(s *record.Speed) {
			x := &s.Rounds[5].Run
			x.Answers[1].Tokens = change(x.Answers[1].Tokens, 1)
		}, Counts},
		{"answers in another order", func(s *record.Speed) { slices.Reverse(s.Rounds[0].Run.Answers) }, Counts},
	} {
		s := quiet()
		c.spoil(&s)
		refusedPriceWith(t, c.name, Speed(s), c.code)
	}
}

var speedSeed = flag.Uint64("speed-seed", 0, "seed of the random test of the price; 0 picks one")

// One change at a random round must give its code, and no number.
func TestSpeedRandomChanges(t *testing.T) {
	used := *speedSeed
	if used == 0 {
		used = rand.Uint64()
	}
	t.Logf("seed %d; repeat with: go test ./internal/judge -run SpeedRandom -speed-seed %d", used, used)
	for i := range uint64(1000) {
		rng := rand.New(rand.NewPCG(used, i))
		s, same := quiet(), quiet()
		round, q := rng.IntN(8), rng.IntN(3)
		var code Code
		spoil := rng.IntN(len(runSpoils))
		both := []*record.Speed{&s, &same}
		again := rng.Uint64()
		for _, x := range both {
			r := record.Record{}
			code, _ = runSpoils[spoil](rand.New(rand.NewPCG(used, again)), &r, &x.Rounds[round].Run, q)
		}
		got := Speed(s)
		if !reflect.DeepEqual(s, same) || Speed(s) != got {
			t.Fatalf("seed %d, round %d: Speed changed its input or its answer", used, i)
		}
		// A changed answer is not judged here. A change of what was sent in round 1
		// cannot happen with these, so every other code is that of the change.
		if code == Counts && got != Speed(quiet()) || code != Counts && got != (Price{Code: code, Refused: got.Refused}) {
			t.Fatalf("seed %d, round %d: change %d to round %d: %+v, want %q", used, i, spoil, round+1, got, code)
		}
	}
}
