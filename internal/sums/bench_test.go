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

// Four rows are one group of MultiplyFast. Both ways do the same multiply-adds.
func BenchmarkFourRows(b *testing.B) {
	weights := ones(576 * 576)
	in := rows(4, 576, func() []float32 { return ones(576) })
	out := rows(4, 576, func() []float32 { return ones(576) })
	for _, c := range []struct {
		name     string
		multiply func([]float32, [][]float32, [][]float32, int)
	}{{"Multiply", Multiply}, {"MultiplyFast", MultiplyFast}} {
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				c.multiply(weights, in, out, 1)
			}
			b.ReportMetric(4*576*576*float64(b.N)/b.Elapsed().Seconds()/1e9, "G-multiply-adds/s")
		})
	}
}
