package schedule

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/answer"
)

// The first line by hand of the design. In step 2 the second pushes itself out,
// and the third must have no row in that step.
func TestSecondPushesItselfOut(t *testing.T) {
	got := run(t, tiny(t), pool(2, 2), Settings{Together: 8, Threads: 1}, []Request{
		{ID: 1, Question: []int{20}, Length: 2},
		{ID: 2, Question: []int{1, 2}, Length: 2},
		{ID: 3, Question: []int{22}, Length: 1},
	})
	sameSteps(t, got.steps, [][]Part{
		{{1, 0, 1}, {2, 0, 2}},
		{{1, 1, 1}},
		{{2, 0, 2}, {3, 0, 1}},
		{{2, 2, 1}},
	})
}

// The second line by hand. The fourth runs, waits for the second and holds
// nothing. In step 2 the third pushes it out, and then itself too.
func TestPushOutOfOneThatHoldsNothing(t *testing.T) {
	got := run(t, tiny(t), pool(2, 5), Settings{Together: 8, Threads: 1}, []Request{
		{ID: 1, Question: []int{20, 2, 3}, Length: 1},
		{ID: 2, Question: []int{1, 2, 3}, Length: 2},
		{ID: 3, Question: []int{22, 2}, Length: 3},
		{ID: 4, Question: []int{1, 2, 3}, Length: 1},
	})
	sameSteps(t, got.steps, [][]Part{
		{{1, 0, 2}, {2, 0, 2}, {3, 0, 2}},
		{{1, 2, 1}, {2, 2, 1}},
		{{2, 3, 1}, {3, 0, 2}, {4, 2, 1}},
		{{3, 2, 1}},
		{{3, 3, 1}},
	})
}

// A question of exactly two blocks, asked twice. The second waits while the
// first block is filled, shares it, and calculates the second block itself,
// because the scores of its last token are wanted.
func TestExactlyTwoBlocksTwice(t *testing.T) {
	q := tokens(3, 32)
	got := run(t, tiny(t), pool(16, 8), Settings{Together: 8, Threads: 1}, requests(2, q, q))
	sameSteps(t, got.steps, [][]Part{
		{{1, 0, 16}},
		{{1, 16, 16}, {2, 16, 16}},
		{{1, 32, 1}, {2, 32, 1}},
	})
}

// Nobody starts before one that came earlier, also when it would fit: in the
// first three steps one block is free, too few for the second and enough for the
// third.
func TestNobodyOvertakes(t *testing.T) {
	r := requests(1, []int{1}, []int{2, 3, 4}, []int{5})
	r[0].Length = 3
	got := run(t, tiny(t), pool(2, 2), Settings{Together: 8, Threads: 1}, r)
	sameSteps(t, got.steps, [][]Part{
		{{1, 0, 1}},
		{{1, 1, 1}},
		{{1, 2, 1}},
		{{2, 0, 2}, {3, 0, 1}},
		{{2, 2, 1}},
	})
}

func TestNoMoreAtOnceThanTogether(t *testing.T) {
	got := run(t, tiny(t), pool(16, 8), Settings{Together: 2, Threads: 1},
		requests(2, []int{1}, []int{2}, []int{3}))
	sameSteps(t, got.steps, [][]Part{
		{{1, 0, 1}, {2, 0, 1}},
		{{1, 1, 1}, {2, 1, 1}},
		{{3, 0, 1}},
		{{3, 1, 1}},
	})
}

// A request that is finished is no longer counted as running. Else the third
// would take the finished one's place without being asked whether it fits.
func TestFinishedOneNoLongerRuns(t *testing.T) {
	r := requests(1, []int{1}, []int{2}, []int{3, 4, 5, 6, 7})
	r[1].Length = 4
	got := run(t, tiny(t), pool(2, 3), Settings{Together: 8, Threads: 1}, r)
	sameSteps(t, got.steps, [][]Part{
		{{1, 0, 1}, {2, 0, 1}},
		{{2, 1, 1}},
		{{2, 2, 1}},
		{{2, 3, 1}},
		{{3, 0, 2}},
		{{3, 2, 2}},
		{{3, 4, 1}},
	})
}

// One that waits for a block holds up nobody behind it.
func TestOneThatWaitsIsPassedOver(t *testing.T) {
	got := run(t, tiny(t), pool(2, 8), Settings{Together: 8, Threads: 1},
		requests(1, []int{1, 2, 3}, []int{1, 2, 4}, []int{9}))
	sameSteps(t, got.steps, [][]Part{
		{{1, 0, 2}, {3, 0, 1}},
		{{1, 2, 1}, {2, 2, 1}},
	})
}

// Questions that are cut from one array: the answer of one must not be written
// over the question of another.
func TestQuestionsOfOneArray(t *testing.T) {
	all := tokens(3, 20)
	got := run(t, tiny(t), pool(16, 8), Settings{Together: 8, Threads: 1},
		requests(4, all[:5], all[:9], all[:20]))
	if !slices.Equal(all, tokens(3, 20)) {
		t.Errorf("the line changed its caller's array: %v after %v", all, got.steps)
	}
}

// A step has no more rows than Rows says: a part is cut, and who gets no room
// does not start.
func TestRowLimit(t *testing.T) {
	two := requests(2, tokens(1, 3), tokens(2, 3))
	got := run(t, tiny(t), pool(16, 8), Settings{Together: 8, Rows: 4, Threads: 1}, two)
	sameSteps(t, got.steps, [][]Part{
		{{1, 0, 3}, {2, 0, 1}},
		{{1, 3, 1}, {2, 1, 2}},
		{{2, 3, 1}},
	})
	got = run(t, tiny(t), pool(16, 8), Settings{Together: 8, Rows: 1, Threads: 1}, two)
	sameSteps(t, got.steps, [][]Part{
		{{1, 0, 1}}, {{1, 1, 1}}, {{1, 2, 1}}, {{1, 3, 1}},
		{{2, 0, 1}}, {{2, 1, 1}}, {{2, 2, 1}}, {{2, 3, 1}},
	})
}

// One request alone gives what internal/answer gives today.
func TestOneAloneIsAsAnswer(t *testing.T) {
	text, err := os.ReadFile("../../reference/tiny/tokens.json")
	var file struct {
		Questions []struct{ Prompt, Answer []int }
	}
	if err == nil {
		err = json.Unmarshal(text, &file)
	}
	if err != nil || len(file.Questions) != 6 {
		t.Fatalf("%d tiny questions, %v", len(file.Questions), err)
	}
	m := tiny(t)
	for i, q := range file.Questions {
		want, err := answer.Run(m, pool(16, 16), q.Prompt, answer.Settings{Length: len(q.Answer), Threads: 1})
		if err != nil {
			t.Fatal(err)
		}
		got := run(t, m, pool(16, 16), Settings{Together: 8, Threads: 1}, requests(len(q.Answer), q.Prompt))
		a := got.answers[1]
		if !slices.Equal(a.tokens, q.Answer) || !slices.Equal(a.tokens, want.Tokens) ||
			!slices.Equal(a.fingerprints, want.Fingerprints) {
			t.Errorf("question %d: tokens %v, answer gives %v", i+1, a.tokens, want.Tokens)
		}
	}
}

// Four questions behind a common beginning of two blocks: three of them calculate
// neither of the two.
func TestCommonBeginningIsShared(t *testing.T) {
	var questions [][]int
	for i := range 4 {
		questions = append(questions, append(tokens(5, 32), tokens(11+i, 5)...))
	}
	got := run(t, tiny(t), pool(16, 32), Settings{Together: 8, Threads: 2}, requests(4, questions...))
	if got.shared != 6 || got.pushed != 0 {
		t.Errorf("%d blocks shared and %d push-outs, want 6 and 0: %v", got.shared, got.pushed, got.steps)
	}
}

// With too few blocks requests are pushed out, also in the middle of an answer.
// run holds every fingerprint against alone.
func TestPushedOutInTheAnswer(t *testing.T) {
	got := run(t, tiny(t), pool(4, 10), Settings{Together: 8, Threads: 1},
		requests(20, tokens(1, 6), tokens(2, 9), tokens(3, 5), tokens(1, 6)))
	if got.pushedInAnswer == 0 {
		t.Errorf("nobody was pushed out in an answer: %v", got.steps)
	}
}

// Watch is asked for every row, and again when a position is read again.
func TestWatchIsAskedForEveryRow(t *testing.T) {
	asked, parts := map[int]int{}, map[int]int{}
	r := requests(2, []int{1}, []int{1, 2}, []int{22})
	r[2].Length = 1
	r[0].Watch = func(int) func(string, int, []float32) { return nil }
	r[1].Watch = func(position int) func(string, int, []float32) {
		asked[position]++
		return func(part string, _ int, _ []float32) {
			if part == "scores" {
				parts[position]++
			}
		}
	}
	run(t, tiny(t), pool(2, 2), Settings{Together: 8, Threads: 1}, r)
	// Positions 0 and 1 are read twice, as TestSecondPushesItselfOut shows. The
	// second time position 1 is no longer the last known token: no scores there.
	if want := (map[int]int{0: 2, 1: 2, 2: 1}); !reflect.DeepEqual(asked, want) {
		t.Errorf("asked %v, want %v", asked, want)
	}
	if want := (map[int]int{1: 1, 2: 1}); !reflect.DeepEqual(parts, want) {
		t.Errorf("scores of positions %v, want %v", parts, want)
	}
}

// A request that needs every block is answered.
func TestEveryBlock(t *testing.T) {
	run(t, tiny(t), pool(2, 3), Settings{Together: 8, Threads: 1}, requests(4, []int{1, 2, 3}))
}
