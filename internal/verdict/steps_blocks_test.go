package verdict

// The rule that there are not more blocks than there are.

import "testing"

// never is the log of an engine that gives no block two users: both questions
// calculate [1 2] themselves, the second one step later.
func never() handLog {
	return byHand(2, 2, 4, [][]int{{1, 2, 3}, {1, 2, 4}}, [][]int{{7, 8}, {9, 6}},
		step([3]int{1, 0, 2}), step([3]int{2, 0, 2}, [3]int{1, 2, 1}),
		step([3]int{1, 3, 1}, [3]int{2, 2, 1}), step([3]int{2, 3, 1}))
}

func TestStepsCountsBlocks(t *testing.T) {
	cases := []struct {
		name    string
		log     handLog
		blocks  int
		crowded int
		says    []string
	}{
		// Step 1 and 2: question 1's [1 2] and two row blocks; 2 shares it.
		{"shared, just enough", alike(), 3, 2, nil},
		{"shared, one too few", alike(), 2, 0, []string{"step 1: questions [1 2] read at least 3 blocks", "the 2 there are"}},
		{"shared, not crowded", alike(), 4, 0, nil},
		{"never shared, enough", never(), 4, 0, nil},
		{"never shared, one too few", never(), 3, 0, []string{"step 2: questions [1 2] read at least 4"}},
	}
	for _, c := range cases {
		c.log.run.Blocks = c.blocks
		seen := refuses(t, c.name, c.log, c.says...)
		if len(c.says) == 0 && seen.Crowded != c.crowded {
			t.Errorf("%s: %d crowded steps, want %d", c.name, seen.Crowded, c.crowded)
		}
	}
}

// Who misses a step may have been pushed out and have come back to share: its
// block and the other with the same beginning then count once.
func TestStepsCountsByBeginningAfterAMissedStep(t *testing.T) {
	h := never()
	h.run.Blocks = 3
	// Question 2 misses the step after it filled [1 2].
	h.run.Steps = [][][3]int{step([3]int{1, 0, 2}), step([3]int{2, 0, 2}), step([3]int{1, 2, 1}),
		step([3]int{1, 3, 1}, [3]int{2, 2, 1}), step([3]int{2, 3, 1})}
	h.count()
	refuses(t, "missed a step", h)
	h.run.Blocks = 2
	refuses(t, "missed a step, one block fewer", h, "read at least 3")
}

// Nobody shares, and every block is filled in two parts: it is still its own.
func TestStepsCountsABlockFilledInTwoParts(t *testing.T) {
	h := byHand(2, 2, 4, [][]int{{1, 2, 3}, {1, 2, 4}}, [][]int{{7, 8}, {9, 6}},
		step([3]int{1, 0, 1}), step([3]int{1, 1, 1}, [3]int{2, 0, 1}), step([3]int{1, 2, 1}, [3]int{2, 1, 1}),
		step([3]int{1, 3, 1}, [3]int{2, 2, 1}), step([3]int{2, 3, 1}))
	refuses(t, "enough blocks", h)
	h.run.Blocks = 3
	refuses(t, "one too few", h, "step 3: questions [1 2] read at least 4")
}

// Three questions read a finished block that none of them has to count for
// itself: it counts once. Two row blocks with the same tokens count twice: each
// is being filled, by its own request.
func TestStepsCountsOthersOnceAndRowBlocksEach(t *testing.T) {
	q := []int{1, 2, 3}
	h := byHand(2, 3, 4, [][]int{{1, 2, 5}, q, q, q}, [][]int{{7}, {9}, {9}, {9}},
		step([3]int{1, 0, 2}), step([3]int{1, 2, 1}), step([3]int{2, 2, 1}, [3]int{3, 2, 1}, [3]int{4, 2, 1}))
	refuses(t, "once", h)
	h.run.Blocks = 3
	refuses(t, "row blocks each", h, "read at least 4")
	// Filled whole in one step, two blocks with no label hold the same.
	full := byHand(2, 2, 2, [][]int{{1, 2}, {1, 2}}, [][]int{{7}, {7}}, step([3]int{1, 0, 2}, [3]int{2, 0, 2}))
	refuses(t, "two filled at once", full)
	full.run.Blocks = 1
	refuses(t, "two filled at once, one block", full, "read at least 2")
}

// Blocks of 16, the size of the real runs.
func TestStepsWithBlocksOf16(t *testing.T) {
	question := make([]int, 20)
	h := byHand(16, 2, 3, [][]int{question, question}, [][]int{{1}, {1}},
		step([3]int{1, 0, 16}), step([3]int{1, 16, 4}, [3]int{2, 16, 4}))
	seen := refuses(t, "as it is", h)
	if want := (Seen{Steps: 2, Rows: 24, PerStep: 1.5, Shared: 1, Crowded: 1}); seen != want {
		t.Errorf("seen %+v, want %+v", seen, want)
	}
	h.run.Steps[0][0][2], h.run.Steps[1][0] = 15, [3]int{1, 15, 1}
	h.count()
	refuses(t, "15 rows are no block", h, "jumps over positions 0 to 15")
}

// A row block that is full after this step has a beginning. A block that another
// question shared, with the same beginning, is not counted beside it.
func TestStepsCountsNothingBesideAFullRowBlock(t *testing.T) {
	h := byHand(2, 2, 2, [][]int{{1, 2}, {1, 2}, {1, 2, 3}}, [][]int{{7}, {7}, {9}},
		step([3]int{1, 0, 2}), step([3]int{2, 0, 2}, [3]int{3, 2, 1}))
	refuses(t, "beside a full row block", h)
}

// A row block one row short of full has no beginning yet: the shared block with
// the tokens it will have is another one.
func TestStepsCountsABlockBesideARowBlockOneRowShort(t *testing.T) {
	h := byHand(2, 2, 3, [][]int{{1, 2}, {1, 2}, {1, 2, 3}}, [][]int{{7}, {7}, {9}},
		step([3]int{1, 0, 2}), step([3]int{2, 0, 1}, [3]int{3, 2, 1}), step([3]int{2, 1, 1}))
	refuses(t, "enough blocks", h)
	h.run.Blocks = 2
	refuses(t, "one too few", h, "read at least 3")
}
