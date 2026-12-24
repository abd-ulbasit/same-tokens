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
