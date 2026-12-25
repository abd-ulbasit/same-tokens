package schedule

// Who gets rows in a step. This follows "How a step is planned" in
// docs/milestones/3-interfaces.md, and is meant to be read beside it.

import "github.com/abd-ulbasit/same-tokens/internal/engine"

// plan is one step before it is calculated. parts[i] is the part of of[i], and
// the rows of the parts follow each other in rows.
type plan struct {
	rows  []engine.Row
	parts []Part
	of    []*request
}

// plan goes through the line from the oldest on. Requests start, share and take
// blocks and are pushed out here. Nothing is calculated.
func (l *Line) plan() plan {
	var p plan
	left := l.settings.Rows
	noLimit := left == 0
	for i := 0; i < len(l.line) && i < l.settings.Together && (noLimit || left > 0); i++ {
		r := l.line[i]
		if i == l.running { // r does not run yet
			// It starts when the free blocks hold all it has to read, also what it
			// may then find to share. Nobody overtakes.
			if l.blocksFor(len(r.known)) > l.pool.Free() {
				break
			}
			l.running++
		}
		if !l.room(r, i) {
			if i >= l.running {
				break // r was pushed out itself, and the next one does not run either
			}
			continue // r waits for a block that another is filling
		}
		// Up to the end of its block, its last known token or the step's room.
		size := l.pool.Positions()
		n := min(len(r.known)-r.next, len(r.held.Blocks)*size-r.next)
		if !noLimit {
			n = min(n, left)
			left -= n
		}
		p.add(r, n)
	}
	return p
}

// add gives r the next n rows.
func (p *plan) add(r *request, n int) {
	for position := r.next; position < r.next+n; position++ {
		row := engine.Row{
			Token: r.known[position], Position: position, Blocks: r.held.Blocks,
			// Only the last known token says what comes next.
			WantScores: position == len(r.known)-1,
		}
		if r.Watch != nil {
			row.Watch = r.Watch(position)
		}
		p.rows = append(p.rows, row)
	}
	p.parts = append(p.parts, Part{ID: r.ID, Position: r.next, Rows: n})
	p.of = append(p.of, r)
}

// room sees to it that the blocks of r, the i-th in line, have a place for its
// next position. It says no if r has to wait for a block that another is filling,
// or was pushed out itself: then i is no longer one of those that run.
func (l *Line) room(r *request, i int) bool {
	size := l.pool.Positions()
	for r.next == len(r.held.Blocks)*size {
		// A block that ends at or after the last known token gets no label, so
		// nobody shares it: the last token is then always calculated, and there
		// are scores, also when a question fills its blocks exactly.
		var label []int
		if end := r.next + size; end < len(r.known) {
			label = r.known[:end]
			if b := l.pool.Find(label); b != nil {
				if b.Filling() {
					return false
				}
				l.pool.Share(&r.held, b, label)
				r.next = end
				continue
			}
		}
		for l.pool.Free() == 0 {
			l.pushOut()
			if i >= l.running {
				return false
			}
		}
		l.pool.Take(&r.held, l.pool.Next(), label)
	}
	return true
}

// pushOut takes the blocks of the last request that runs. It starts again at
// position 0, with the tokens it has and in its place.
func (l *Line) pushOut() {
	l.running--
	r := l.line[l.running]
	// One that waits for its first block runs and holds nothing.
	if len(r.held.Blocks) > 0 {
		l.pool.Stop(&r.held)
		l.Pushed++
	}
	r.next = 0
}
