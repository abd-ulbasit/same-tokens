package main

// The ask file. Package report checks its form and no ranges, so they are all
// checked here, before the model is read: a run takes minutes.

import (
	"fmt"
	"os"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// readAsk reads the ask file and refuses what the engine could not answer.
func readAsk(path string, sizes engine.Sizes) (report.Ask, error) {
	file, err := os.Open(path)
	if err != nil {
		return report.Ask{}, fmt.Errorf("reading the ask file: %w", err)
	}
	defer file.Close()
	ask, err := report.ReadAsk(file)
	if err == nil {
		err = checkQuestions(ask, sizes)
	}
	if err == nil {
		err = checkWatch(ask)
	}
	if err == nil {
		err = checkArrives(ask)
	}
	if err != nil {
		return report.Ask{}, fmt.Errorf("%s: %w", path, err)
	}
	return ask, nil
}

// checkQuestions names places as the file has them, counted from 0, and adds the
// question's number, counted from 1.
func checkQuestions(ask report.Ask, sizes engine.Sizes) error {
	if ask.Length < 1 {
		return fmt.Errorf("length: %d, want 1 token or more", ask.Length)
	}
	if len(ask.Questions) == 0 {
		return fmt.Errorf("questions: there is none")
	}
	for i, question := range ask.Questions {
		if len(question) == 0 {
			return fmt.Errorf("questions[%d] (question %d): it is empty", i, i+1)
		}
		for n, token := range question {
			if token < 0 || token >= sizes.Vocabulary {
				return fmt.Errorf("questions[%d][%d] (question %d): token %d, the model has 0 to %d",
					i, n, i+1, token, sizes.Vocabulary-1)
			}
		}
		// Written as a difference: the sum of the two could overflow.
		if ask.Length > sizes.Positions-len(question) {
			return fmt.Errorf("questions[%d] (question %d): %d tokens and %d of the answer, the model has %d positions",
				i, i+1, len(question), ask.Length, sizes.Positions)
		}
	}
	return nil
}

// checkWatch needs questions that checkQuestions has passed.
func checkWatch(ask report.Ask) error {
	seen := map[report.Place]int{}
	for i, w := range ask.Watch {
		if w.Question < 1 || w.Question > len(ask.Questions) {
			return fmt.Errorf("watch[%d]: there is no question %d, they count from 1 to %d",
				i, w.Question, len(ask.Questions))
		}
		if w.Position < 0 {
			return fmt.Errorf("watch[%d]: position %d, they count from 0", i, w.Position)
		}
		// Before it there are no scores, and a block found in another question's
		// is never calculated for this one: values would be missing from the run.
		if last := len(ask.Questions[w.Question-1]) - 1; w.Position < last {
			return fmt.Errorf("watch[%d]: position %d of question %d comes before its last token, at %d: "+
				"it has no scores, and no values at all if its block is shared", i, w.Position, w.Question, last)
		}
		// The last token of the answer is never sent back in.
		read := len(ask.Questions[w.Question-1]) + ask.Length - 1
		if w.Position >= read {
			return fmt.Errorf("watch[%d]: position %d of question %d is never read: positions 0 to %d are",
				i, w.Position, w.Question, read-1)
		}
		if first, ok := seen[w]; ok {
			return fmt.Errorf("watch[%d]: the same place as watch[%d]", i, first)
		}
		seen[w] = i
	}
	return nil
}

// mostArrives bounds the steps of an empty line that are waited through: each of
// them is a line of the run file.
const mostArrives = 1_000_000

// checkArrives also runs when the questions are answered alone, where arrivals
// are not used: an ask file is right or it is not.
func checkArrives(ask report.Ask) error {
	if len(ask.Arrives) != 0 && len(ask.Arrives) != len(ask.Questions) {
		return fmt.Errorf("arrives: %d entries, want one for each of %d questions", len(ask.Arrives), len(ask.Questions))
	}
	for i, step := range ask.Arrives {
		if step < 0 || step > mostArrives {
			return fmt.Errorf("arrives[%d] (question %d): step %d, want 0 to %d", i, i+1, step, mostArrives)
		}
	}
	return nil
}

// checkBlocks refuses a question that could never be answered with so many
// blocks, and more blocks than all questions could use together, each with its
// own: they are all made, and take their memory, before the first step.
func checkBlocks(ask report.Ask, blocks int) error {
	most := 0
	for i, question := range ask.Questions {
		need := blocksFor(question, ask.Length)
		if need > blocks {
			return fmt.Errorf("questions[%d] (question %d): it needs %d blocks of %d positions, -blocks is %d",
				i, i+1, need, blockPositions, blocks)
		}
		most += need
	}
	if blocks > most {
		return fmt.Errorf("-blocks is %d, the %d questions can use at most %d", blocks, len(ask.Questions), most)
	}
	return nil
}
