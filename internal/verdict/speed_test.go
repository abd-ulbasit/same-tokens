package verdict

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// The PRD's numbers are written out here again: 16 questions, 64 tokens, and
// 6.4 seconds to the last token is exactly 10 tokens a second.
func speedReference16() Reference {
	want := Reference{SHA256: strings.Repeat("a", 64)}
	for q := range 16 {
		answer := make([]int, 64)
		for i := range answer {
			answer[i] = q*100 + i
		}
		want.Questions = append(want.Questions, struct{ Prompt, Answer []int }{[]int{q}, answer})
	}
	return want
}

// speedRun answers every question as the reference does, each after 5 seconds.
func speedRunAt(load float64) report.Run {
	want := speedReference16()
	run := report.Run{SHA256: want.SHA256, Threads: 1, LargestStep: 1, Load: load}
	for _, q := range want.Questions {
		a := report.Answer{Tokens: append([]int(nil), q.Answer...), First: 1, Last: 5}
		for range q.Answer {
			a.Fingerprints = append(a.Fingerprints, "0123456789abcdef")
		}
		run.Answers = append(run.Answers, a)
	}
	return run
}

// slowAt gives a run whose answer to question 16 takes last seconds.
func slowAt(load, last float64) report.Run {
	run := speedRunAt(load)
	run.Answers[15].Last = last
	return run
}

func threeRuns(load float64) []report.Run {
	return []report.Run{speedRunAt(load), speedRunAt(load), speedRunAt(load)}
}

// apart gives every run times of its own, as real runs have. The first token's
// time is no part of a speed.
func apart(runs []report.Run) []report.Run {
	for i := range runs {
		runs[i].Answers = append([]report.Answer(nil), runs[i].Answers...)
		if len(runs[i].Answers) > 0 && runs[i].Answers[0].First == 1 {
			runs[i].Answers[0].First = 1 + float64(i)/100
		}
	}
	return runs
}

// The words are what a person reads and what the design fixes.
func TestSpeedWords(t *testing.T) {
	got := fmt.Sprintf("%s|%s|%s", FastEnough, TooSlow, TooBusy)
	if got != "fast enough|too slow: stop|too busy to say: take all three again" {
		t.Error(got)
	}
}

func TestSpeed(t *testing.T) {
	over := math.Nextafter(6.4, 7) // just under 10 tokens a second
	under4 := math.Nextafter(4, 0)
	with := func(i int, run report.Run, runs []report.Run) []report.Run {
		runs[i] = run
		return runs
	}
	for _, c := range []struct {
		name string
		runs []report.Run
		want Decision
	}{
		{"all fast", threeRuns(1), FastEnough},
		{"all fast on a busy machine", threeRuns(50), FastEnough},
		{"exactly 10", with(0, slowAt(1, 6.4), threeRuns(1)), FastEnough},
		{"just under 10", with(0, slowAt(1, over), threeRuns(1)), TooSlow},
		{"slow in the middle run", with(1, slowAt(0, 7), threeRuns(1)), TooSlow},
		{"slow in the last run", with(2, slowAt(1, 7), threeRuns(1)), TooSlow},
		{"slow, load just under 4", with(0, slowAt(under4, 7), threeRuns(1)), TooSlow},
		{"slow, load exactly 4", with(0, slowAt(4, 7), threeRuns(1)), TooBusy},
		{"slow and busy, first of three", with(0, slowAt(9, 7), threeRuns(1)), TooBusy},
		{"slow and busy, last of three", with(2, slowAt(9, 7), threeRuns(1)), TooBusy},
		// An earlier try keeps deciding when it was slow on a quiet machine,
		// and does not when the machine was busy.
		{"an old slow quiet run", append(with(0, slowAt(1, 7), threeRuns(1)), threeRuns(1)...), TooSlow},
		{"an old slow busy try", append(with(0, slowAt(9, 7), threeRuns(9)), threeRuns(1)...), FastEnough},
		{"a new slow busy try", append(threeRuns(1), with(0, slowAt(9, 7), threeRuns(9))...), TooBusy},
		// Reading the question counts: 6.5 seconds in all, 5.5 after the first token.
		{"reading counts", with(0, slowAt(1, 6.5), threeRuns(1)), TooSlow},
		// The largest finite numbers are still numbers, not refused.
		{"the longest time", with(0, slowAt(1, math.MaxFloat64), threeRuns(1)), TooSlow},
		{"the highest load", threeRuns(math.MaxFloat64), FastEnough},
	} {
		got, err := Speed(speedReference16(), apart(c.runs))
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

// Each spoils one run; Speed must give no decision and name that run's file.
func TestSpeedRefuses(t *testing.T) {
	for _, c := range []struct {
		name, want string
		spoil      func(*report.Run)
	}{
		{"last 0", "last after 0", func(r *report.Run) { r.Answers[3].First, r.Answers[3].Last = 0, 0 }},
		{"last below 0", "last after -1", func(r *report.Run) { r.Answers[3].Last = -1 }},
		{"first below 0", "first token after -1", func(r *report.Run) { r.Answers[3].First = -1 }},
		{"first after last", "first token after 6 seconds and last after 5", func(r *report.Run) { r.Answers[3].First = 6 }},
		{"first not a number", "first token after NaN", func(r *report.Run) { r.Answers[3].First = math.NaN() }},
		{"last not a number", "last after NaN", func(r *report.Run) { r.Answers[3].Last = math.NaN() }},
		{"last endless", "question 4: not a finite time", func(r *report.Run) { r.Answers[3].Last = math.Inf(1) }},
		{"negative load", "a load of -1", func(r *report.Run) { r.Load = -1 }},
		{"load not a number", "a load of NaN", func(r *report.Run) { r.Load = math.NaN() }},
		{"endless load", "a load of +Inf", func(r *report.Run) { r.Load = math.Inf(1) }},
		{"2 threads", "2 threads, the speed rule is for 1", func(r *report.Run) { r.Threads = 2 }},
		{"0 threads", "0 threads", func(r *report.Run) { r.Threads = 0 }},
		{"another model", `it loaded the model "bbb"`, func(r *report.Run) { r.SHA256 = "bbb" }},
		{"15 answers", "15 answers, want 16", func(r *report.Run) { r.Answers = r.Answers[:15] }},
		{"17 answers", "17 answers, want 16", func(r *report.Run) { r.Answers = append(r.Answers, r.Answers[0]) }},
		{"63 tokens", "question 2: 63 tokens", func(r *report.Run) {
			r.Answers[1].Tokens, r.Answers[1].Fingerprints = r.Answers[1].Tokens[:63], r.Answers[1].Fingerprints[:63]
		}},
		{"65 tokens", "question 2: 65 tokens", func(r *report.Run) {
			r.Answers[1].Tokens = append(r.Answers[1].Tokens, 1)
			r.Answers[1].Fingerprints = append(r.Answers[1].Fingerprints, "0123456789abcdef")
		}},
		{"one wrong token", "question 16: token 64 is 9, want 1563", func(r *report.Run) { r.Answers[15].Tokens[63] = 9 }},
	} {
		for i, file := range []string{"speed-001.json: ", "speed-005.json: "} {
			runs := append(threeRuns(1), threeRuns(1)...)
			c.spoil(&runs[i*4])
			got, err := Speed(speedReference16(), apart(runs))
			says(t, c.name, err, file, c.want)
			if got != "" {
				t.Errorf("%s: judged %q although refused", c.name, got)
			}
		}
	}
}

// A refusal wins over a verdict: a folder with a bad run says nothing.
func TestSpeedRefusesBeforeItJudges(t *testing.T) {
	runs := threeRuns(1)
	runs[0] = slowAt(1, 7)
	runs[2].Threads = 4
	got, err := Speed(speedReference16(), runs)
	says(t, "slow, then bad", err, "speed-003.json: 4 threads")
	if got != "" {
		t.Errorf("judged %q", got)
	}
}

func TestSpeedRefusesTheWholeFolder(t *testing.T) {
	for _, n := range []int{0, 1, 2, 4, 5} {
		var runs []report.Run
		for range n {
			runs = append(runs, speedRunAt(1))
		}
		got, err := Speed(speedReference16(), apart(runs))
		says(t, "count", err, "runs, they come in threes")
		if got != "" {
			t.Errorf("%d runs: judged %q", n, got)
		}
	}
	// The tiny model has its own reference, and its runs would match it.
	fewer := speedReference16()
	fewer.Questions = fewer.Questions[:6]
	_, err := Speed(fewer, apart(threeRuns(1)))
	says(t, "6 questions", err, "16 questions of 64 tokens, the reference has 6")
	short := speedReference16()
	short.Questions[9].Answer = short.Questions[9].Answer[:24]
	_, err = Speed(short, apart(threeRuns(1)))
	says(t, "24 tokens", err, "answers of 64 tokens, question 10 of the reference has 24")
}

func TestSlowest(t *testing.T) {
	run := speedRunAt(1)
	run.Answers[2].Last, run.Answers[7].Last, run.Answers[9].Last = 6, 8, 8
	if question, speed := Slowest(run); question != 8 || speed != 8 {
		t.Errorf("question %d at %g", question, speed)
	}
	if name := SpeedFile(0) + " " + SpeedFile(11); name != "speed-001.json speed-012.json" {
		t.Error(name)
	}
}

// One slow answer on a quiet machine decides, whole threes or not: a try that
// was cut short must not hide it.
func TestSpeedSlowDecidesWhateverTheCount(t *testing.T) {
	for _, n := range []int{1, 2, 4, 5} {
		var runs []report.Run
		for range n - 1 {
			runs = append(runs, speedRunAt(1))
		}
		got, err := Speed(speedReference16(), apart(append(runs, slowAt(1, 9))))
		if err != nil || got != TooSlow {
			t.Errorf("%d runs: %q, %v", n, got, err)
		}
		// A busy machine's slow run decides nothing: the count is refused.
		got, err = Speed(speedReference16(), apart(append(runs, slowAt(4, 9))))
		says(t, "busy", err, "runs, they come in threes")
		if got != "" {
			t.Errorf("%d runs, busy: judged %q", n, got)
		}
	}
}

// Every pair is looked at, not only neighbours.
func TestSpeedRefusesCopies(t *testing.T) {
	for _, pair := range [][2]int{{0, 1}, {0, 2}, {1, 2}, {0, 5}, {4, 5}} {
		runs := apart(append(threeRuns(1), threeRuns(1)...))
		runs[pair[1]] = runs[pair[0]]
		got, err := Speed(speedReference16(), runs)
		says(t, "a copy", err, SpeedFile(pair[0])+" and "+SpeedFile(pair[1])+": every answer took the same time")
		if got != "" {
			t.Errorf("%v: judged %q", pair, got)
		}
	}
	// One time of one answer that differs, first or last, makes a run of its own.
	for _, spoil := range []func(a *report.Answer){
		func(a *report.Answer) { a.First = 0.5 },
		func(a *report.Answer) { a.Last = 4 },
	} {
		runs := []report.Run{speedRunAt(1), speedRunAt(1), speedRunAt(1)}
		runs = apart(runs)
		runs[1] = speedRunAt(1)
		runs[1].Answers[0] = runs[0].Answers[0]
		spoil(&runs[1].Answers[9])
		if got, err := Speed(speedReference16(), runs); err != nil || got != FastEnough {
			t.Errorf("%q, %v", got, err)
		}
	}
	// A slow quiet run decides even when it was copied.
	slow := slowAt(1, 9)
	if got, err := Speed(speedReference16(), []report.Run{slow, slow, slow}); err != nil || got != TooSlow {
		t.Errorf("a copied slow run: %q, %v", got, err)
	}
}

func TestDecided(t *testing.T) {
	fast := speedRunAt(1) // slowest answer after 5 seconds
	for _, c := range []struct {
		name     string
		decision Decision
		runs     []report.Run
		want     int
	}{
		// Too slow rests on the slowest quiet run, however old, not on a busy one.
		{"old quiet", TooSlow, []report.Run{slowAt(1, 9), slowAt(9, 20), fast, fast}, 0},
		{"the slowest quiet one", TooSlow, []report.Run{slowAt(1, 7), slowAt(9, 20), slowAt(3, 9)}, 2},
		{"busy one first", TooSlow, []report.Run{slowAt(4, 20), slowAt(1, 7)}, 1},
		// The others rest on the slowest of the last three.
		{"busy", TooBusy, []report.Run{slowAt(9, 30), fast, fast, fast, slowAt(9, 7), slowAt(9, 8)}, 5},
		{"fast", FastEnough, []report.Run{slowAt(9, 30), fast, fast, slowAt(1, 6), fast, fast}, 3},
		{"the last one", FastEnough, []report.Run{fast, fast, slowAt(1, 6)}, 2},
		{"a tie, the oldest", FastEnough, []report.Run{fast, slowAt(1, 6), slowAt(1, 6)}, 1},
	} {
		if got := Decided(c.decision, c.runs); got != c.want {
			t.Errorf("%s: run %d, want %d", c.name, got, c.want)
		}
	}
}
