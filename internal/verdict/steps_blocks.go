// Not more blocks than there are.
//
// All questions of a step are calculated in one go, so all the blocks they read
// are held at that moment, and there are only Blocks of them. The log does not
// say which block is which. So the judge counts the fewest there can have been:
// a count that is too high refuses a true run.
//
// Take blocks of 2 positions, the questions [5 6 9] and [5 6 7], and a step in
// which each has its row at position 2. Each reads two blocks: the one with
// [5 6] and the one its row lies in.
//
//   - The block a row lies in is being filled, and only its own request holds it:
//     it counts for itself, always. Here that makes 2.
//   - If question 1 calculated [5 6] itself and had a part in every step since,
//     it still has that very block: nobody can have taken it away. It counts for
//     itself. That makes 3.
//   - Question 2 shared [5 6], or so it may have. Its block with [5 6] may be the
//     one counted already, so it adds nothing: 3, though the two read 4.
//
// If both had calculated [5 6] themselves and never missed a step, they hold two
// blocks with the same tokens, and the count is 4. Without this an engine that
// never gives a block two users would pass, saying it has fewer blocks than it
// has.
//
// A question that missed a step may have been pushed out, unseen, and have come
// back to share the block of another. So its blocks count by their beginning:
// all with equal beginnings once together.

package verdict

import "fmt"

// blocks refuses a step that must have held more blocks than there are, and
// counts the step as crowded if its questions read more, one by one, than that:
// then two of them read the same block. Alone, each question has blocks of its
// own, and there is nothing to count.
func (w *walk) blocks(step int, parts [][3]int) error {
	if w.run.Together == 0 {
		return nil
	}
	size := w.asked.Positions
	counted, read := 0, 0
	// The beginnings of the blocks counted for themselves, and of the others.
	own, others := map[string]bool{}, map[string]bool{}
	for _, part := range parts {
		q, position, rows := w.questions[part[0]-1], part[1], part[2]
		last := position / size // the block the rows lie in
		read += last + 1
		for block := 0; block <= last; block++ {
			end := (block + 1) * size
			if block < last && !q.held[block] {
				others[q.beginning(end)] = true
				continue
			}
			counted++
			// A block that is not full yet has no beginning others can read.
			if end <= position+rows {
				own[q.beginning(end)] = true
			}
		}
	}
	for beginning := range others {
		if !own[beginning] {
			counted++
		}
	}
	if counted > w.run.Blocks {
		return fmt.Errorf("step %d: questions %v read at least %d blocks, want at most the %d there are",
			step, questionsOf(parts), counted, w.run.Blocks)
	}
	if read > w.run.Blocks {
		w.seen.Crowded++
	}
	return nil
}

func questionsOf(parts [][3]int) []int {
	var questions []int
	for _, part := range parts {
		questions = append(questions, part[0])
	}
	return questions
}
