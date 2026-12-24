package sums

import "testing"

var sink float32

// 576 numbers is the width of a row of SmolLM2.
func BenchmarkDot(b *testing.B) {
	x, y := ones(576), ones(576)
	for b.Loop() {
		sink = Dot(x, y)
	}
}

func BenchmarkMultiply(b *testing.B) {
	weights := ones(576 * 576)
	in := rows(6, 576, func() []float32 { return ones(576) })
	out := rows(6, 576, func() []float32 { return ones(576) })
	for b.Loop() {
		Multiply(weights, in, out, 1)
	}
}
