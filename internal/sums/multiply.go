package sums

import (
	"fmt"
	"sync"
	"sync/atomic"
)

// piece is how many output numbers a thread takes at a time. It has no effect on
// any result: each output number is one Dot, made by one thread.
const piece = 16

// Multiply sets out[r][i] = Dot(row i of weights, in[r]) for every row r of the
// input and every output number i. All rows of in have one width, all rows of out
// one length, and weights holds that many rows of that width, one after another.
//
// The threads share out the output numbers, never the parts of one sum. They take
// pieces of them, whichever is free taking the next, and all have ended when
// Multiply returns.
func Multiply(weights []float32, in, out [][]float32, threads int) {
	outputs, width := check(weights, in, out, threads)
	var next atomic.Int64
	work := func() {
		for {
			from := int(next.Add(piece)) - piece
			if from >= outputs {
				return
			}
			// For each output number all rows of the input are done in turn, so
			// the weights are gone through once, however many rows there are.
			for i := from; i < min(from+piece, outputs); i++ {
				row := weights[i*width : (i+1)*width]
				for r := range in {
					out[r][i] = Dot(row, in[r])
				}
			}
		}
	}
	var others sync.WaitGroup
	for range threads - 1 {
		others.Go(work)
	}
	work()
	others.Wait()
}

// check panics on lengths that do not fit, here in the caller's goroutine and
// before any thread starts. It gives the number of outputs and the width of a row.
func check(weights []float32, in, out [][]float32, threads int) (outputs, width int) {
	if threads < 1 {
		panic(fmt.Sprintf("sums: Multiply with %d threads: want at least 1", threads))
	}
	if len(in) != len(out) {
		panic(fmt.Sprintf("sums: Multiply of %d rows into %d rows", len(in), len(out)))
	}
	if len(in) == 0 {
		return 0, 0
	}
	width, outputs = len(in[0]), len(out[0])
	for r := range in {
		if len(in[r]) != width || len(out[r]) != outputs {
			panic(fmt.Sprintf("sums: Multiply: row %d has %d numbers in and %d out, row 0 has %d and %d",
				r, len(in[r]), len(out[r]), width, outputs))
		}
	}
	if width%8 != 0 || len(weights) != outputs*width {
		panic(fmt.Sprintf("sums: Multiply of %d weights with rows of %d numbers into rows of %d: "+
			"want a width that is a multiple of 8 and %d weights", len(weights), width, outputs, outputs*width))
	}
	return outputs, width
}
