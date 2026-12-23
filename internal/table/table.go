// Package table prints the rows that judge worked out, under a line that says
// which server, model file, processor and largest step they are about.
//
// It exists so that a result is read with what limits it. It judges nothing and
// works out no number. If it were wrong, a refused run would look like a
// result, requests that were only sent together would be called "together", or
// a table would be read as saying more than it can.
package table

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The widths of the columns and of the page. The last column holds any count of
// pushes, and the longest name of a situation fits in the first.
const (
	nameWidth    = 40
	changedWidth = 14
	atWidth      = 14
	stepWidth    = 21
	width        = 108
	reasonAt     = nameWidth + changedWidth
)

const killNote = "Killed rows: the first half of a kill is checked less. A killed server never reports what it wrote. " +
	"We only have the count inside each event, and that does not show other traffic."

const scopeNote = "This table is about what happened in these situations, for this model, on this type of processor."

// Print writes the table to w. A price is given only for a table made with a
// largest step of 1; with nil there is no line about speed.
func Print(w io.Writer, h record.Head, rows []judge.Row, price *judge.Price) error {
	var out bytes.Buffer // one write at the end, so no error can slip through
	printHead(&out, h)
	first := fmt.Sprintf("%d questions, %d tokens each", h.Questions, h.Length)
	printLine(&out, first, "changed", "changed at", "requests per step", "pushed out")
	for _, row := range rows {
		printRow(&out, row)
	}
	if price != nil {
		printPrice(&out, *price)
	}
	out.WriteByte('\n')
	killed := func(r judge.Row) bool { return r.Name == record.Killed && !isRefused(r.Code, r.Refused) }
	if slices.ContainsFunc(rows, killed) {
		printWrapped(&out, "", killNote)
	}
	printWrapped(&out, "", scopeNote)
	if _, err := out.WriteTo(w); err != nil {
		return fmt.Errorf("printing the table: %w", err)
	}
	return nil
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
	at := "-"
	switch {
	case row.First != 0 && row.First == row.Last:
		at = strconv.Itoa(row.First)
	case row.First != 0:
		at = fmt.Sprintf("%d to %d", row.First, row.Last)
	}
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

// atLeast cuts to one decimal and does not round up: the number is a lower
// bound and must stay one. The small addition keeps 2.3 from showing as 2.2.
func atLeast(x float64) string {
	return strconv.FormatFloat(math.Floor(x*10+1e-9)/10, 'f', 1, 64)
}

func printRefused(out *bytes.Buffer, name string, code judge.Code, words string) {
	if words == "" {
		words = "no reason given, code " + string(code)
	}
	lead := fmt.Sprintf("%-*s%-*s", nameWidth, fitName(out, name), changedWidth, "REFUSED")
	printWrapped(out, lead, words)
}

func printPrice(out *bytes.Buffer, p judge.Price) {
	const name = "speed when sent together"
	if isRefused(p.Code, p.Refused) {
		printRefused(out, name, p.Code, p.Refused)
		return
	}
	words := fmt.Sprintf("%.1f times slower than with the normal largest step (%.1f to %.1f)", p.Ratio, p.Low, p.High)
	if p.Ratio < 1 {
		words = fmt.Sprintf("speed with the normal largest step over this one: %.1f (%.1f to %.1f)", p.Ratio, p.Low, p.High)
	}
	printWrapped(out, fmt.Sprintf("%-*s", nameWidth, name), words)
}
