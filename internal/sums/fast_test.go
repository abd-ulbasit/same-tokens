package sums

import (
	"fmt"
	"math"
	"math/rand/v2"
	"runtime"
	"testing"
)

// twoTotals is one row of MultiplyFast's group of four as the design says it, as
// plainly as it can be written.
func twoTotals(a, b []float32) float32 {
	var total [2]float32
	for i := range a {
		total[i%2] += float32(a[i] * b[i])
	}
	return total[0] + total[1]
}

// The weights are all ones, so an output is the row's numbers added up. Rows of
// the input are alike: what one gives depends on its place in in.
func TestMultiplyFastByHand(t *testing.T) {
	// The two ones are at odd places, so they meet in total 1 before they reach
	// big: big + 2. Dot takes them to big one at a time, and both are lost.
	row := []float32{big, 1, 0, 1, 0, 0, 0, 0}
	in := [][]float32{row, row, row, row, row}
	out := rows(5, 1, func() []float32 { return ones(1) })
	MultiplyFast(ones(8), in, out, 1)
	// Four rows are a group. The fifth is left over.
	same(t, []float32{out[0][0], out[1][0], out[2][0], out[3][0], out[4][0]},
		[]float32{big + 2, big + 2, big + 2, big + 2, big})

	// 1*1 + 2*1 + ... + 8*1 = 36, and twice that. Nothing is lost here.
	weights := append(ones(8), 2, 2, 2, 2, 2, 2, 2, 2)
	count := []float32{1, 2, 3, 4, 5, 6, 7, 8}
	out = rows(4, 2, func() []float32 { return ones(2) })
	MultiplyFast(weights, [][]float32{count, ones(8), count, ones(8)}, out, 1)
	for r, want := range [][]float32{{36, 72}, {8, 16}, {36, 72}, {8, 16}} {
		same(t, out[r], want)
	}
	MultiplyFast(weights, nil, nil, 4) // no rows: nothing to do
}

// MultiplyFast is a right sum in another order. The yardstick is the sum in 64
// bits, whose own error is far below that of 32 bits.
//
// The limit: a sum of n products in 32 bits, added in any order, is off by at most
// about n * 2^-24 * (the sum of the sizes of the products). That is the usual
// bound for rounding (Higham, Accuracy and Stability of Numerical Algorithms,
// chapter 3), with 1% to spare for the terms it leaves out. So a failure is a
// wrong sum, not bad luck with the numbers.
func TestMultiplyFastNear(t *testing.T) {
	r := random(t)
	const width, outputs = 576, 50
	weights := numbers(r, outputs*width)
	in := rows(9, width, func() []float32 { return numbers(r, width) })
	out := rows(9, outputs, func() []float32 { return numbers(r, outputs) })
	MultiplyFast(weights, in, out, 3)
	for row := range out {
		for i, got := range out[row] {
			var sum, sizes float64
			for k, w := range weights[i*width : (i+1)*width] {
				product := float64(w) * float64(in[row][k])
				sum += product
				sizes += math.Abs(product)
			}
			limit := 1.01 * width * 0x1p-24 * sizes
			if off := math.Abs(float64(got) - sum); off > limit {
				t.Fatalf("out[%d][%d] is %v, the sum in 64 bits is %v: off by %v, limit %v",
					row, i, got, sum, off, limit)
			}
		}
	}
}

// This is what rule 1 forbids, and what MultiplyFast is for: the bits of one row's
// result depend on how many rows are served with it. The same row, with the same
// weights, gives other bits when three more rows make a group of four with it than
// when it is left over. Which rows they are does not matter. A group is four rows in the order of in: 0 to 3, 4 to 7, and so on.
func TestMultiplyFastBitsOfARowDependOnHowManyRowsThereAre(t *testing.T) {
	r := random(t)
	const width, outputs = 64, 200
	weights := numbers(r, outputs*width)
	in := rows(9, width, func() []float32 { return numbers(r, width) })
	for count := 1; count <= 9; count++ {
		out := rows(count, outputs, func() []float32 { return numbers(r, outputs) })
		safe := rows(count, outputs, func() []float32 { return numbers(r, outputs) })
		MultiplyFast(weights, in[:count], out, 1)
		Multiply(weights, in[:count], safe, 1)
		for row := range out {
			if row >= count/4*4 {
				same(t, out[row], safe[row]) // left over: the safe way
				continue
			}
			differing := 0
			for i, got := range out[row] {
				same(t, []float32{got}, []float32{twoTotals(weights[i*width:(i+1)*width], in[row])})
				if math.Float32bits(got) != math.Float32bits(safe[row][i]) {
					differing++
				}
			}
			if differing == 0 {
				t.Fatalf("%d rows: row %d is in a group of four and has the bits of Multiply", count, row)
			}
		}
	}
}

// The seed is fixed, so that the plant that splits a sum is caught on every run.
func TestMultiplyFastSameBitsWithAnyThreads(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 0))
	const width = 64
	for _, outputs := range []int{1, 7, 200, 577} {
		weights := numbers(r, outputs*width)
		in := rows(9, width, func() []float32 { return numbers(r, width) })
		one := rows(9, outputs, func() []float32 { return numbers(r, outputs) })
		MultiplyFast(weights, in, one, 1)
		for threads := 2; threads <= 8; threads++ {
			out := rows(9, outputs, func() []float32 { return numbers(r, outputs) })
			MultiplyFast(weights, in, out, threads)
			for row := range out {
				same(t, out[row], one[row])
			}
		}
	}
}

// As TestMultiplyStartsThreads, and for the same reason not in parallel.
func TestMultiplyFastStartsThreads(t *testing.T) {
	runtime.GC()
	weights, in, out := ones(64*8), [][]float32{ones(8)}, [][]float32{ones(64)}
	for _, threads := range []int{1, 4, 8} {
		t.Run(fmt.Sprint(threads), func(t *testing.T) {
			before := started(t)
			MultiplyFast(weights, in, out, threads)
			if got, want := started(t)-before, uint64(threads-1); got != want {
				t.Fatalf("MultiplyFast with %d threads started %d goroutines, want %d", threads, got, want)
			}
		})
	}
}
