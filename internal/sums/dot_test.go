package sums

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// big is 2^24. A float32 cannot hold big+1: the 1 is lost, and big+2 is kept.
// So the result shows in which order numbers were added.
const big = 1 << 24

func same(t *testing.T, got, want []float32) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d numbers, want %d", len(got), len(want))
	}
	for i := range got {
		if math.Float32bits(got[i]) != math.Float32bits(want[i]) {
			t.Fatalf("number %d is %v, want %v", i, got[i], want[i])
		}
	}
}

// random takes its seed from the clock and prints it, so that a failure can be had again.
func random(t *testing.T) *rand.Rand {
	seed := uint64(time.Now().UnixNano())
	t.Logf("seed %d", seed)
	return rand.New(rand.NewPCG(seed, 0))
}

// numbers gives n numbers of very different sizes, so that another order gives other bits.
func numbers(r *rand.Rand, n int) []float32 {
	s := make([]float32, n)
	for i := range s {
		s[i] = float32(r.NormFloat64() * math.Pow(2, float64(r.IntN(12))))
	}
	return s
}

// definition is Dot as the design says it, as plainly as it can be written.
func definition(a, b []float32) float32 {
	var total [8]float32
	for i := range a {
		total[i%8] += float32(a[i] * b[i])
	}
	return ((total[0] + total[4]) + (total[1] + total[5])) + ((total[2] + total[6]) + (total[3] + total[7]))
}

func ones(n int) []float32 {
	s := make([]float32, n)
	for i := range s {
		s[i] = 1
	}
	return s
}

func TestDot(t *testing.T) {
	// 1*8 + 2*7 + 3*6 + 4*5, twice over = 120
	a := []float32{1, 2, 3, 4, 5, 6, 7, 8}
	b := []float32{8, 7, 6, 5, 4, 3, 2, 1}
	same(t, []float32{Dot(a, b), Dot(a, ones(8)), Dot(nil, nil)}, []float32{120, 36, 0})
}

func TestDotOrder(t *testing.T) {
	for _, c := range []struct {
		name string
		put  map[int]float32 // position and number; all others are 0
		want float32
	}{
		// Total 0 takes positions 0, 8 and 16 in that order: (big+1)+1 loses both ones.
		{"inside a total", map[int]float32{0: big, 8: 1, 16: 1}, big},
		// Totals 1 and 5 meet before they reach big: big + (1+1). Joined as (0+1)+(2+3) both are lost.
		{"1 and 5 together", map[int]float32{0: big, 1: 1, 5: 1}, big + 2},
		// Totals 0 and 4 meet first: (big+1)+0 loses the one, and so does the next one.
		{"0 and 4 together", map[int]float32{0: big, 4: 1, 1: 1}, big},
		// Totals 2 and 6 meet, then 3 and 7: big + (1+1) is kept, one at a time is not.
		{"2+6 and 3+7 together", map[int]float32{0: big, 3: 1, 7: 1}, big + 2},
		{"the two halves", map[int]float32{0: big, 2: 1, 3: 1}, big + 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := make([]float32, 24)
			for i, v := range c.put {
				a[i] = v
			}
			same(t, []float32{Dot(a, ones(24))}, []float32{c.want})
		})
	}
}

func TestDotRandom(t *testing.T) {
	r := random(t)
	for range 2000 {
		n := 8 * r.IntN(20)
		a, b := numbers(r, n), numbers(r, n)
		same(t, []float32{Dot(a, b)}, []float32{definition(a, b)})
	}
}
