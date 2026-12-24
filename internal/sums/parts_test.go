package sums

import (
	"math"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	// The mean of the squares is 9 and the constant 7: the root of 16 is 4, and the constant is inside it.
	row := []float32{3, -3, 3, -3, 3, -3, 3, -3}
	out := make([]float32, 8)
	Normalize(row, []float32{4, 4, 8, 8, 1, 1, 0, -4}, 7, out)
	same(t, out, []float32{3, -3, 6, -6, 0.75, -0.75, 0, 3})
	same(t, row, []float32{3, -3, 3, -3, 3, -3, 3, -3}) // the row is kept
}

// The squares are added up as Dot adds them. That order is part of the promise.
// The rows are small, about 0.01: beside large ones the constant disappears, and
// with it how it is added.
func TestNormalizeOrder(t *testing.T) {
	r := random(t)
	for range 500 {
		row, weights := numbers(r, 64), numbers(r, 64)
		for i := range row {
			row[i] = float32(r.NormFloat64() * 0.01)
		}
		mean := float32(definition(row, row) / 64)
		root := float32(math.Sqrt(float64(mean + 1e-5)))
		want, out := make([]float32, 64), make([]float32, 64)
		for i := range want {
			want[i] = float32(row[i]/root) * weights[i]
		}
		Normalize(row, weights, 1e-5, out)
		same(t, out, want)
	}
}

func TestAngles(t *testing.T) {
	// half = 2 and base = 100: f is 1 for i = 0 and 1/10 for i = 1. The angle is position * f.
	cos, sin := Angles(2, 2, 100)
	tenth := float64(float32(0.1))
	same(t, cos, []float32{1, 1, float32(math.Cos(1)), float32(math.Cos(tenth))})
	same(t, sin, []float32{0, 0, float32(math.Sin(1)), float32(math.Sin(tenth))})
}

// f is made a float32 before it is used: at a far position that changes the result.
func TestAnglesRoundsF(t *testing.T) {
	cos, sin := Angles(5001, 2, 100)
	angle := 5000 * float64(float32(0.1))
	if float32(math.Cos(angle)) == float32(math.Cos(500)) {
		t.Fatal("this case cannot tell the two apart")
	}
	same(t, []float32{cos[10001], sin[10001]}, []float32{float32(math.Cos(angle)), float32(math.Sin(angle))})
}

func TestRotate(t *testing.T) {
	// A quarter turn (cos 0, sin 1) of the pairs (1, 3) and (2, 4): a, b become -b, a.
	row := []float32{1, 2, 3, 4}
	Rotate(row, []float32{0, 0}, []float32{1, 1})
	same(t, row, []float32{-3, -4, 1, 2})
	// 4*0.5 - 8*0.25 = 0 and 8*0.5 + 4*0.25 = 5
	row = []float32{4, 8}
	Rotate(row, []float32{0.5}, []float32{0.25})
	same(t, row, []float32{0, 5})
}

func TestRotatePositionZero(t *testing.T) {
	row := numbers(random(t), 64)
	want := append([]float32(nil), row...)
	cos, sin := Angles(1, 32, 100000)
	Rotate(row, cos, sin)
	same(t, row, want)
}

// Each product is rounded on its own. A joined multiply and add would give other bits.
func TestRotateRounds(t *testing.T) {
	r := random(t)
	for range 2000 {
		row, c, s := numbers(r, 2), numbers(r, 1), numbers(r, 1)
		ac, bs, bc, as := float32(row[0]*c[0]), float32(row[1]*s[0]), float32(row[1]*c[0]), float32(row[0]*s[0])
		want := []float32{ac - bs, bc + as}
		Rotate(row, c, s)
		same(t, row, want)
	}
}

func TestShares(t *testing.T) {
	for _, c := range []struct{ in, want []float32 }{
		{[]float32{0, 0}, []float32{0.5, 0.5}},
		// e^1000 is too large for a float32: without taking the largest away first there is no answer.
		{[]float32{1000, 1000, 1000, 1000}, []float32{0.25, 0.25, 0.25, 0.25}},
		{[]float32{5, -200}, []float32{1, 0}},
		// e^-1 = 0.36787945, and 1 + that = 1.36787945
		{[]float32{0, 1}, []float32{0.36787945 / float32(1.36787945), 1 / float32(1.36787945)}},
	} {
		Shares(c.in)
		same(t, c.in, c.want)
	}
}

// The shares are added up in order of position.
func TestSharesOrder(t *testing.T) {
	r := random(t)
	for range 500 {
		x := make([]float32, 1+r.IntN(100))
		for i := range x {
			x[i] = float32(r.NormFloat64())
		}
		largest := x[0]
		for _, v := range x {
			largest = max(largest, v)
		}
		want := make([]float32, len(x))
		var sum float32
		for i, v := range x {
			want[i] = float32(math.Exp(float64(v - largest)))
			sum += want[i]
		}
		for i := range want {
			want[i] /= sum
		}
		Shares(x)
		same(t, x, want)
	}
}

// A block that was never written holds "not a number". It must reach the result.
func TestSharesKeepsNaN(t *testing.T) {
	nan := float32(math.NaN())
	for _, x := range [][]float32{{nan, 1, 2}, {1, nan, 2}, {1, 2, nan}} {
		Shares(x)
		for _, v := range x {
			if v == v {
				t.Fatalf("shares of a row with NaN: %v", x)
			}
		}
	}
}

func TestGate(t *testing.T) {
	// SiLU(0) = 0. At 100, e^-100 is as good as 0: SiLU is 100. At -100, e^100 is
	// too large: SiLU is -0. SiLU(1) = 1 / (1 + 0.36787945). up is not changed by SiLU.
	gate, up := []float32{0, 100, -100, 1}, []float32{5, 2, 3, -1}
	Gate(gate, up)
	same(t, gate, []float32{0, 200, float32(math.Copysign(0, -1)), -(1 / float32(1.36787945))})
	same(t, up, []float32{5, 2, 3, -1})
}

// Each step is rounded where the design says: e^-z first, then the division,
// then the product with up.
func TestGateRounds(t *testing.T) {
	r := random(t)
	for range 500 {
		gate, up := make([]float32, 64), numbers(r, 64)
		want := make([]float32, 64)
		for i := range gate {
			z := float32(r.NormFloat64() * 3)
			gate[i] = z
			silu := z / (1 + float32(math.Exp(float64(-z))))
			want[i] = silu * up[i]
		}
		Gate(gate, up)
		same(t, gate, want)
	}
}

func TestWrongLengths(t *testing.T) {
	n := func(n int) []float32 { return make([]float32, n) }
	two := func(a, b int) [][]float32 { return [][]float32{n(a), n(b)} }
	for name, call := range map[string]func(){
		"Dot of 8 and 16":      func() { Dot(n(8), n(16)) },
		"Dot of 16 and 8":      func() { Dot(n(16), n(8)) },
		"Dot of 12 and 12":     func() { Dot(n(12), n(12)) },
		"threads":              func() { Multiply(n(16), two(8, 8), two(1, 1), 0) },
		"rows in and out":      func() { Multiply(n(16), two(8, 8), [][]float32{n(2)}, 1) },
		"one input too short":  func() { Multiply(n(16), two(8, 0), two(2, 2), 2) },
		"one output too short": func() { Multiply(n(16), two(8, 8), two(2, 1), 2) },
		"weights":              func() { Multiply(n(24), two(8, 8), two(2, 2), 2) },
		"input width":          func() { Multiply(n(24), two(12, 12), two(2, 2), 2) },
		"Normalize weights":    func() { Normalize(n(8), n(16), 1, n(8)) },
		"Normalize out":        func() { Normalize(n(8), n(8), 1, n(16)) },
		"Rotate row":           func() { Rotate(n(6), n(2), n(2)) },
		"Rotate sin":           func() { Rotate(n(4), n(2), n(3)) },
		"Shares of nothing":    func() { Shares(nil) },
		"Gate":                 func() { Gate(n(8), n(16)) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if text, ok := recover().(string); !ok || !strings.HasPrefix(text, "sums: ") {
					t.Fatalf("want a panic of this package, got %q", text)
				}
			}()
			call()
		})
	}
}
