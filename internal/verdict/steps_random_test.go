package verdict

import (
	"flag"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// The seed is printed when the test fails, and with -v. To run the same logs
// again:
//
//	go test ./internal/verdict -run '^TestStepsTakesRandomTrueLogs$' -args -logseed=NUMBER
var (
	logSeed   = flag.Uint64("logseed", 0, "seed of the random logs; 0 picks one")
	logRounds = flag.Int("logrounds", 600, "rounds of the random logs")
)

func seedOfLogs(t *testing.T) *rand.Rand {
	seed := *logSeed
	if seed == 0 {
		seed = uint64(time.Now().UnixNano())
	}
	t.Logf("seed %d", seed)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("to run again: -args -logseed=%d", seed)
		}
	})
	return rand.New(rand.NewPCG(seed, 0))
}

// trueLog is one random run of the simulator, its counts, and what was asked.
func trueLog(random *rand.Rand) (handLog, *sim) {
	size := []int{2, 2, 3, 16}[random.IntN(4)]
	asked := simAsked(random, size)
	s := &sim{size: size, together: 1 + random.IntN(6), rows: 1 << 30}
	if random.IntN(2) == 0 {
		s.rows = 1 + random.IntN(3*size)
	}
	need, all := 0, 0
	for i, question := range asked.Questions {
		blocks := s.blocksFor(len(question) + asked.Lengths[i] - 1)
		need, all = max(need, blocks), all+blocks
	}
	h := handLog{asked: asked, run: s.simulate(asked, need+random.IntN(all-need+1))}
	h.count()
	return h, s
}

// trueLogAlone is the same for a run with each question alone: a line of one,
// with a pool of exactly the blocks that question needs.
func trueLogAlone(random *rand.Rand) (handLog, *sim) {
	size := []int{2, 3, 16}[random.IntN(3)]
	asked := simAsked(random, size)
	all := &sim{size: size}
	h := handLog{asked: asked}
	rows := 1 + random.IntN(2*size)
	for i, question := range asked.Questions {
		one := &sim{size: size, together: 1, rows: rows}
		run := one.simulate(Asked{Questions: [][]int{question}, Lengths: asked.Lengths[i : i+1], Arrives: []int{0}},
			one.blocksFor(len(question)+asked.Lengths[i]-1))
		for _, parts := range run.Steps {
			parts[0][0] = i + 1
		}
		h.run.Steps = append(h.run.Steps, run.Steps...)
		h.run.Answers = append(h.run.Answers, run.Answers...)
		all.parts += one.parts
		all.cut += one.cut
		all.seen.Steps += one.seen.Steps
		all.seen.Rows += one.seen.Rows
	}
	h.count()
	return h, all
}

// No true log may be refused, and what the judge sees in it must agree with what
// the simulator counted. A push-out need not show in the log: then the judge
// counts fewer push-outs, and may count fewer blocks jumped over.
func TestStepsTakesRandomTrueLogs(t *testing.T) {
	random := seedOfLogs(t)
	var met Seen
	unseen, waits, cut, held := 0, 0, 0, 0
	for round := range *logRounds {
		of := trueLog
		if round%8 == 7 {
			of = trueLogAlone
		}
		h, s := of(random)
		seen, err := Steps(h.asked, h.run)
		if err != nil {
			t.Fatalf("round %d: a true log is refused: %v\nasked %+v\nrun %+v", round, err, h.asked, h.run)
		}
		truth := s.seen
		truth.PerStep = float64(s.parts) / float64(truth.Steps)
		compared := seen
		if seen.Pushed < truth.Pushed {
			unseen++
			// What a hidden push-out can hide is at most what it should be.
			if seen.PushedInAnswer > truth.PushedInAnswer || seen.Shared > truth.Shared || seen.Found > truth.Found {
				t.Fatalf("round %d: seen %+v, more than the truth %+v", round, seen, truth)
			}
			compared.Pushed, compared.PushedInAnswer = truth.Pushed, truth.PushedInAnswer
			compared.Shared, compared.Found = truth.Shared, truth.Found
		}
		if compared != truth {
			t.Fatalf("round %d: seen %+v, the truth is %+v\nasked %+v\nrun %+v", round, seen, truth, h.asked, h.run)
		}
		met.Shared, met.Found, met.Pushed = met.Shared+seen.Shared, met.Found+seen.Found, met.Pushed+seen.Pushed
		met.PushedInAnswer, met.Crowded = met.PushedInAnswer+seen.PushedInAnswer, met.Crowded+seen.Crowded
		waits, cut, held = waits+s.waits, cut+s.cut, held+s.held
	}
	t.Logf("%d rounds: %+v, %d rounds with a push-out that does not show, %d waits, %d cut parts, %d push-outs of holders",
		*logRounds, met, unseen, waits, cut, held)
	if met.Shared == 0 || met.Found == 0 || met.PushedInAnswer == 0 || met.Crowded == 0 || unseen == 0 || waits == 0 || cut == 0 || held == 0 {
		t.Errorf("the rounds tested too little")
	}
}

// damage makes one change to a true log. It says false when the log has no
// place for this kind of change.
type damage struct {
	name string
	do   func(random *rand.Rand, h *handLog) bool
}

// onPart changes one part of the log. The totals are counted again afterwards,
// so that the other rules have to see the change.
func onPart(change func(random *rand.Rand, h *handLog, step, part int)) func(*rand.Rand, *handLog) bool {
	return func(random *rand.Rand, h *handLog) bool {
		step := random.IntN(len(h.run.Steps))
		for len(h.run.Steps[step]) == 0 {
			step = random.IntN(len(h.run.Steps))
		}
		change(random, h, step, random.IntN(len(h.run.Steps[step])))
		h.count()
		return true
	}
}

func onNumber(number, by int) func(*rand.Rand, *handLog) bool {
	return onPart(func(_ *rand.Rand, h *handLog, step, part int) { h.run.Steps[step][part][number] += by })
}

var damages = []damage{
	{"a row more", onNumber(2, 1)},
	{"a row less", onNumber(2, -1)},
	{"a position later", onNumber(1, 1)},
	{"a position earlier", onNumber(1, -1)},
	{"another question", onPart(func(random *rand.Rand, h *handLog, step, part int) {
		n := len(h.asked.Questions)
		h.run.Steps[step][part][0] = 1 + (h.run.Steps[step][part][0]+random.IntN(n-1))%n // another one
	})},
	{"a part dropped", onPart(func(_ *rand.Rand, h *handLog, step, part int) {
		h.run.Steps[step] = slices.Delete(h.run.Steps[step], part, part+1)
	})},
	{"a part twice", onPart(func(_ *rand.Rand, h *handLog, step, part int) {
		h.run.Steps[step] = append(h.run.Steps[step], h.run.Steps[step][part])
	})},
	{"a part one step later", onPart(func(_ *rand.Rand, h *handLog, step, part int) {
		moved := h.run.Steps[step][part]
		h.run.Steps[step] = slices.Delete(h.run.Steps[step], part, part+1)
		if step+1 == len(h.run.Steps) {
			h.run.Steps = append(h.run.Steps, nil)
		}
		h.run.Steps[step+1] = append(h.run.Steps[step+1], moved)
	})},
	{"a part one step earlier", onPart(func(_ *rand.Rand, h *handLog, step, part int) {
		if step > 0 {
			h.run.Steps[step-1] = append(h.run.Steps[step-1], h.run.Steps[step][part])
			h.run.Steps[step] = slices.Delete(h.run.Steps[step], part, part+1)
		}
	})},
	{"two steps changed round", func(random *rand.Rand, h *handLog) bool {
		if len(h.run.Steps) < 2 {
			return false
		}
		i := random.IntN(len(h.run.Steps) - 1)
		h.run.Steps[i], h.run.Steps[i+1] = h.run.Steps[i+1], h.run.Steps[i]
		return true
	}},
	{"an empty step put in", func(random *rand.Rand, h *handLog) bool {
		h.run.Steps = slices.Insert(h.run.Steps, random.IntN(len(h.run.Steps)), [][3]int(nil))
		return true
	}},
	{"a token of a question", func(random *rand.Rand, h *handLog) bool {
		i := random.IntN(len(h.asked.Questions))
		question := slices.Clone(h.asked.Questions[i])
		question[random.IntN(len(question))] = 8
		h.asked.Questions[i] = question
		return true
	}},
	{"arrives a step later", func(random *rand.Rand, h *handLog) bool {
		h.asked.Arrives[random.IntN(len(h.asked.Arrives))]++
		return true
	}},
	{"a block fewer", func(_ *rand.Rand, h *handLog) bool { h.run.Blocks--; return true }},
	{"one fewer together", func(_ *rand.Rand, h *handLog) bool { h.run.Together--; return h.run.Together > 0 }},
	{"largest_step off", func(random *rand.Rand, h *handLog) bool { h.run.LargestStep += 1 - 2*random.IntN(2); return true }},
	{"counted off", func(random *rand.Rand, h *handLog) bool {
		counted := []*int{&h.run.Counted.Steps, &h.run.Counted.Rows}
		*counted[random.IntN(2)] += 1 - 2*random.IntN(2)
		return true
	}},
}

// Every kind of single change must be seen in some true log. How often one is
// not seen is printed: many changes leave a log that can still be true.
func TestStepsRefusesChangedLogs(t *testing.T) {
	random := seedOfLogs(t)
	tried, refused := make([]int, len(damages)), make([]int, len(damages))
	for range *logRounds {
		h, _ := trueLog(random)
		for i, d := range damages {
			changed := copyOfLog(h)
			if !d.do(random, &changed) || reflect.DeepEqual(changed, h) {
				continue
			}
			tried[i]++
			if _, err := Steps(changed.asked, changed.run); err != nil {
				refused[i]++
			}
		}
	}
	for i, d := range damages {
		t.Logf("%-24s %4d of %4d refused", d.name, refused[i], tried[i])
		if refused[i] == 0 {
			t.Errorf("no change of the kind %q was refused", d.name)
		}
	}
	// These cannot leave a true log, whatever the run.
	for i, d := range damages {
		switch d.name {
		case "a part twice", "largest_step off", "counted off":
			if refused[i] != tried[i] {
				t.Errorf("%s: %d of %d refused, want all", d.name, refused[i], tried[i])
			}
		}
	}
}

func copyOfLog(h handLog) handLog {
	h.asked.Questions = slices.Clone(h.asked.Questions)
	h.asked.Arrives = slices.Clone(h.asked.Arrives)
	steps := make([][][3]int, len(h.run.Steps))
	for i, parts := range h.run.Steps {
		steps[i] = slices.Clone(parts)
	}
	h.run = report.Run{Together: h.run.Together, Blocks: h.run.Blocks, Counted: h.run.Counted,
		LargestStep: h.run.LargestStep, Answers: h.run.Answers, Steps: steps}
	return h
}
