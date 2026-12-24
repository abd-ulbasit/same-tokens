// This file holds Model.Steps and Model.Rows to what Step really calculated. If
// they were wrong, the judge could take requests answered one after the other
// for requests answered together.
package engine

import (
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

// threeRequests gives the rows of three requests of 3, 1 and 2 tokens. Only
// some ask for scores: a row counts whether it asks or not.
func threeRequests(t *testing.T) []Row {
	t.Helper()
	var rows []Row
	for _, tokens := range [][]int{{5, 9, 2}, {7}, {1, 3}} {
		request := question(t, Tiny, tokens, 16)
		for r := range request {
			request[r].WantScores = r == len(request)-1
		}
		rows = append(rows, request...)
	}
	return rows
}

func counted(t *testing.T, m *Model, what string, steps, rows int) {
	t.Helper()
	if m.Steps != steps || m.Rows != rows {
		t.Errorf("%s: %d steps and %d rows counted, want %d and %d", what, m.Steps, m.Rows, steps, rows)
	}
}

func TestStepCounts(t *testing.T) {
	m := tinyModel(t)
	counted(t, m, "after Load", 0, 0)
	step(t, m, threeRequests(t), 4)
	counted(t, m, "three requests in one call", 1, 6)

	alone := tinyModel(t)
	for _, row := range threeRequests(t) {
		step(t, alone, []Row{row}, 1)
	}
	counted(t, alone, "the same rows in calls of their own", 6, 6)
}

func TestStepCountsOnlyWhatItCalculated(t *testing.T) {
	m := tinyModel(t)
	step(t, m, nil, 1)
	counted(t, m, "a call of no rows", 0, 0)

	// Refused before the work.
	if _, err := m.Step(threeRequests(t), 0); err == nil {
		t.Fatal("0 threads were taken")
	}
	// Refused behind the work: position 1 reads position 0, which holds NaN.
	unread := Row{Token: 1, Position: 1, Blocks: []*memory.Block{pool(32, 16).Take()}, WantScores: true}
	if _, err := m.Step([]Row{unread}, 1); err == nil {
		t.Fatal("scores that are not finite were taken")
	}
	counted(t, m, "two refused calls", 0, 0)

	shallow := (&memory.Pool{Layers: Tiny.Layers - 1, Width: 32, Positions: 16, Limit: 1}).Take()
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("a block with too few layers was taken")
			}
		}()
		_, _ = m.Step([]Row{{Token: 1, Blocks: []*memory.Block{shallow}}}, 1)
	}()
	counted(t, m, "a call that panicked", 0, 0)
}
