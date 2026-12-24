package engine

import (
	"fmt"

	"github.com/abd-ulbasit/same-tokens/internal/sums"
)

// Step takes every row through the model: one token each, together. scores[r]
// belongs to rows[r] and is nil if that row does not want scores. Threads share
// out the output numbers of each multiplication, never the parts of one sum.
//
// A row writes its key and value into its block, at its position, and reads all
// positions up to that one. Step never learns whose a row is, and takes no other
// path for one row than for many, unless BreakRule1 is set.
//
// The numbers of the steps below are those of "How a score is made" in
// docs/milestones/2.md.
func (m *Model) Step(rows []Row, threads int) (scores [][]float32, err error) {
	if err := m.check(rows, threads); err != nil {
		return nil, fmt.Errorf("engine: a step of %d rows: %w", len(rows), err)
	}
	w := m.newWork(len(rows))
	m.embed(rows, w.x)
	for n := range m.layers {
		m.runLayer(rows, n, w, threads)
	}
	if scores, err = m.score(rows, w, threads); err != nil {
		return nil, err
	}
	// Counted here, behind the work: what was not finished is not counted.
	if len(rows) > 0 {
		m.Steps++
		m.Rows += len(rows)
	}
	return scores, nil
}

// embed starts every row as the numbers stored for its token.
func (m *Model) embed(rows []Row, x [][]float32) {
	width := m.sizes.Width
	for r, row := range rows {
		copy(x[r], m.tokens[row.Token*width:(row.Token+1)*width])
	}
	watch(rows, "embed", -1, x)
}

// runLayer takes all rows through layer n.
func (m *Model) runLayer(rows []Row, n int, w *work, threads int) {
	l := &m.layers[n]

	// 1. Normalize. x itself is kept.
	for r := range rows {
		sums.Normalize(w.x[r], l.first, m.sizes.Small, w.normed[r])
	}
	watch(rows, "normalize 1", n, w.normed)

	// 2. Ask. Keys and values are made where they are stored: in the row's block.
	for r, row := range rows {
		w.keys[r], w.values[r] = row.at(n, row.Position)
	}
	m.multiply(l.query, w.normed, w.queries, threads)
	m.multiply(l.key, w.normed, w.keys, threads)
	m.multiply(l.value, w.normed, w.values, threads)
	watch(rows, "query", n, w.queries)
	watch(rows, "key", n, w.keys)
	watch(rows, "value", n, w.values)

	// 3. Turn each query and key by its position.
	for r, row := range rows {
		m.turn(w.queries[r], row.Position)
		m.turn(w.keys[r], row.Position)
	}

	// 4. Store. Done: every row's key and value are in its block now, before the
	// first row reads in step 5.

	// 5. Look back, then multiply once more and add to x.
	for r, row := range rows {
		m.lookBack(row, n, w.queries[r], w.summed[r])
	}
	m.multiply(l.out, w.summed, w.added, threads)
	watch(rows, "attention", n, w.added)
	add(w.x, w.added)

	// 6. Think: normalize x again, widen, gate, narrow, add to x.
	for r := range rows {
		sums.Normalize(w.x[r], l.second, m.sizes.Small, w.normed[r])
	}
	watch(rows, "normalize 2", n, w.normed)
	m.multiply(l.gate, w.normed, w.gate, threads)
	m.multiply(l.up, w.normed, w.up, threads)
	for r := range rows {
		sums.Gate(w.gate[r], w.up[r])
	}
	// w.gate now holds the gated numbers: SiLU(gate) * up.
	m.multiply(l.down, w.gate, w.added, threads)
	watch(rows, "think", n, w.added)
	add(w.x, w.added)
	watch(rows, "layer", n, w.x)
}

// score normalizes every row once more and, for the rows that ask, takes the Dot
// with the stored numbers of each token.
func (m *Model) score(rows []Row, w *work, threads int) ([][]float32, error) {
	for r := range rows {
		sums.Normalize(w.x[r], m.last, m.sizes.Small, w.normed[r])
	}
	watch(rows, "normalize 3", -1, w.normed)

	scores := make([][]float32, len(rows))
	var in, out [][]float32 // only the rows that ask
	for r, row := range rows {
		if row.WantScores {
			scores[r] = make([]float32, m.sizes.Vocabulary)
			in, out = append(in, w.normed[r]), append(out, scores[r])
		}
	}
	m.multiply(m.tokens, in, out, threads)

	for r, row := range rows {
		if !row.WantScores {
			continue
		}
		if row.Watch != nil {
			row.Watch("scores", -1, scores[r])
		}
		if token := notFinite(scores[r]); token >= 0 {
			return nil, fmt.Errorf("engine: a step of %d rows: row %d: score of token %d is %v",
				len(rows), r, token, scores[r][token])
		}
	}
	return scores, nil
}
