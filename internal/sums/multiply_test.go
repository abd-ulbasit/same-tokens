package sums

import (
	"fmt"
	"testing"
)

func rows(n, width int, number func() []float32) [][]float32 {
	s := make([][]float32, n)
	for i := range s {
		s[i] = number()[:width]
	}
	return s
}

func TestMultiply(t *testing.T) {
	// Row 0 of the weights is all ones, row 1 is all twos: the outputs are 36 and 72.
	weights := append(ones(8), ones(8)...)
	for i := 8; i < 16; i++ {
		weights[i] = 2
	}
	out := [][]float32{make([]float32, 2)}
	Multiply(weights, [][]float32{{1, 2, 3, 4, 5, 6, 7, 8}}, out, 1)
	same(t, out[0], []float32{36, 72})
	Multiply(weights, nil, nil, 4) // no rows: nothing to do
}

// Every output number is the Dot of one row of the weights and one row of the input,
// to the bit, whatever the number of rows and of threads.
func TestMultiplySameBits(t *testing.T) {
	r := random(t)
	const width = 64
	for _, outputs := range []int{1, 7, 200, 577} {
		weights := numbers(r, outputs*width)
		in := rows(9, width, func() []float32 { return numbers(r, width) })
		for _, count := range []int{1, 2, 3, 7, 8, 9} {
			for threads := 1; threads <= 8; threads++ {
				out := rows(count, outputs, func() []float32 { return numbers(r, outputs) })
				Multiply(weights, in[:count], out, threads)
				for row := range out {
					want := make([]float32, outputs)
					for i := range want {
						want[i] = definition(weights[i*width:(i+1)*width], in[row])
					}
					t.Run(fmt.Sprintf("%d outputs, %d rows, %d threads", outputs, count, threads),
						func(t *testing.T) { same(t, out[row], want) })
				}
			}
		}
	}
}
