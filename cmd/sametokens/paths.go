package main

// price: what the safe path of our engine costs, from its own rounds to the file
// and to what judge makes of it.

import (
	"context"
	"fmt"
	"io"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/situations"
	"github.com/abd-ulbasit/same-tokens/internal/table"
)

// priceCommand is run for the price. load reads the machine's load.
func priceCommand(ctx context.Context, args []string, stdout, stderr io.Writer,
	load func() (float64, error)) (bool, error) {
	o, err := parseOptions("price", args)
	if err != nil {
		return false, err
	}
	j, err := prepare(o, stderr)
	if err != nil {
		return false, err
	}
	defer j.file.drop()
	fmt.Fprintln(stderr, "sametokens: the price starts 16 engines, one after the other.")
	p, err := situations.Price(ctx, j.plan, o.fastSwitch, load)
	if err != nil {
		return false, explain(err)
	}
	p.QuestionsSHA256 = j.sum
	if err := j.file.keep(func(w io.Writer) error { return record.WritePrice(w, p) }, j.plan.Logs); err != nil {
		return false, explain(err)
	}
	fmt.Fprintf(stderr, "sametokens: the results are in %s\n", o.out)
	// From the file, so that this is what the file gives later too.
	kept, err := readFile(o.out, record.ReadPrice)
	if err != nil {
		return false, err
	}
	paths := judge.PathPrice(kept)
	if err := table.Price(stdout, kept, paths); err != nil {
		return false, err
	}
	// The judge's words for a price that stopped early count the engines. Why it
	// stopped is said under them, and to whoever reads only the errors.
	why := stoppedRound(p.Rounds)
	fmt.Fprint(stderr, why)
	if _, err := io.WriteString(stdout, why); err != nil {
		return false, fmt.Errorf("printing why the price stopped: %w", err)
	}
	return paths.Code != judge.Counts, nil
}

// stoppedRound says what went wrong in the round that ended the price, or "".
func stoppedRound(rounds []record.PriceRound) string {
	for i, round := range rounds {
		if round.Run.Problem != "" {
			return fmt.Sprintf("sametokens: round %d: %s\n", i+1, round.Run.Problem)
		}
	}
	return ""
}
