package main

// One run: the model is loaded once and the questions are answered one after the
// other.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"github.com/abd-ulbasit/same-tokens/internal/answer"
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
	model, hash, err := loadModel(o)
	if err != nil {
		return err
	}
	r := report.Run{SHA256: hash}
	// Before the first question, so that the run's own work is not in it.
	if r.Load, err = o.load(); err != nil {
		return err
	}
	if err := answerAll(&r, model, o, ask, progress); err != nil {
		return err
	}
	return keep(o.out, r)
}

// loadModel hashes the very bytes it loads: the file could change between two
// reads.
func loadModel(o options) (*engine.Model, string, error) {
	file, err := os.ReadFile(o.model)
	if err != nil {
		return nil, "", fmt.Errorf("reading the model: %w", err)
	}
	model, err := engine.Load(file, o.sizes)
	if err != nil {
		return nil, "", fmt.Errorf("%s with -sizes %s: %w", o.model, o.sizeName, err)
	}
	hash := sha256.Sum256(file)
	return model, hex.EncodeToString(hash[:]), nil
}

// answerAll adds the answers, the layer values and the largest step to r.
func answerAll(r *report.Run, model *engine.Model, o options, ask report.Ask, progress io.Writer) error {
	for i, question := range ask.Questions {
		settings := answer.Settings{Length: ask.Length, Threads: o.threads, Piece: o.piece}
		for _, w := range ask.Watch {
			if w.Question == i+1 {
				settings.Watch = append(settings.Watch, w.Position)
			}
		}
		// The number Step is given: sums starts that many for a multiplication and
		// does not count which of them got work.
		r.Threads = settings.Threads
		result, err := answer.Run(model, poolFor(o.sizes, question, ask.Length), question, settings)
		if err != nil {
			return fmt.Errorf("%s: answering question %d of %d: %w", o.ask, i+1, len(ask.Questions), err)
		}
		for _, v := range result.Values {
			v.Question = i + 1
			r.Values = append(r.Values, v)
		}
		r.Answers = append(r.Answers, result.Answer)
		r.LargestStep = max(r.LargestStep, result.LargestStep)
		fmt.Fprintf(progress, "question %d of %d: %d tokens read, %d written, %.2f s\n",
			i+1, len(ask.Questions), len(question), len(result.Tokens), result.Last)
	}
	return nil
}

// poolFor makes the pool of one question: just the blocks for the positions that
// are read, which are all but the one of the last token of the answer. All blocks
// of a pool take their memory at once, so a pool for the longest question the
// model can have would hold far more than a question needs.
func poolFor(s engine.Sizes, question []int, length int) *memory.Pool {
	read := len(question) + length - 1
	return memory.NewPool(s.Layers, s.Keys*s.HeadWidth, blockPositions, (read+blockPositions-1)/blockPositions)
}
