package main

// The price on its own. Package table prints it only under a table made with
// one token per step, and "speed" has no table.

import (
	"fmt"
	"io"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/table"
)

// printPrice puts what was measured around the lines that package table words.
func printPrice(w io.Writer, h record.Head, limit int, p judge.Price) error {
	text := fmt.Sprintf("%d questions, %d tokens each, %s. Normal is a largest step of %d.\n",
		h.Questions, h.Length, h.Processor, limit)
	text += table.PriceLines(p)
	if p.Code == judge.Counts {
		text += fmt.Sprintf("tokens written per second: %.1f normal, %.1f with 1\n", p.Normal, p.One)
	}
	text += "This is about these questions, for this model, on this type of processor.\n"
	if _, err := io.WriteString(w, text); err != nil {
		return fmt.Errorf("printing the price: %w", err)
	}
	return nil
}
