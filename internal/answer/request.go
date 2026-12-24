package answer

import (
	"fmt"
	"maps"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// request is what one question holds while it is answered.
type request struct {
	model   *engine.Model
	pool    *memory.Pool
	threads int

	held    memory.Holder // its blocks, from position 0 on
	largest int           // most rows that went into one Step
	// The layer values of each watched position. A step of several rows gives
	// the parts of all of them in turn, so each position collects its own.
	watched map[int][]report.Values
}

func watched(positions []int) map[int][]report.Values {
	out := map[int][]report.Values{}
	for _, p := range positions {
		out[p] = nil
	}
	return out
}

// ask sends the question, at most piece rows in a step (0 for all), and gives
// the scores after its last token.
func (r *request) ask(question []int, piece int) ([]float32, error) {
	if piece == 0 {
		piece = len(question)
	}
	var scores []float32
	for from := 0; from < len(question); from += piece {
		var rows []engine.Row
		for position := from; position < min(from+piece, len(question)); position++ {
			rows = append(rows, r.row(question[position], position, position == len(question)-1))
		}
		var err error
		if scores, err = r.step(rows); err != nil {
			return nil, err
		}
	}
	return scores, nil
}

// row makes the row of one token, without its blocks: step adds them. A watched
// position asks for scores too, because they are one of its layer values.
func (r *request) row(token, position int, wantScores bool) engine.Row {
	row := engine.Row{Token: token, Position: position, WantScores: wantScores}
	if _, ok := r.watched[position]; !ok {
		return row
	}
	row.WantScores = true
	row.Watch = func(part string, layer int, numbers []float32) {
		var largest float32
		for _, v := range numbers {
			largest = max(largest, v, -v)
		}
		r.watched[position] = append(r.watched[position], report.Values{
			Position: position, Part: part, Layer: layer, Every: 1, Largest: largest,
			Numbers: slices.Clone(numbers), // numbers is only ours during this call
		})
	}
	return row
}

// step takes the blocks that rows need, which come in order of position, runs
// them, and gives the scores of the last one.
func (r *request) step(rows []engine.Row) ([]float32, error) {
	last := rows[len(rows)-1].Position
	for len(r.held.Blocks)*r.pool.Positions() <= last {
		block := r.pool.Next()
		if block == nil {
			return nil, fmt.Errorf("no block left for position %d: the pool has %d blocks of %d positions",
				last, r.pool.Blocks(), r.pool.Positions())
		}
		// A question answered alone shares nothing, so no label. Fill at once,
		// before the step has written the block: it only lets the next one be
		// taken, and without a label nobody can find this one.
		r.pool.Take(&r.held, block, nil)
		r.pool.Fill(&r.held)
	}
	for i := range rows {
		rows[i].Blocks = r.held.Blocks
	}
	r.largest = max(r.largest, len(rows))
	scores, err := r.model.Step(rows, r.threads)
	if err != nil {
		return nil, err
	}
	return scores[len(scores)-1], nil
}

func (r *request) giveBack() {
	// A question that was refused before its first block holds nothing.
	if len(r.held.Blocks) > 0 {
		r.pool.Stop(&r.held)
	}
}

// values puts the watched positions one after the other, lowest first.
func (r *request) values() []report.Values {
	var all []report.Values
	for _, position := range slices.Sorted(maps.Keys(r.watched)) {
		all = append(all, r.watched[position]...)
	}
	return all
}
