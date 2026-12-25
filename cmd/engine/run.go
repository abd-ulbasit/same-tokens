package main

// One run: the model is loaded once, the questions are answered and the run file
// is written. answering.go answers them.

import (
	"fmt"
	"io"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// blockPositions is the size of a block, from the design.
const blockPositions = 16

// answerAsk makes the run file of o, or no file at all.
func answerAsk(o options, progress io.Writer) error {
	if err := canWrite(o.out); err != nil {
		return err
	}
	ask, err := readAsk(o.ask, o.sizes)
	if err != nil {
		return err
	}
	// Now, and not when the question joins the line: that can be minutes later.
	if o.together != 0 {
		if err := checkBlocks(ask, o.blocks); err != nil {
			return fmt.Errorf("%s: %w", o.ask, err)
		}
	}
	model, err := loadModel(o)
	if err != nil {
		return err
	}
	r := report.Run{SHA256: o.sizes.File}
	// Before the first question, so that the run's own work is not in it.
	if r.Load, err = o.load(); err != nil {
		return err
	}
	if err := answerAll(&r, model, o, ask, progress); err != nil {
		return err
	}
	return keep(o.out, r)
}

// loadModel loads the one file that o.sizes names, so o.sizes.File is the sha256
// of the bytes the model was made from.
func loadModel(o options) (*engine.Model, error) {
	model, err := engine.Load(o.model, o.sizes)
	if err != nil {
		return nil, fmt.Errorf("-sizes %s: %w", o.sizeName, err)
	}
	model.BreakRule1 = o.breakRule1
	return model, nil
}

// blocksFor is how many blocks one question needs: just those of the positions
// that are read, which are all but the one of the last token of the answer.
func blocksFor(question []int, length int) int {
	return (len(question) + length - 1 + blockPositions - 1) / blockPositions
}

// newPool makes all its blocks at once, and they take their memory at once. So a
// question alone gets only those it needs: a pool for the longest question the
// model can have would hold far more than that.
func newPool(s engine.Sizes, blocks int) *memory.Pool {
	return memory.NewPool(s.Layers, s.Keys*s.HeadWidth, blockPositions, blocks)
}
