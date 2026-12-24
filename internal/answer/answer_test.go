package answer

import (
	"math"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
)

func TestBest(t *testing.T) {
	cases := []struct {
		scores []float32
		want   int
	}{
		{[]float32{1, 3, 2}, 1},
		{[]float32{3, 1, 3}, 0},
		{[]float32{-2, -1, -1}, 1},
		{[]float32{float32(math.Copysign(0, -1)), 0}, 0},
	}
	for _, c := range cases {
		if got := Best(c.scores); got != c.want {
			t.Errorf("Best(%v) = %d, want %d", c.scores, got, c.want)
		}
	}
}

// The expected text was made by Python, from the same four numbers:
// hashlib.sha256(struct.pack("<4f", 1, -0.0, 2.5, -3)).hexdigest()[:16]
func TestFingerprint(t *testing.T) {
	scores := []float32{1, float32(math.Copysign(0, -1)), 2.5, -3}
	if got := Fingerprint(scores); got != "858aadf5f0978ed9" {
		t.Errorf("Fingerprint = %s, want 858aadf5f0978ed9", got)
	}
}

// One token's cost: the scores of SmolLM2.
func BenchmarkFingerprint(b *testing.B) {
	scores := make([]float32, engine.SmolLM2.Vocabulary)
	for i := range scores {
		scores[i] = float32(i)
	}
	b.ReportAllocs()
	for b.Loop() {
		Fingerprint(scores)
	}
}
