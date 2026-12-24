package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/report"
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

func tinyModel(t *testing.T) *Model {
	t.Helper()
	m, err := Load(tinyFile(t), Tiny)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// tinyQuestions gives the tokens of the six questions, without their answers.
func tinyQuestions(t *testing.T) [][]int {
	t.Helper()
	var file struct {
		Questions []struct {
			Prompt []int `json:"prompt"`
		} `json:"questions"`
	}
	readJSON(t, "../../reference/tiny/tokens.json", &file)
	var all [][]int
	for _, q := range file.Questions {
		all = append(all, q.Prompt)
	}
	if len(all) != 6 {
		t.Fatalf("%d tiny questions, want 6", len(all))
	}
	return all
}

// question gives the rows of one request: tokens from position 0, each with the
// same list of blocks of the given size.
func question(t *testing.T, s Sizes, tokens []int, blockSize int) []Row {
	t.Helper()
	pool := &memory.Pool{Layers: s.Layers, Width: s.Keys * s.HeadWidth, Positions: blockSize, Limit: len(tokens)}
	var blocks []*memory.Block
	for range (len(tokens) + blockSize - 1) / blockSize {
		blocks = append(blocks, pool.Take())
	}
	rows := make([]Row, len(tokens))
	for p, token := range tokens {
		rows[p] = Row{Token: token, Position: p, Blocks: blocks, WantScores: true}
	}
	return rows
}

func step(t *testing.T, m *Model, rows []Row, threads int) [][]float32 {
	t.Helper()
	scores, err := m.Step(rows, threads)
	if err != nil {
		t.Fatal(err)
	}
	return scores
}

// TestLayerValues compares every part of the last position of every question
// with what the library computed, in the order the engine makes them, so that
// the first one that is off names the layer and the part.
func TestLayerValues(t *testing.T) { layerValues(t, tinyModel(t)) }

// The fast path gives right sums in another order, so the library's values pass
// there too. That is why a fault of this kind goes unnoticed without
// fingerprints.
func TestBreakRule1LayerValues(t *testing.T) {
	m := tinyModel(t)
	m.BreakRule1 = true
	layerValues(t, m)
}

func layerValues(t *testing.T, m *Model) {
	t.Helper()
	var want struct {
		Tolerance float64         `json:"tolerance"`
		Values    []report.Values `json:"values"`
	}
	readJSON(t, "../../reference/tiny/values.json", &want)
	if want.Tolerance != 0.000005 {
		t.Fatalf("tolerance %g, the PRD says 0.000005", want.Tolerance)
	}
	for q, tokens := range tinyQuestions(t) {
		position := len(tokens) - 1
		var lines []report.Values
		for _, line := range want.Values {
			if line.Question == q+1 && line.Position == position {
				lines = append(lines, line)
			}
		}
		if len(lines) != 1+8*Tiny.Layers+2 {
			t.Fatalf("question %d, position %d: %d reference lines", q+1, position, len(lines))
		}
		seen := 0
		rows := question(t, Tiny, tokens, 16)
		rows[position].Watch = func(part string, layer int, numbers []float32) {
			where := fmt.Sprintf("question %d, position %d, layer %d, %s", q+1, position, layer, part)
			if seen == len(lines) || lines[seen].Part != part || lines[seen].Layer != layer {
				t.Fatalf("%s: not the part that comes next", where)
			}
			compare(t, where, lines[seen], numbers, want.Tolerance)
			seen++
		}
		step(t, m, rows, 1)
		if seen != len(lines) {
			t.Fatalf("question %d: %d parts seen, want %d", q+1, seen, len(lines))
		}
	}
}

func compare(t *testing.T, where string, want report.Values, got []float32, tolerance float64) {
	t.Helper()
	if every := want.Every; len(want.Numbers) != (len(got)+every-1)/every {
		t.Fatalf("%s: %d numbers, the reference has %d of every %d", where, len(got), len(want.Numbers), every)
	}
	for i, v := range want.Numbers {
		off := math.Abs(float64(got[i*want.Every])-float64(v)) / float64(want.Largest)
		if !(off <= tolerance) { // a NaN is off too
			t.Fatalf("%s: number %d is %g, want %g: off by %.2g of the largest", where,
				i*want.Every, got[i*want.Every], v, off)
		}
	}
}

func bits(numbers []float32) []uint32 {
	out := make([]uint32, len(numbers))
	for i, v := range numbers {
		out[i] = math.Float32bits(v)
	}
	return out
}

// TestKeyAtPositionZeroIsNotTurned: positions count from 0, so the first key is
// stored as it was made. Only here can every position one too high be seen: in
// all other numbers only the distances between positions count.
func TestKeyAtPositionZeroIsNotTurned(t *testing.T) {
	m := tinyModel(t)
	rows := question(t, Tiny, []int{5, 9}, 16)
	made := [2][][]float32{}
	for p := range rows {
		rows[p].Watch = func(part string, _ int, numbers []float32) {
			if part == "key" {
				made[p] = append(made[p], slices.Clone(numbers))
			}
		}
	}
	step(t, m, rows, 1)
	for layer := range Tiny.Layers {
		for p, row := range rows {
			stored, _ := row.Blocks[0].At(layer, p)
			same := slices.Equal(bits(stored), bits(made[p][layer]))
			if same != (p == 0) {
				t.Errorf("layer %d, position %d: stored key is the made key: %v", layer, p, same)
			}
		}
	}
}

// TestSameBitsInAnyGroup: one row at a time and all rows in one step, blocks of
// several sizes, 1 to 8 threads, and rows that want no scores among those that do.
func TestSameBitsInAnyGroup(t *testing.T) {
	m := tinyModel(t)
	questions := tinyQuestions(t)
	var alone [][][]uint32 // by question and position
	for _, tokens := range questions {
		var scores [][]uint32
		for _, row := range question(t, Tiny, tokens, 16) {
			scores = append(scores, bits(step(t, m, []Row{row}, 1)[0]))
		}
		alone = append(alone, scores)
	}
	for threads := 1; threads <= 8; threads++ {
		for _, size := range []int{1, 3, 16} {
			var rows []Row
			var want [][]uint32
			// All questions in one step, their rows taking turns.
			requests := make([][]Row, len(questions))
			for q, tokens := range questions {
				requests[q] = question(t, Tiny, tokens, size)
			}
			for p := range 40 {
				for q := range requests {
					if p < len(requests[q]) {
						row := requests[q][p]
						row.WantScores = (p+q+threads)%3 != 0
						rows, want = append(rows, row), append(want, alone[q][p])
					}
				}
			}
			for r, scores := range step(t, m, rows, threads) {
				if rows[r].WantScores && !slices.Equal(bits(scores), want[r]) {
					t.Fatalf("%d threads, blocks of %d: row %d has other bits than alone", threads, size, r)
				}
				if !rows[r].WantScores && scores != nil {
					t.Fatalf("row %d got scores it did not ask for", r)
				}
			}
		}
	}
}
