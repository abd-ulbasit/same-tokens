// Package table prints the rows that judge worked out, under lines that say
// which server, command, processor and largest step or path they are about, and
// the price of the safe path of our engine.
//
// It exists so that a result is read with what limits it. It judges nothing and
// works out no number. If it were wrong, a refused run would look like a
// result, a price would stand under a table it was not measured against, or a
// table would be read as saying more than it can.
package table

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The widths of the columns. The longest name of a situation fits in the first.
const (
	nameWidth    = 40
	changedWidth = 14
	atWidth      = 14
	stepWidth    = 21
)

const killNote = `Killed rows: the first half of a kill is checked less. A killed server never reports what it wrote. We only
have the count inside each event, and that does not show other traffic.
`

// killNoteVLLM stands in its place under a table of vLLM, whose log shows what
// its counters cannot.
const killNoteVLLM = `Killed rows: a killed server gives no counters afterwards. For the first half of a kill we have its log alone,
a line for each step.
`

// priceNote stands under every price, because a speed is only as good as the quiet it was measured in.
const priceNote = `    The range is rounded outwards. Other work changes a speed: the load before each round is in the speed file.
`

const notes = `changed at: the earliest and the latest position at which an answer first differs.
requests per step: a lower bound.
This table is about what happened in these situations, for this model, on this type of processor.
`

// vllmNotes say what a table of vLLM does not show, and which of its numbers
// rests on a log.
const vllmNotes = `Only tokens are compared: scores can differ where tokens do not.
"Sent together, calculated apart" is not here: with one token a step this server takes one request at a time.
How many tokens a push-out lost comes from this server's log alone: no counter checks that number.
`

// Print writes the table to w. A price is taken only for a table made with a
// largest step of 1; with nil there is no line about speed.
func Print(w io.Writer, h record.Head, rows []judge.Row, price *judge.Price) error {
	if price != nil && !oneTokenPerStep(h) {
		return errors.New("printing the table: a price was given, and not every server in the results file has a largest step of 1")
	}
	var out bytes.Buffer // one write at the end, so no error can slip through
	printHead(&out, h)
	first := fmt.Sprintf("%d questions, %d tokens each", h.Questions, h.Length)
	// Only our engine has a table of its own. Every other head is printed as
	// llama.cpp's: the judge refuses every row of a server it has no rules for.
	ours := h.Speaks == "engine"
	if ours {
		printEngineLine(&out, first, "changed", "changed at", "scores changed", "at", perStepHeading, "pushed out")
	} else {
		printLine(&out, first, "changed", "changed at", "requests per step", "pushed out")
	}
	for _, row := range rows {
		if ours {
			printEngineRow(&out, row)
		} else {
			printRow(&out, row)
		}
	}
	if price != nil {
		out.WriteString(PriceLines(*price))
	}
	out.WriteByte('\n')
	killed := func(r judge.Row) bool { return r.Name == record.Killed && !isRefused(r.Code, r.Refused) }
	if slices.ContainsFunc(rows, killed) {
		if h.Speaks == "vllm" {
			out.WriteString(killNoteVLLM)
		} else {
			out.WriteString(killNote)
		}
	}
	if ours {
		out.WriteString(engineNotes)
	} else {
		out.WriteString(notes)
	}
	if h.Speaks == "vllm" {
		out.WriteString(vllmNotes)
	}
	if _, err := out.WriteTo(w); err != nil {
		return fmt.Errorf("printing the table: %w", err)
	}
	return nil
}

func oneTokenPerStep(h record.Head) bool {
	other := func(s record.Server) bool { return s.LargestStep != 1 }
	return len(h.Servers) > 0 && !slices.ContainsFunc(h.Servers, other)
}

// isRefused takes either sign of a refusal, so that half of one hides the
// numbers too.
func isRefused(code judge.Code, words string) bool {
	return code != judge.Counts || words != ""
}

func rowName(row judge.Row) string {
	name := row.Name
	if row.Cut != 0 {
		name += ", cut " + strconv.Itoa(row.Cut)
	}
	if row.Run != 0 {
		name += ", run " + strconv.Itoa(row.Run)
	}
	return name
}

func printRow(out *bytes.Buffer, row judge.Row) {
	if isRefused(row.Code, row.Refused) {
		printRefused(out, rowName(row), row.Code, row.Refused)
		return
	}
	at := positions(row.First, row.Last)
	step := "-"
	switch {
	case row.PerCall > 0: // only with a largest step of 1, which allows 1 request
		step = "1, of " + atLeast(row.PerCall) + " per call"
	case row.PerStep > 0:
		step = atLeast(row.PerStep)
	}
	changed := fmt.Sprintf("%d of %d", row.Changed, row.Asked)
	printLine(out, rowName(row), changed, at, step, strconv.FormatInt(row.Pushed, 10))
}

// positions are where answers first differ, "-" when none does.
func positions(first, last int) string {
	switch {
	case first == 0:
		return "-"
	case first == last:
		return strconv.Itoa(first)
	}
	return fmt.Sprintf("%d to %d", first, last)
}

// atLeast cuts to one decimal and does not round up: the number is a lower
// bound and must stay one.
func atLeast(x float64) string {
	return strconv.FormatFloat(math.Floor(x*10)/10, 'f', 1, 64)
}

// printRefused gives the reason a line of its own, so that it cannot be taken
// for the columns of a result.
func printRefused(out *bytes.Buffer, name string, code judge.Code, words string) {
	if words == "" {
		words = "no reason given, code " + string(code)
	}
	fmt.Fprintf(out, "%-*sREFUSED\n    %s\n", nameWidth, fitName(out, name), plain(words))
}

// PriceLines words the price as it stands under a table, or its refusal. Every
// ratio is worded alike, above 1 or below it. The ends of the range are rounded
// outwards, so that it never looks narrower than it is.
func PriceLines(p judge.Price) string {
	const name = "speed with 1 token per step"
	if isRefused(p.Code, p.Refused) {
		var out bytes.Buffer
		printRefused(&out, name, p.Code, p.Refused)
		return out.String()
	}
	low, high := math.Floor(p.Low*100)/100, math.Ceil(p.High*100)/100
	return fmt.Sprintf("%s: normal is %.2f times as fast (%.2f to %.2f)\n", name, p.Ratio, low, high) + priceNote
}
