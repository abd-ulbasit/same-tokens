package schedule

// One random round, played on the line and watched from outside: by what the
// engine shows of each row while it calculates it, and by who holds which block.

import (
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

type played struct {
	happened
	run report.Run // the log, the answers and the engine's counts
	// The pairs of IDs, lower first, that held one block at the same time.
	together map[[2]int]bool
}

// life is one request as the watcher knows it.
type life struct {
	read   map[int]bool // positions it has ever had a row at
	next   int          // after its last row; 0 after a push-out
	pushed bool         // at least once
}

type watcher struct {
	t     *testing.T
	where string
	line  *Line
	round round
	lives []life // by ID - 1
	// Of the step that is being calculated.
	rows [][2]int    // ID and position of every row the engine took
	held map[int]int // by ID: blocks it holds while its rows are calculated
	free int         // free blocks then: planned, and nothing given back yet
	lost int         // times somebody lost blocks, to be held against Line.Pushed
	// The numbers of each finished block as they were when it was filled.
	filled map[*memory.Block][]uint32
	got    played
}

// play answers the requests of one round and fails on whatever is wrong on the
// way. It does not compare with alone and does not ask the judge.
func play(t *testing.T, m *engine.Model, r round, where string) played {
	t.Helper()
	// A refusal of the pool is a panic: without this the seed would be lost.
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("%s: panic: %v", where, p)
		}
	}()
	p := pool(r.positions, r.blocks)
	w := &watcher{t: t, where: where, line: New(m, p, r.settings), round: r,
		lives: make([]life, len(r.requests)), filled: map[*memory.Block][]uint32{}}
	w.got.together = map[[2]int]bool{}
	w.got.run = report.Run{Together: r.settings.Together, Blocks: r.blocks,
		Answers: make([]report.Answer, len(r.requests))}
	// most: every step with a line gives the oldest a row, and it is never
	// pushed out, so no run has more such steps than all have positions.
	tokens, most, worked := 0, 0, 0
	for _, q := range r.requests {
		tokens += len(q.Question) + q.Length
		most += len(q.Question) + q.Length - 1
		w.lives[q.ID-1].read = map[int]bool{}
	}
	steps, rows := m.Steps, m.Rows
	added := 0
	for clock := 0; added < len(r.requests) || w.line.Len() > 0; clock++ {
		// The second limit is the design's; the first is much tighter.
		if worked > most || clock > 30+20*tokens {
			t.Fatalf("%s: %d steps and %d requests are still in the line", where, clock, w.line.Len())
		}
		added += w.arrive(clock)
		if w.line.Len() > 0 {
			worked++
		}
		w.step()
	}
	w.got.run.Counted = report.Counted{Steps: m.Steps - steps, Rows: m.Rows - rows}
	if p.Free() != p.Blocks() || p.Check(nil) != nil {
		t.Fatalf("%s: %d of %d blocks free at the end, %v", where, p.Free(), p.Blocks(), p.Check(nil))
	}
	for i, q := range r.requests {
		if n := len(w.got.run.Answers[i].Tokens); n != q.Length {
			t.Fatalf("%s: question %d has %d tokens, want %d", where, q.ID, n, q.Length)
		}
	}
	return w.got
}

func (w *watcher) arrive(clock int) (added int) {
	for i, q := range w.round.requests {
		if w.round.arrives[i] != clock {
			continue
		}
		q.Watch = func(position int) func(string, int, []float32) {
			return func(part string, _ int, _ []float32) {
				if part == "embed" { // once for each row, before it reads anything
					w.calculating(q.ID, position)
				}
			}
		}
		if err := w.line.Add(q); err != nil {
			w.t.Fatalf("%s: %v", w.where, err)
		}
		added++
	}
	return added
}

// calculating is called from inside engine.Step: the step is planned, and nobody
// has given a block back yet.
func (w *watcher) calculating(id, position int) {
	w.rows = append(w.rows, [2]int{id, position})
	i := slices.IndexFunc(w.line.line, func(r *request) bool { return r.ID == id })
	at := position / w.round.positions
	if i < 0 || at >= len(w.line.line[i].held.Blocks) {
		w.t.Fatalf("%s: question %d has a row at position %d and no block there", w.where, id, position)
	}
	held := w.line.line[i].held.Blocks
	w.held[id], w.free = len(held), w.line.pool.Free()
	for _, other := range w.line.line {
		if other.ID == id {
			continue
		}
		if slices.Contains(other.held.Blocks, held[at]) {
			w.t.Fatalf("%s: question %d calculates position %d in a block that question %d holds too",
				w.where, id, position, other.ID)
		}
		if slices.ContainsFunc(held, func(b *memory.Block) bool { return slices.Contains(other.held.Blocks, b) }) {
			w.got.together[[2]int{min(id, other.ID), max(id, other.ID)}] = true
		}
	}
}

// before is what has to be known of the line before a step to say what the step
// did.
type before struct {
	known   map[int]int      // by ID: tokens it knows
	running map[*request]int // those that run and hold blocks: how many
	empty   map[*request]bool
}

func (w *watcher) step() {
	log := &w.got.run
	if w.line.Len() == 0 {
		log.Steps = append(log.Steps, [][3]int{})
		return
	}
	b := before{known: map[int]int{}, running: map[*request]int{}, empty: map[*request]bool{}}
	for i, r := range w.line.line {
		b.known[r.ID] = len(r.known)
		switch {
		case i >= w.line.running:
		case len(r.held.Blocks) > 0:
			b.running[r] = len(r.held.Blocks)
		default:
			b.empty[r] = true
		}
	}
	w.rows, w.held = nil, map[int]int{}
	tokens, parts, err := w.line.Step()
	if err != nil {
		w.t.Fatalf("%s: step %d: %v", w.where, len(log.Steps), err)
	}
	// Before anything else here goes by the count of those that run.
	w.whoRuns()
	// Those pushed out in this step first: their parts come in a later one.
	w.pushes(b)
	w.parts(b, parts)
	for _, token := range tokens {
		a := &log.Answers[token.ID-1]
		a.Tokens, a.Fingerprints = append(a.Tokens, token.Token), append(a.Fingerprints, token.Fingerprint)
		if token.Last != (len(a.Tokens) == w.round.requests[token.ID-1].Length) {
			w.t.Fatalf("%s: question %d: token %d has Last %v", w.where, token.ID, len(a.Tokens), token.Last)
		}
	}
	w.compareBlocks()
	w.compareWithAlone()
}

// whoRuns: no more run than are in the line or may run at once, one that does
// not run holds nothing, and nobody is further than its blocks reach. Also: the
// step had no more rows than the limit.
func (w *watcher) whoRuns() {
	l := w.line
	if limit := w.round.settings.Rows; limit > 0 && len(w.rows) > limit {
		w.t.Fatalf("%s: %d rows in one step, want at most %d", w.where, len(w.rows), limit)
	}
	if l.running > len(l.line) || l.running > w.round.settings.Together {
		w.t.Fatalf("%s: %d requests run, of %d in the line and %d at once",
			w.where, l.running, len(l.line), w.round.settings.Together)
	}
	for _, r := range l.line[l.running:] {
		if len(r.held.Blocks) > 0 {
			w.t.Fatalf("%s: question %d does not run and holds blocks", w.where, r.ID)
		}
	}
	for _, r := range l.line {
		if r.next > len(r.held.Blocks)*w.round.positions {
			w.t.Fatalf("%s: question %d is at position %d with %d blocks of %d", w.where, r.ID, r.next,
				len(r.held.Blocks), w.round.positions)
		}
	}
}

// pushes finds who ran and held blocks before the step, is still in the line and
// runs no more. It cannot have started again in the same step. Then it holds
// Line.Pushed against all who lost blocks, also those nobody saw holding any.
func (w *watcher) pushes(b before) {
	for i, r := range w.line.line {
		if i == w.line.running && b.empty[r] && w.gotABlock(r) {
			w.lost++
		}
		if i < w.line.running || b.running[r] == 0 {
			continue
		}
		w.lost++
		w.got.pushed++
		if len(w.got.run.Answers[r.ID-1].Tokens) > 0 {
			w.got.pushedInAnswer++
			if r.Temperature > 0 {
				w.got.pushedByChance++
			}
		}
		w.lives[r.ID-1].next, w.lives[r.ID-1].pushed = 0, true
	}
	if w.line.Pushed != w.lost {
		w.t.Fatalf("%s: step %d: Line.Pushed is %d, seen from outside %d", w.where, len(w.got.run.Steps),
			w.line.Pushed, w.lost)
	}
}

// gotABlock is for r that ran without blocks before the step and is now the
// first that does not run. One that another pushed out is never that: it frees
// nothing, so the next one goes too. So r pushed itself out, and lost something
// only if it had got a block on the way: then that block is free again, or
// others hold it too and it can be found.
func (w *watcher) gotABlock(r *request) bool {
	size := w.round.positions
	return w.free > 0 || len(r.known) > size && w.line.pool.Find(r.known[:size]) != nil
}

// parts writes the step into the log and counts what it did. The parts must be
// the rows the engine took, in the same order.
func (w *watcher) parts(b before, parts []Part) {
	size, has := w.round.positions, map[int]bool{}
	var entry [][2]int
	logged := [][3]int{}
	sum, read := 0, 0
	for _, part := range parts {
		logged = append(logged, [3]int{part.ID, part.Position, part.Rows})
		has[part.ID], sum, read = true, sum+part.Rows, read+w.held[part.ID]
		life := &w.lives[part.ID-1]
		for end := life.next + size; end <= part.Position; end += size {
			if life.read[end-1] {
				w.got.found++
			} else {
				w.got.shared++
			}
			if life.pushed {
				w.got.sharedAfterPush++
			}
		}
		for p := part.Position; p < part.Position+part.Rows; p++ {
			entry = append(entry, [2]int{part.ID, p})
			if life.read[p] {
				w.got.again++
			}
			life.read[p] = true
		}
		life.next = part.Position + part.Rows
		if life.next%size != 0 && life.next < b.known[part.ID] {
			w.got.cut++
		}
	}
	rows := w.rows
	if !slices.Equal(entry, rows) {
		w.t.Fatalf("%s: the line says it calculated %v, the engine took %v", w.where, entry, rows)
	}
	for _, r := range w.line.line[:w.line.running] {
		if limit := w.round.settings.Rows; !has[r.ID] && (limit == 0 || sum < limit) {
			w.got.waits++
		}
	}
	w.got.run.Steps = append(w.got.run.Steps, logged)
	w.got.run.LargestStep = max(w.got.run.LargestStep, len(rows))
	w.got.rows += len(rows)
	if len(parts) > 0 {
		w.got.steps++
	}
	if read > w.round.blocks {
		w.got.crowded++
	}
}
