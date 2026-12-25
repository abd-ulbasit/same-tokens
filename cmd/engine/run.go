package main

// One run: the model is loaded once, the questions are answered and the run file
// is written. answering.go answers them.
//
// The file is made under its own name before the run, and only if nothing is
// there, so of two engines with one name only one starts. When the run fails it
// is removed. An engine that is killed removes nothing and leaves an empty or
// half file, which package report refuses.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// blockPositions is the size of a block, from the design.
const blockPositions = 16

// answerAsk makes the run file of o, or no file at all.
func answerAsk(o options) error {
	return intoNewFile(o.out, func(out io.Writer) error {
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
		if err := answerAll(&r, model, o, ask); err != nil {
			return err
		}
		if err := report.WriteRun(out, r); err != nil {
			return fmt.Errorf("writing %s: %w", o.out, err)
		}
		return nil
	})
}

// intoNewFile makes the file at path and has fill write it. The file stays only
// if all of that went well, and only a file that was made here is removed.
func intoNewFile(path string, fill func(io.Writer) error) (err error) {
	// O_EXCL looks and makes in one step, and follows no link.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	switch {
	case errors.Is(err, fs.ErrExist):
		return fmt.Errorf("%s exists already: remove it first, or give -out another name", path)
	case err != nil:
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	made, err := file.Stat()
	if err != nil {
		return fmt.Errorf("cannot write %s: %w", path, errors.Join(err, file.Close()))
	}
	// A run takes minutes: somebody may take the empty file away, and then the
	// name can lead to another engine's file.
	ours := func() bool {
		now, err := os.Lstat(path)
		return err == nil && os.SameFile(now, made)
	}
	kept := false
	// Deferred, so that a panic removes the file too.
	defer func() {
		if !kept && ours() {
			err = errors.Join(err, os.Remove(path))
		}
	}()
	if err := fill(file); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if !ours() {
		return fmt.Errorf("%s is no longer the file that was made for this run: the run is lost", path)
	}
	kept = true
	return nil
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
