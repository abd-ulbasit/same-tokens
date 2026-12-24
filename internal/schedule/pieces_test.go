package schedule

// How a question is cut, how large the blocks are and how many threads work
// change nothing that is seen of it.

import (
	"math"
	"reflect"
	"testing"
)

// valueLine is one row of numbers inside the model, bit for bit.
type valueLine struct {
	position int
	part     string
	layer    int
	bits     []uint32
}

// watchEnds gives r a Watch for the positions the reference has layer values of,
// the end of the question and the last one read, and collects what it is given.
func watchEnds(r *Request, got *[]valueLine) {
	ends := map[int]bool{len(r.Question) - 1: true, len(r.Question) + r.Length - 2: true}
	r.Watch = func(position int) func(string, int, []float32) {
		if !ends[position] {
			return nil
		}
		return func(part string, layer int, numbers []float32) {
			line := valueLine{position: position, part: part, layer: layer}
			for _, x := range numbers {
				line.bits = append(line.bits, math.Float32bits(x))
			}
			*got = append(*got, line)
		}
	}
}

// Every answer is also held against "alone" by run, and all blocks are free
// after it. A block of 64 positions holds a whole question in one step.
func TestSameInAnyPieces(t *testing.T) {
	m := tiny(t)
	type way struct{ rows, size, threads int }
	var ways []way
	for _, rows := range []int{1, 3, 7, 0} {
		for _, size := range []int{1, 3, 16, 64} {
			ways = append(ways, way{rows, size, 1})
		}
	}
	for threads := 2; threads <= 8; threads++ {
		ways = append(ways, way{7, 3, threads})
	}
	for i, q := range tinyQuestions(t) {
		var first []valueLine
		for n, w := range ways {
			var values []valueLine
			r := requests(len(q.Answer), q.Prompt)
			watchEnds(&r[0], &values)
			got := run(t, m, pool(w.size, 256), Settings{Together: 1, Rows: w.rows, Threads: w.threads}, r)
			largest := 0
			for _, parts := range got.steps {
				largest = max(largest, parts[0].Rows)
			}
			want := min(len(q.Prompt), w.size)
			if w.rows > 0 {
				want = min(w.rows, want)
			}
			if largest != want {
				t.Errorf("question %d, %+v: largest step %d, want %d", i+1, w, largest, want)
			}
			if n == 0 {
				first = values
			} else if !reflect.DeepEqual(values, first) {
				t.Errorf("question %d, %+v: not the layer values of %+v", i+1, w, ways[0])
			}
		}
		if len(first) == 0 {
			t.Errorf("question %d: no layer values", i+1)
		}
	}
}

// 16 tokens and an answer of 1 read positions 0 to 15: one block of 16.
func TestTakesNoBlockTooMany(t *testing.T) {
	run(t, tiny(t), pool(16, 1), Settings{Together: 1, Threads: 1}, requests(1, tokens(1, 16)))
}

// The longest that fits: the last token needs no place of its own to be read.
func TestUpToTheLastPosition(t *testing.T) {
	got := run(t, tiny(t), pool(16, 16), Settings{Together: 1, Threads: 1}, requests(251, []int{1, 2, 3, 4, 5}))
	if n := len(got.answers[1].tokens); n != 251 {
		t.Errorf("%d tokens, want 251", n)
	}
}
