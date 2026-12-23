package main

// The price on its own. Package table prints it only under a table made with
// one token per step, and "speed" has no table.

import (
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// printPrice words and rounds as package table does, the ends of the range
// outwards.
func printPrice(w io.Writer, h record.Head, limit int, p judge.Price) error {
	const name = "speed with 1 token per step"
	text := fmt.Sprintf("%d questions, %d tokens each, %s. Normal is a largest step of %d.\n",
		h.Questions, h.Length, h.Processor, limit)
	if p.Code != judge.Counts {
		text += fmt.Sprintf("%s: REFUSED\n    %s\n", name, strings.Join(strings.Fields(p.Refused), " "))
	} else {
		text += fmt.Sprintf("%s: normal is %.2f times as fast (%.2f to %.2f)\n",
			name, p.Ratio, math.Floor(p.Low*100)/100, math.Ceil(p.High*100)/100)
		text += fmt.Sprintf("tokens written per second: %.1f normal, %.1f with 1\n", p.Normal, p.One)
	}
	text += "This is about these questions, for this model, on this type of processor.\n"
	if _, err := io.WriteString(w, text); err != nil {
		return fmt.Errorf("printing the price: %w", err)
	}
	return nil
}
