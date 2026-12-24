package sums

import (
	"sync"
	"sync/atomic"
)

// MultiplyFast breaks rule 1 of docs/PRD.md on purpose. It is here to show that
// the check of the fingerprints catches what rule 1 forbids. Nothing may call it
// unless somebody asked for the rule to be broken.
//
// It takes the arguments of Multiply and gives a right sum in another order. The
// rows of in form groups of four by their order: rows 0 to 3, rows 4 to 7, and so
// on. A row of a group is added up in two running totals, number i to total
// i mod 2. The one to three rows left over at the end go through Dot, with eight.
// So the bits of a row's result depend on how many rows stand before and after it.
//
// Threads are used as in Multiply: they share out the output numbers, never the
// parts of one sum, so their number does not change a result.
func MultiplyFast(weights []float32, in, out [][]float32, threads int) {
	outputs, width := check(weights, in, out, threads)
	var next atomic.Int64
	work := func() {
		for {
			from := int(next.Add(piece)) - piece
			if from >= outputs {
				return
			}
			for i := from; i < min(from+piece, outputs); i++ {
				row := weights[i*width : (i+1)*width]
				r := 0
				for ; r+4 <= len(in); r += 4 {
					out[r][i], out[r+1][i], out[r+2][i], out[r+3][i] = four(row, in[r], in[r+1], in[r+2], in[r+3])
				}
				for ; r < len(in); r++ {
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

// four goes through one row of weights once, for four rows of the input. All five
// have the same length, a multiple of 8, which check has seen to.
func four(weights, a, b, c, d []float32) (float32, float32, float32, float32) {
	var a0, a1, b0, b1, c0, c1, d0, d1 float32
	// Eight numbers a turn keep the loop's own work small; the order in which a
	// total is added to is the same as with two. The condition names all five
	// lengths, as in Dot, for the bounds checks.
	for i := 0; i <= len(weights)-8 && i <= len(a)-8 && i <= len(b)-8 && i <= len(c)-8 && i <= len(d)-8; i += 8 {
		w := (*[8]float32)(weights[i : i+8])
		x, y := (*[8]float32)(a[i:i+8]), (*[8]float32)(b[i:i+8])
		z, u := (*[8]float32)(c[i:i+8]), (*[8]float32)(d[i:i+8])
		a0 += float32(w[0] * x[0])
		a1 += float32(w[1] * x[1])
		b0 += float32(w[0] * y[0])
		b1 += float32(w[1] * y[1])
		c0 += float32(w[0] * z[0])
		c1 += float32(w[1] * z[1])
		d0 += float32(w[0] * u[0])
		d1 += float32(w[1] * u[1])
		a0 += float32(w[2] * x[2])
		a1 += float32(w[3] * x[3])
		b0 += float32(w[2] * y[2])
		b1 += float32(w[3] * y[3])
		c0 += float32(w[2] * z[2])
		c1 += float32(w[3] * z[3])
		d0 += float32(w[2] * u[2])
		d1 += float32(w[3] * u[3])
		a0 += float32(w[4] * x[4])
		a1 += float32(w[5] * x[5])
		b0 += float32(w[4] * y[4])
		b1 += float32(w[5] * y[5])
		c0 += float32(w[4] * z[4])
		c1 += float32(w[5] * z[5])
		d0 += float32(w[4] * u[4])
		d1 += float32(w[5] * u[5])
		a0 += float32(w[6] * x[6])
		a1 += float32(w[7] * x[7])
		b0 += float32(w[6] * y[6])
		b1 += float32(w[7] * y[7])
		c0 += float32(w[6] * z[6])
		c1 += float32(w[7] * z[7])
		d0 += float32(w[6] * u[6])
		d1 += float32(w[7] * u[7])
	}
	return a0 + a1, b0 + b1, c0 + c1, d0 + d1
}
