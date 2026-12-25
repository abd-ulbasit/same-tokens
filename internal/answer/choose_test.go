package answer

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

func readJSON(t *testing.T, path string, into any) {
	t.Helper()
	text, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(text, into)
	}
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
}

// The digest of SHA-256 over 01 00 00 00 00 00 00 00 and then eight zeros (seed
// 1, position 0) begins with 4cbbd8ca5215b8d1. Its 53 highest bits are that
// number without its lowest 11 bits.
func TestRandomByHand(t *testing.T) {
	want := float64(uint64(0x4cbbd8ca5215b8d1)>>11) / 9007199254740992 // 2^53
	if got := Random(1, 0); got != want {
		t.Errorf("Random(1, 0) = %v, want %v", got, want)
	}
}

// reference/choices.json was made by the formula written a second time, in
// Python. It finds a slip here, not a mistake in the formula.
func TestKnownChoices(t *testing.T) {
	var file struct {
		Cases []struct {
			Name        string    `json:"name"`
			Scores      []float64 `json:"scores"`
			Temperature float64   `json:"temperature"`
			Seed        uint64    `json:"seed"`
			Position    int       `json:"position"`
			Random      float64   `json:"random"`
			Token       int       `json:"token"`
		} `json:"cases"`
	}
	readJSON(t, "../../reference/choices.json", &file)
	if len(file.Cases) == 0 {
		t.Fatal("no cases in reference/choices.json")
	}
	for _, c := range file.Cases {
		scores := make([]float32, len(c.Scores))
		for i, v := range c.Scores {
			scores[i] = float32(v)
			if float64(scores[i]) != v {
				t.Fatalf("%s: score %v is not exact in 32 bits", c.Name, v)
			}
		}
		if got := Random(c.Seed, c.Position); math.Float64bits(got) != math.Float64bits(c.Random) {
			t.Errorf("%s: Random = %v, want %v", c.Name, got, c.Random)
		}
		if got := Choose(scores, c.Temperature, c.Seed, c.Position); got != c.Token {
			t.Errorf("%s: Choose = %d, want %d", c.Name, got, c.Token)
		}
	}
}

// Each token must come as often as its share says. The scores are T times the
// logarithm of the wanted share, so that at T the shares are the wanted ones, and
// at 2T their square roots, made to add up to 1.
//
// The limit 16.266 is what chi squared with 3 degrees of freedom goes over once
// in 1,000 times for a fair choice (NIST table of critical values,
// https://www.itl.nist.gov/div898/handbook/eda/section3/eda3674.htm). Seeds and
// positions are fixed, so the test gives the same result every time.
func TestShares(t *testing.T) {
	wanted := []float64{0.5, 0.3, 0.15, 0.05}
	scores := make([]float32, len(wanted))
	for i, p := range wanted {
		scores[i] = float32(0.8 * math.Log(p))
	}
	for _, c := range []struct{ temperature, power float64 }{{0.8, 1}, {1.6, 0.5}} {
		var sum float64
		for _, p := range wanted {
			sum += math.Pow(p, c.power)
		}
		counts, draws := make([]int, len(wanted)), 0
		for seed := range uint64(20) {
			for position := range 1000 {
				counts[Choose(scores, c.temperature, seed, position)]++
				draws++
			}
		}
		var chi float64
		for i, p := range wanted {
			expected := float64(draws) * math.Pow(p, c.power) / sum
			off := float64(counts[i]) - expected
			chi += off * off / expected
		}
		if chi > 16.266 {
			t.Errorf("temperature %v: counts %v, chi squared %v", c.temperature, counts, chi)
		}
	}
}

// At temperature 0 nothing is left to chance. Just above it only tokens with the
// highest score have a weight, and a tie is left to the random number.
func TestLowTemperature(t *testing.T) {
	scores := []float32{1, 3, 2, 3}
	counts := map[float64][4]int{}
	for _, temperature := range []float64{0, 1e-300, math.SmallestNonzeroFloat64} {
		var n [4]int
		for seed := range uint64(1000) {
			n[Choose(scores, temperature, seed, 7)]++
		}
		counts[temperature] = n
	}
	if got := counts[0]; got != [4]int{0, 1000, 0, 0} {
		t.Errorf("temperature 0: counts %v, want all on token 1", got)
	}
	for _, temperature := range []float64{1e-300, math.SmallestNonzeroFloat64} {
		n := counts[temperature]
		if n[0] != 0 || n[2] != 0 || n[1] < 400 || n[3] < 400 {
			t.Errorf("temperature %v: counts %v, want only tokens 1 and 3, about half each", temperature, n)
		}
	}
}

// The highest score twice: equal shares for the two at a temperature.
func TestHighestTwice(t *testing.T) {
	var n [3]int
	for position := range 10000 {
		n[Choose([]float32{2, -100, 2}, 0.8, 3, position)]++
	}
	// 10.828 goes over once in 1,000 with 1 degree of freedom (the same table).
	off := float64(n[0] - n[2])
	if n[1] != 0 || off*off/10000 > 10.828 {
		t.Errorf("counts %v, want tokens 0 and 2 equally often", n)
	}
}

// With as many scores as the real model has, and a temperature so high that every
// weight is 1, the sums are whole numbers and the token is known exactly.
func TestManyScoresVeryHighTemperature(t *testing.T) {
	scores := make([]float32, engine.SmolLM2.Vocabulary)
	for i := range scores {
		scores[i] = float32(i % 100)
	}
	for position := range 100 {
		want := int(Random(5, position) * float64(len(scores)))
		if got := Choose(scores, 1e300, 5, position); got != want {
			t.Errorf("position %d: Choose = %d, want %d", position, got, want)
		}
	}
	scores[len(scores)-1] = 1000
	if got := Choose(scores, 0.8, 5, 0); got != len(scores)-1 {
		t.Errorf("one high score at the end: Choose = %d", got)
	}
}

// 49,151 scores of 0 and one of 1 at temperature 1: every weight but the last is
// the same 32-bit w, and every sum of them is exact in 64 bits. So the token is
// how many w fit under the target. A sum rounded to 32 bits drifts by many
// tokens, at most positions.
func TestLongSumsStayIn64Bits(t *testing.T) {
	scores := make([]float32, engine.SmolLM2.Vocabulary)
	scores[len(scores)-1] = 1
	w := float64(float32(math.Exp(-1)))
	total := float64(len(scores)-1)*w + 1
	for position := range 20 {
		want := min(int(Random(1, position)*total/w), len(scores)-1)
		if got := Choose(scores, 1, 1, position); got != want {
			t.Errorf("position %d: Choose = %d, want %d", position, got, want)
		}
	}
}

// The first half has the highest score, weight 1, the second half one weight w,
// so the token follows from the random number by one division. In both cases the
// exponent of w is not exact in 32 bits, and w taken from the rounded one is the
// next 32-bit number. That moves the token by one at few positions only: these
// were searched for with the two formulas.
func TestExponentStaysIn64Bits(t *testing.T) {
	const half = 49152 / 2
	difference, quotient := -2-0x1p-23, -1/0.7
	for _, c := range []struct {
		name        string
		high, low   float32
		temperature float64
		exponent    float64
		positions   []int
	}{
		{"difference", 2, -0x1p-23, 1, difference, []int{3356, 7966, 14054, 14243}},
		{"quotient", 1, 0, 0.7, quotient, []int{808, 1649, 5413, 24645}},
	} {
		scores := make([]float32, 2*half)
		for i := range scores {
			scores[i] = c.low
			if i < half {
				scores[i] = c.high
			}
		}
		w := float64(float32(math.Exp(c.exponent)))
		for _, position := range c.positions {
			target := Random(1, position) * (half + half*w)
			want := int(target)
			if target >= half {
				want = half + int((target-half)/w)
			}
			if got := Choose(scores, c.temperature, 1, position); got != want {
				t.Errorf("%s, position %d: Choose = %d, want %d", c.name, position, got, want)
			}
		}
	}
}

func TestZeroIsBestForAnySeed(t *testing.T) {
	scores := []float32{-4, 2.5, 2.25, 2.5, 0}
	for _, seed := range []uint64{0, 1, 2, 7, math.MaxUint64} {
		for position := range 20 {
			if got := Choose(scores, 0, seed, position); got != Best(scores) {
				t.Errorf("seed %d position %d: Choose = %d, want %d", seed, position, got, Best(scores))
			}
		}
	}
}

// What cannot be answered must stop and not give a token. A score that is not a
// number leaves no token at a temperature. At 0 it is engine.Step that refuses it.
func TestChoosePanics(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	good := []float32{1, 2}
	cases := []struct {
		name        string
		scores      []float32
		temperature float64
		position    int
	}{
		{"no scores", nil, 0.8, 0},
		{"NaN score", []float32{1, nan}, 0.8, 0},
		{"no scores at 0", nil, 0, 0},
		{"infinite score", []float32{inf, 1}, 0.8, 0},
		{"all scores minus infinite", []float32{-inf, -inf}, 0.8, 0},
		{"negative temperature", good, -1, 0},
		{"NaN temperature", good, math.NaN(), 0},
		{"infinite temperature", good, math.Inf(1), 0},
		{"negative position", good, 0.8, -1},
		{"negative position at 0", good, 0, -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("no panic")
				}
			}()
			t.Log(Choose(c.scores, c.temperature, 1, c.position))
		})
	}
}

type sampled struct {
	Temperature float64 `json:"temperature"`
	Questions   []struct {
		Prompt []int     `json:"prompt"`
		Seed   uint64    `json:"seed"`
		Answer []int     `json:"answer"`
		Random []float64 `json:"random"`
	} `json:"questions"`
}

// The library's tokens for the tiny model at a temperature, all 144 of them, with
// the scores of our engine.
func TestTinySampled(t *testing.T) {
	var file sampled
	readJSON(t, "../../reference/tiny/sampled.json", &file)
	m, err := engine.Load("../../reference/tiny/model.safetensors", engine.Tiny)
	if err != nil {
		t.Fatal(err)
	}
	tokens := 0
	for q, question := range file.Questions {
		s, length := engine.Tiny, len(question.Prompt)+len(question.Answer)
		pool, held := memory.NewPool(s.Layers, s.Keys*s.HeadWidth, length, 1), &memory.Holder{}
		pool.Take(held, pool.Next(), nil)
		pool.Fill(held)
		read := append([]int(nil), question.Prompt...)
		done := 0 // positions whose keys and values are in the block
		for i, want := range question.Answer {
			position := len(question.Prompt) + i
			var rows []engine.Row
			for ; done < len(read); done++ {
				rows = append(rows, engine.Row{Token: read[done], Position: done, Blocks: held.Blocks,
					WantScores: done == len(read)-1})
			}
			scores, err := m.Step(rows, 1)
			if err != nil {
				t.Fatal(err)
			}
			if got := Random(question.Seed, position); got != question.Random[i] {
				t.Fatalf("question %d step %d: Random = %v, want %v", q, i, got, question.Random[i])
			}
			got := Choose(scores[len(scores)-1], file.Temperature, question.Seed, position)
			if got != want {
				t.Fatalf("question %d step %d: token %d, want %d", q, i, got, want)
			}
			read = append(read, got)
			tokens++
		}
	}
	if tokens != 144 {
		t.Errorf("%d tokens compared, want 144", tokens)
	}
}

// One token's cost at a temperature: the scores of SmolLM2.
func BenchmarkChoose(b *testing.B) {
	scores := make([]float32, engine.SmolLM2.Vocabulary)
	for i := range scores {
		scores[i] = float32(i%1000) / 100
	}
	b.ReportAllocs()
	for b.Loop() {
		Choose(scores, 0.8, 1, 0)
	}
}
