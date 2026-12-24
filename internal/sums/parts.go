package sums

import (
	"fmt"
	"math"
)

// Normalize sets out to row / sqrt(mean(row*row) + small) * weights, number by
// number. The constant small is inside the root. The squares are added up by Dot,
// in its order, which is therefore part of what the engine promises.
func Normalize(row, weights []float32, small float32, out []float32) {
	if len(weights) != len(row) || len(out) != len(row) {
		panic(fmt.Sprintf("sums: Normalize of %d numbers with %d weights into %d", len(row), len(weights), len(out)))
	}
	mean := float32(Dot(row, row) / float32(len(row)))
	root := float32(math.Sqrt(float64(mean + small)))
	for i, v := range row {
		out[i] = float32(v/root) * weights[i]
	}
}

// Angles gives the cosine and sine of position * f for every position from 0 and
// every i below half, with f = base^(-i/half). Position p's numbers are at
// [p*half : (p+1)*half].
func Angles(positions, half int, base float64) (cos, sin []float32) {
	cos, sin = make([]float32, positions*half), make([]float32, positions*half)
	for i := range half {
		// f is a float32 too: Pow, Cos and Sin may give other 64-bit results on
		// another processor. The product below is exact in 64 bits.
		f := float32(math.Pow(base, -float64(i)/float64(half)))
		for p := range positions {
			angle := float64(p) * float64(f)
			cos[p*half+i] = float32(math.Cos(angle))
			sin[p*half+i] = float32(math.Sin(angle))
		}
	}
	return cos, sin
}

// Rotate turns each pair row[i], row[i+half] by its angle, in place. half is the
// length of cos and of sin, and the row holds 2*half numbers.
func Rotate(row, cos, sin []float32) {
	half := len(cos)
	if len(sin) != half || len(row) != 2*half {
		panic(fmt.Sprintf("sums: Rotate of %d numbers with %d cosines and %d sines", len(row), len(cos), len(sin)))
	}
	for i := range half {
		a, b := row[i], row[i+half]
		row[i] = float32(a*cos[i]) - float32(b*sin[i])
		row[i+half] = float32(b*cos[i]) + float32(a*sin[i])
	}
}

// Shares turns scores into shares that add up to about 1, in place:
// e^(x - largest x), divided by the sum of all of them, added up from x[0] on.
// Taking the largest away first keeps e^x from overflowing. A NaN stays a NaN.
func Shares(x []float32) {
	if len(x) == 0 {
		panic("sums: Shares of no numbers")
	}
	largest := x[0]
	for _, v := range x {
		largest = max(largest, v)
	}
	var sum float32
	for i, v := range x {
		x[i] = float32(math.Exp(float64(v - largest)))
		sum += x[i]
	}
	for i := range x {
		x[i] /= sum
	}
}

// Gate sets gate[i] = SiLU(gate[i]) * up[i], with SiLU(z) = z / (1 + e^-z).
func Gate(gate, up []float32) {
	if len(gate) != len(up) {
		panic(fmt.Sprintf("sums: Gate of %d and %d numbers", len(gate), len(up)))
	}
	for i, z := range gate {
		silu := z / (1 + float32(math.Exp(float64(-z))))
		gate[i] = silu * up[i]
	}
}
