package engine

import (
	"fmt"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

// Row is one token of one request.
type Row struct {
	Token, Position int             // positions count from 0
	Blocks          []*memory.Block // from position 0 on. Step writes at Position and reads all up to Position
	WantScores      bool
	// Watch may be nil. It is given the layer values of this row under the names
	// in report.Parts, each part as it was made: queries and keys before they are
	// turned, "attention" and "think" before they are added. "scores" comes only
	// with WantScores. numbers may be read only during the call.
	Watch func(part string, layer int, numbers []float32)
}

// place is where in memory a row writes: a block and a position inside it.
type place struct {
	block    *memory.Block
	position int
}

// check refuses, before anything is written, what can be seen to be wrong in the
// rows themselves. It cannot see that an earlier position of a block was written
// with another token, or that a block belongs to another request: getting that
// right is the caller's duty.
func (m *Model) check(rows []Row, threads int) error {
	if threads < 1 {
		return fmt.Errorf("%d threads, want at least 1", threads)
	}
	taken := map[place]int{}
	for r, row := range rows {
		if err := m.checkRow(row); err != nil {
			return fmt.Errorf("row %d (token %d, position %d): %w", r, row.Token, row.Position, err)
		}
		size := row.Blocks[0].Positions()
		writes := place{row.Blocks[row.Position/size], row.Position % size}
		if other, ok := taken[writes]; ok {
			return fmt.Errorf("row %d (token %d, position %d) writes the same position of the same block as row %d",
				r, row.Token, row.Position, other)
		}
		taken[writes] = r
	}
	return nil
}

func (m *Model) checkRow(row Row) error {
	if row.Token < 0 || row.Token >= m.sizes.Vocabulary {
		return fmt.Errorf("token %d: there are %d", row.Token, m.sizes.Vocabulary)
	}
	if row.Position < 0 || row.Position >= m.sizes.Positions {
		return fmt.Errorf("position %d: there are %d", row.Position, m.sizes.Positions)
	}
	if len(row.Blocks) == 0 {
		return fmt.Errorf("0 blocks")
	}
	for i, b := range row.Blocks {
		if b == nil {
			return fmt.Errorf("block %d is nil", i)
		}
		// Twice in the list, one position would overwrite what another stored.
		if first := slices.Index(row.Blocks, b); first < i {
			return fmt.Errorf("block %d is block %d again", i, first)
		}
		if size := b.Positions(); size < 1 || size != row.Blocks[0].Positions() {
			return fmt.Errorf("block %d holds %d positions, block 0 holds %d", i, size, row.Blocks[0].Positions())
		}
		// A block of another pool. Asking for the last layer makes At panic here
		// on a block with too few, before the step has written anything.
		if keys, _ := b.At(m.sizes.Layers-1, 0); len(keys) != m.sizes.Keys*m.sizes.HeadWidth {
			return fmt.Errorf("block %d holds keys of %d numbers per position, want %d",
				i, len(keys), m.sizes.Keys*m.sizes.HeadWidth)
		}
	}
	if size := row.Blocks[0].Positions(); row.Position/size >= len(row.Blocks) {
		return fmt.Errorf("%d blocks of %d positions do not reach it", len(row.Blocks), size)
	}
	return nil
}
