// Package sums holds the few sums of the engine, each written once.
//
// It exists for rule 1 of docs/PRD.md, "One way to do each sum": the same loop in
// the same order, whatever the group size, and no sum is ever split between
// threads. Floating point numbers give other bits when they are added in another
// order, or when a multiplication and an addition are joined into one step.
//
// If it were wrong, an answer could change with the number of requests served
// together, with the number of threads or with the processor, while the question
// stayed the same: the very thing this project measures.
//
// Two habits run through all of it. A product that is added to something is made a
// float32 first, float32(a*b) + c, or Go may join the two steps. A result of Go's
// math package is made a float32 before anything else touches it.
//
// MultiplyFast breaks rule 1 on purpose, so that the project can show that such a
// fault is caught: its order of adding depends on how many rows are served
// together. The rest holds for it too. Use Multiply, unless somebody asked for the
// rule to be broken.
//
// A wrong length is a mistake in the caller, not in the input, so it panics.
package sums

import "fmt"

// Dot is the one main sum: a[0]*b[0] + a[1]*b[1] + ... in a fixed order.
//
// It keeps eight running totals; number i goes to total i mod 8. At the end they
// are joined as ((0+4)+(1+5)) + ((2+6)+(3+7)). That order is part of what the
// engine promises, so it is not to be changed for speed. Both rows have the same
// length, a multiple of 8.
func Dot(a, b []float32) float32 {
	if len(a) != len(b) || len(a)%8 != 0 {
		panic(fmt.Sprintf("sums: Dot of %d and %d numbers: want the same length, a multiple of 8", len(a), len(b)))
	}
	// Eight variables and pointers to eight numbers let the compiler keep the
	// totals in registers. The loop condition names both lengths, so that it can
	// leave out every bounds check: the length of b is checked above, but the
	// compiler does not use that for the slices here. This is the loop the engine
	// spends nearly all of its time in.
	var s0, s1, s2, s3, s4, s5, s6, s7 float32
	for i := 0; i <= len(a)-8 && i <= len(b)-8; i += 8 {
		x, y := (*[8]float32)(a[i:i+8]), (*[8]float32)(b[i:i+8])
		s0 += float32(x[0] * y[0])
		s1 += float32(x[1] * y[1])
		s2 += float32(x[2] * y[2])
		s3 += float32(x[3] * y[3])
		s4 += float32(x[4] * y[4])
		s5 += float32(x[5] * y[5])
		s6 += float32(x[6] * y[6])
		s7 += float32(x[7] * y[7])
	}
	return ((s0 + s4) + (s1 + s5)) + ((s2 + s6) + (s3 + s7))
}
