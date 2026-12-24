package verdict

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// A hand-made log: what was asked, and a run with the answers given to it. The
// totals are counted from the steps, so that a case changes only what it is about.
type handLog struct {
	asked Asked
	run   report.Run
}

func byHand(positions, together, blocks int, questions, answers [][]int, steps ...[][3]int) handLog {
	h := handLog{
		asked: Asked{Questions: questions, Positions: positions, Arrives: make([]int, len(questions))},
		run:   report.Run{Together: together, Blocks: blocks},
	}
	for _, tokens := range answers {
		h.asked.Lengths = append(h.asked.Lengths, len(tokens))
		h.run.Answers = append(h.run.Answers, report.Answer{Tokens: tokens, Fingerprints: make([]string, len(tokens))})
	}
	h.run.Steps = steps
	h.count()
	return h
}

func (h *handLog) count() {
	h.run.Counted, h.run.LargestStep = report.Counted{}, 0
	for _, parts := range h.run.Steps {
		rows := 0
		for _, part := range parts {
			rows += part[2]
		}
		if len(parts) > 0 {
			h.run.Counted.Steps++
		}
		h.run.Counted.Rows += rows
		h.run.LargestStep = max(h.run.LargestStep, rows)
	}
}

func step(parts ...[3]int) [][3]int { return parts }

// alike is a true log with blocks of 2 positions: two questions that begin alike.
// The second waits in step 0 for the block the first is filling, then shares it.
func alike() handLog {
	return byHand(2, 2, 4, [][]int{{1, 2, 3}, {1, 2, 4}}, [][]int{{7, 8}, {9, 6}},
		step([3]int{1, 0, 2}),
		step([3]int{1, 2, 1}, [3]int{2, 2, 1}),
		step([3]int{1, 3, 1}, [3]int{2, 3, 1}))
}

// refuses runs Steps and wants an error that says each of the texts, or, with no
// text, none.
func refuses(t *testing.T, name string, h handLog, says ...string) Seen {
	t.Helper()
	seen, err := Steps(h.asked, h.run)
	switch {
	case len(says) == 0 && err != nil:
		t.Errorf("%s: refused: %v", name, err)
	case len(says) > 0 && err == nil:
		t.Errorf("%s: taken, want an error that says %q", name, says)
	}
	for _, text := range says {
		if err != nil && !strings.Contains(err.Error(), text) {
			t.Errorf("%s: error %q, want it to say %q", name, err, text)
		}
	}
	return seen
}

func TestStepsOfATrueLog(t *testing.T) {
	seen := refuses(t, "alike", alike())
	want := Seen{Steps: 3, Rows: 6, PerStep: 5.0 / 3, Shared: 1}
	if seen != want {
		t.Errorf("seen %+v, want %+v", seen, want)
	}
}

type change struct {
	name   string
	change func(h *handLog)
	says   []string // none: the log can still be true
}

func changes(t *testing.T, base func() handLog, cases []change) {
	t.Helper()
	for _, c := range cases {
		h := base()
		c.change(&h)
		refuses(t, c.name, h, c.says...)
	}
}

func TestStepsOfWhatWasAsked(t *testing.T) {
	changes(t, alike, []change{
		{"no positions", func(h *handLog) { h.asked.Positions = 0 }, []string{"0 positions per block"}},
		{"no questions", func(h *handLog) { h.asked.Questions = nil }, []string{"0 questions with 2 positions per block: want at least 1"}},
		{"a length too few", func(h *handLog) { h.asked.Lengths = []int{2} }, []string{"1 lengths"}},
		{"an arrival too few", func(h *handLog) { h.asked.Arrives = []int{0} }, []string{"1 arrivals"}},
		{"an answer too few", func(h *handLog) { h.run.Answers = h.run.Answers[:1] }, []string{"1 answers"}},
		{"an empty question", func(h *handLog) { h.asked.Questions[1] = nil }, []string{"question 2 has 0 tokens"}},
		{"a length of 0", func(h *handLog) { h.asked.Lengths[1] = 0 }, []string{"question 2", "length of 0"}},
		{"a token too few", func(h *handLog) { h.run.Answers[1].Tokens = []int{9} }, []string{"question 2 has 1 tokens", "want 2"}},
		{"a token too many", func(h *handLog) { h.run.Answers[1].Tokens = []int{9, 6, 6} }, []string{"question 2 has 3 tokens"}},
		{"a fingerprint too few", func(h *handLog) { h.run.Answers[0].Fingerprints = []string{""} }, []string{"question 1", "1 fingerprints"}},
	})
}

// The end of a block counts from its start, not from where the part starts.
func TestStepsOfAPartOverTheEndFromInside(t *testing.T) {
	refuses(t, "from inside", byHand(2, 1, 4, [][]int{{1, 2, 3, 4}}, [][]int{{7}},
		step([3]int{1, 0, 1}), step([3]int{1, 1, 2}), step([3]int{1, 3, 1})),
		"step 1: question 1: 2 rows from position 1", "one block of 2")
}

func TestStepsAtTheSmallestSizes(t *testing.T) {
	refuses(t, "one position per block", byHand(1, 1, 2, [][]int{{1}}, [][]int{{7}}, step([3]int{1, 0, 1})))
	refuses(t, "no steps at all", byHand(2, 1, 2, [][]int{{1}}, [][]int{{7}}), "the log ends after 0 steps")
}

func TestStepsOfAStep(t *testing.T) {
	changes(t, alike, []change{
		{"question 0", func(h *handLog) { h.run.Steps[1][1][0] = 0 }, []string{"step 1: question 0, want 1 to 2"}},
		{"question 3", func(h *handLog) { h.run.Steps[1][1][0] = 3 }, []string{"step 1: question 3"}},
		{"twice", func(h *handLog) { h.run.Steps[1][1][0] = 1 }, []string{"step 1: question 1 is there twice"}},
		{"one too many together", func(h *handLog) { h.run.Together = 1 }, []string{"step 1: 2 questions, want at most 1"}},
		{"no rows", func(h *handLog) { h.run.Steps[1][1][2] = 0; h.count() }, []string{"step 1: question 2: 0 rows"}},
		{"before position 0", func(h *handLog) { h.run.Steps[0][0][1] = -1 }, []string{"from position -1"}},
		{"over a block", func(h *handLog) { h.run.Steps[0][0][2] = 3; h.count() },
			[]string{"step 0: question 1: 3 rows from position 0", "one block of 2"}},
		{"largest step too small", func(h *handLog) { h.run.LargestStep = 1 }, []string{"largest_step 1", "are 2"}},
		{"largest step too large", func(h *handLog) { h.run.LargestStep = 3 }, []string{"largest_step 3", "are 2"}},
		{"a step too few counted", func(h *handLog) { h.run.Counted.Steps = 2 }, []string{"counted 2 steps and 6 rows", "3 and 6"}},
		{"a step too many counted", func(h *handLog) { h.run.Counted.Steps = 4 }, []string{"counted 4 steps"}},
		{"a row too few counted", func(h *handLog) { h.run.Counted.Rows = 5 }, []string{"and 5 rows"}},
		{"a row too many counted", func(h *handLog) { h.run.Counted.Rows = 7 }, []string{"and 7 rows"}},
	})
}

// late is alike() after an empty step at the start, while nobody had arrived: the
// first question arrives at step 1, the second at step 2.
func late() handLog {
	h := alike()
	h.asked.Arrives = []int{1, 2}
	h.run.Steps = append([][][3]int{nil}, h.run.Steps...)
	h.count()
	return h
}

func TestStepsOfWhenAQuestionIsThere(t *testing.T) {
	changes(t, late, []change{
		{"as it is", func(*handLog) {}, nil},
		{"empty after the end", func(h *handLog) { h.run.Steps = append(h.run.Steps, nil) }, nil},
		{"empty while one waits", func(h *handLog) { h.asked.Arrives[0] = 0 },
			[]string{"step 0 is empty: question 1 has arrived"}},
		{"empty in the middle", func(h *handLog) { h.run.Steps = slices.Insert(h.run.Steps, 3, step()) },
			[]string{"step 3 is empty"}},
		{"before it arrives", func(h *handLog) { h.asked.Arrives[1] = 3 },
			[]string{"step 2: question 2 is there, want not before step 3"}},
		{"after its last row", func(h *handLog) {
			h.run.Steps = append(h.run.Steps, step([3]int{1, 3, 1}))
			h.count()
		}, []string{"step 4: question 1 had its last row, at position 3"}},
		{"its last row missing", func(h *handLog) {
			h.run.Steps[3] = h.run.Steps[3][:1]
			h.count()
		}, []string{"question 2 is at position 3, want rows up to position 3"}},
	})
}

// alone is a true log of the two questions, each alone.
func alone() handLog {
	return byHand(2, 0, 0, [][]int{{1, 2, 3}, {1, 2, 4}}, [][]int{{7, 8}, {9, 6}},
		step([3]int{1, 0, 2}), step([3]int{1, 2, 1}), step([3]int{1, 3, 1}),
		step([3]int{2, 0, 2}), step([3]int{2, 2, 1}), step([3]int{2, 3, 1}))
}

func TestStepsOfARunAlone(t *testing.T) {
	seen := refuses(t, "alone", alone())
	if want := (Seen{Steps: 6, Rows: 8, PerStep: 1}); seen != want {
		t.Errorf("seen %+v, want %+v", seen, want)
	}
	changes(t, alone, []change{
		{"arrivals do not count", func(h *handLog) { h.asked.Arrives = []int{9, 9} }, nil},
		{"no arrivals at all", func(h *handLog) { h.asked.Arrives = nil }, nil},
		{"two in a step", func(h *handLog) { h.run.Steps[0] = step([3]int{1, 0, 2}, [3]int{2, 0, 2}); h.count() },
			[]string{"step 0: 2 questions in a run alone"}},
		{"an empty step", func(h *handLog) { h.run.Steps = append(h.run.Steps, nil) },
			[]string{"step 6: 0 questions in a run alone"}},
		{"the second before the first", func(h *handLog) { h.run.Steps[0] = step([3]int{2, 0, 2}) },
			[]string{"step 0: question 2 in a run alone, want question 1 finished first"}},
		{"in between", func(h *handLog) { h.run.Steps[2], h.run.Steps[3] = h.run.Steps[3], h.run.Steps[2] },
			[]string{"step 2: question 2 in a run alone"}},
		{"a jump", func(h *handLog) { h.run.Steps = slices.Delete(h.run.Steps, 3, 4); h.count() },
			[]string{"step 3: question 2 goes on at position 2, want 0"}},
	})
}

func TestStepsOfWhereAPartStarts(t *testing.T) {
	one := func() handLog {
		return byHand(3, 1, 4, [][]int{{5}}, [][]int{{6, 7, 8, 9}},
			step([3]int{1, 0, 1}), step([3]int{1, 1, 1}), step([3]int{1, 2, 1}), step([3]int{1, 3, 1}))
	}
	changes(t, one, []change{
		{"as it is", func(*handLog) {}, nil},
		{"a row of a token not chosen yet", func(h *handLog) { h.run.Steps[0][0][2] = 2; h.count() },
			[]string{"step 0: question 1: 2 rows from position 0", "want none after position 0"}},
		{"one token further on", func(h *handLog) { h.run.Steps[1][0][2] = 2; h.count() },
			[]string{"step 1: question 1: 2 rows from position 1", "want none after position 1"}},
		{"a jump into a block", func(h *handLog) { h.run.Steps[2][0][1] = 1 },
			[]string{"step 2: question 1 goes on at position 1, want 2", "block of 3"}},
		{"nobody had the block", func(h *handLog) { h.run.Steps = h.run.Steps[3:]; h.count() },
			[]string{"1 rows from position 3", "want none after position 0"}},
	})
}

// shared is a log with blocks of 2 in which the second question jumps, in step
// 1, to position 4: over two blocks the first filled in step 0 and before.
func shared() handLog {
	return byHand(2, 2, 8, [][]int{{1, 2, 3, 4, 5}, {1, 2, 3, 4, 6}}, [][]int{{7}, {9}},
		step([3]int{1, 0, 2}), step([3]int{1, 2, 2}), step([3]int{2, 4, 1}, [3]int{1, 4, 1}))
}

func TestStepsOfWhatIsJumpedOver(t *testing.T) {
	seen := refuses(t, "shared", shared())
	if want := (Seen{Steps: 3, Rows: 6, PerStep: 4.0 / 3, Shared: 2}); seen != want {
		t.Errorf("seen %+v, want %+v", seen, want)
	}
	changes(t, shared, []change{
		{"calculated in the same step", func(h *handLog) {
			h.run.Steps = [][][3]int{step([3]int{1, 0, 2}), step([3]int{1, 2, 2}, [3]int{2, 4, 1}), step([3]int{1, 4, 1})}
			h.count()
		}, []string{"step 1: question 2 jumps over positions 2 to 3", "tokens from 0 to 3"}},
		{"calculated only in part", func(h *handLog) {
			h.run.Steps = [][][3]int{step([3]int{1, 0, 2}), step([3]int{1, 2, 1}), step([3]int{2, 4, 1}, [3]int{1, 3, 1}), step([3]int{1, 4, 1})}
			h.count()
		}, []string{"jumps over positions 2 to 3"}},
		{"another first token", func(h *handLog) { h.asked.Questions[1][0] = 8 },
			[]string{"step 2: question 2 jumps over positions 0 to 1", "from 0 to 1"}},
		{"another token in the second block", func(h *handLog) { h.asked.Questions[1][3] = 8 },
			[]string{"jumps over positions 2 to 3"}},
		// It calculated its own first block. The second holds the same two tokens as the other's, behind another beginning.
		{"the same block behind another beginning", func(h *handLog) {
			h.asked.Questions[1] = []int{8, 9, 3, 4, 6}
			h.run.Steps[0] = step([3]int{1, 0, 2}, [3]int{2, 0, 2})
			h.count()
		}, []string{"step 2: question 2 jumps over positions 2 to 3", "tokens from 0 to 3"}},
	})
}

// back is a log with blocks of 2 in which one question loses its blocks after
// its first token and finds the first of them again. In step 3 it has no row:
// the other question, of one row, has it.
func back(resume [3]int, more ...[][3]int) handLog {
	steps := [][][3]int{step([3]int{1, 0, 2}), step([3]int{1, 2, 1}), step([3]int{1, 3, 1}), step([3]int{2, 0, 1}), step(resume)}
	return byHand(2, 2, 8, [][]int{{1, 2, 3}, {9}}, [][]int{{7, 8, 9}, {1}}, append(steps, more...)...)
}

func TestStepsOfAPushOut(t *testing.T) {
	// Back to 0: nothing is jumped over, all four rows are calculated again.
	seen := refuses(t, "back to 0", back([3]int{1, 0, 2}, step([3]int{1, 2, 2}), step([3]int{1, 4, 1})))
	if want := (Seen{Steps: 7, Rows: 10, PerStep: 1, Pushed: 1, PushedInAnswer: 1, Again: 4}); seen != want {
		t.Errorf("back to 0: seen %+v, want %+v", seen, want)
	}
	// Back to 2: it finds its first block, which it filled itself.
	seen = refuses(t, "back to 2", back([3]int{1, 2, 2}, step([3]int{1, 4, 1})))
	if want := (Seen{Steps: 6, Rows: 8, PerStep: 1, Found: 1, Pushed: 1, PushedInAnswer: 1, Again: 2}); seen != want {
		t.Errorf("back to 2: seen %+v, want %+v", seen, want)
	}
	// The first token is known from the row at the question's last token on: a
	// push-out right after that row is one in the answer.
	seen = refuses(t, "right after the first token", byHand(2, 2, 8, [][]int{{1, 2, 3}, {9}}, [][]int{{7, 8, 9}, {1}},
		step([3]int{1, 0, 2}), step([3]int{1, 2, 1}), step([3]int{2, 0, 1}),
		step([3]int{1, 0, 2}), step([3]int{1, 2, 2}), step([3]int{1, 4, 1})))
	if seen.PushedInAnswer != 1 {
		t.Errorf("right after the first token: seen %+v, want 1 push-out in an answer", seen)
	}
	// From the middle of a block forward: lost too, and before the first token.
	ahead := byHand(2, 2, 8, [][]int{{1, 2, 3, 4, 5}, {1, 2, 3, 4, 6}}, [][]int{{7}, {9}},
		step([3]int{2, 0, 1}), step([3]int{1, 0, 2}), step([3]int{1, 2, 2}), step([3]int{2, 4, 1}, [3]int{1, 4, 1}))
	seen = refuses(t, "from mid-block", ahead)
	if want := (Seen{Steps: 4, Rows: 7, PerStep: 5.0 / 4, Shared: 2, Pushed: 1}); seen != want {
		t.Errorf("from mid-block: seen %+v, want %+v", seen, want)
	}
	// From the middle of a block, what lies before must still be there.
	ahead.run.Steps = append(ahead.run.Steps[:2], step([3]int{2, 4, 1}))
	ahead.count()
	refuses(t, "to a block nobody calculated", ahead, "jumps over positions 2 to 3")
}

// A question that had a row in the step just before cannot have been pushed out.
// Without this rule a made-up push-out passes: an answer that only calculates its
// block again, with blocks enough for everybody.
func TestStepsRefusesAPushOutWithoutAMissedStep(t *testing.T) {
	h := back([3]int{1, 2, 1}, step([3]int{1, 3, 1}), step([3]int{1, 4, 1}))
	h.run.Steps = slices.Delete(h.run.Steps, 3, 4)
	h.run.Steps = append(h.run.Steps, step([3]int{2, 0, 1}))
	h.count()
	refuses(t, "made up", h, "step 3: question 1", "no row in step 2")
}

// Positions near the largest int must be refused, not overflow.
func TestStepsOfAHugePosition(t *testing.T) {
	h := byHand(16, 1, 4, [][]int{{5}}, [][]int{{6}}, step([3]int{1, math.MaxInt - 15, 16}))
	refuses(t, "huge", h, "step 0: question 1: 16 rows from position")
}
