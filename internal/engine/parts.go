package engine

import "github.com/abd-ulbasit/same-tokens/internal/sums"

// multiply is the one place that picks the way of a multiplication by the model's
// weights. Every one in a step comes through here, so BreakRule1 cannot reach some
// and not others. lookBack multiplies too, but always for one row by itself.
func (m *Model) multiply(weights []float32, in, out [][]float32, threads int) {
	if m.BreakRule1 {
		sums.MultiplyFast(weights, in, out, threads)
		return
	}
	sums.Multiply(weights, in, out, threads)
}

// turn rotates each head of a row of queries or keys by the angles of one
// position, so that the model knows the order of the words.
func (m *Model) turn(heads []float32, position int) {
	head := m.sizes.HeadWidth
	from, to := position*(head/2), (position+1)*(head/2)
	for start := 0; start < len(heads); start += head {
		sums.Rotate(heads[start:start+head], m.cos[from:to], m.sin[from:to])
	}
}

// lookBack fills summed, one head for each query of the row. A query is compared
// with the key of every position from 0 up to the row's own, and the values of
// those positions are added up, each by its share. Both sums go in order of
// position, so where one block ends and the next begins cannot matter.
//
// shares is made new for every row and layer: a CPU profile of question 16 showed
// no cost that would be worth keeping it for.
func (m *Model) lookBack(row Row, n int, queries, summed []float32) {
	head := m.sizes.HeadWidth
	shares := make([]float32, row.Position+1)
	for q := range m.sizes.Queries {
		// Queries 0, 1 and 2 share key and value 0, the next three share 1.
		k := q / (m.sizes.Queries / m.sizes.Keys)
		query := queries[q*head : (q+1)*head]
		for at := range shares {
			keys, _ := row.at(n, at)
			shares[at] = sums.Dot(query, keys[k*head:(k+1)*head]) / m.divisor
		}
		sums.Shares(shares)
		out := summed[q*head : (q+1)*head]
		clear(out)
		for at, share := range shares {
			_, values := row.at(n, at)
			addShare(out, share, values[k*head:(k+1)*head])
		}
	}
}

// addShare adds share * values to sum. float32( ) keeps the compiler from joining
// the two steps.
func addShare(sum []float32, share float32, values []float32) {
	for i, v := range values {
		sum[i] = float32(share*v) + sum[i]
	}
}

// at gives the keys and values of one position of the row's request.
func (r Row) at(layer, position int) (keys, values []float32) {
	return r.Blocks[position/r.Blocks[0].Positions()].At(layer, position)
}

// add adds each row of more to the same row of x.
func add(x, more [][]float32) {
	for r := range x {
		for i, v := range more[r] {
			x[r][i] += v
		}
	}
}

// watch shows each row that is watched its own numbers of one part.
func watch(rows []Row, part string, layer int, numbers [][]float32) {
	for r, row := range rows {
		if row.Watch != nil {
			row.Watch(part, layer, numbers[r])
		}
	}
}

// work is what one step holds of its rows between two sums: one slice per row.
// It is made new for each step, so the Model keeps nothing of a step.
type work struct {
	x, normed, queries, summed, added, gate, up [][]float32
	keys, values                                [][]float32 // these point into the blocks
}

func (m *Model) newWork(rows int) *work {
	s := m.sizes
	each := func(width int) [][]float32 {
		out := make([][]float32, rows)
		for r := range out {
			out[r] = make([]float32, width)
		}
		return out
	}
	heads := s.Queries * s.HeadWidth
	return &work{
		x: each(s.Width), normed: each(s.Width), queries: each(heads), summed: each(heads),
		added: each(s.Width), gate: each(s.Wide), up: each(s.Wide),
		keys: make([][]float32, rows), values: make([][]float32, rows),
	}
}
