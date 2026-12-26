// Command rowcodes prints, for each row of a results file, its name and either
// "counts" or the code of its refusal. Below them it prints, once each, the words
// of what stopped a run or a kill. Nothing else.
//
// It exists for the rehearsal of the second server (scripts/vllm-table.sh),
// which may keep no answers and no number of changed answers. The table and the
// judge's words for a refusal can hold that number, so neither can be kept. The
// words of what stopped a run are written before any answer is compared, and say
// why a rehearsal failed. If it were wrong, an answer or a number that nobody may
// see before the real run would be in the log of a rehearsal.
package main

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run returns 0 when the rows were printed, whatever their codes, and 2 else.
func run(args []string, stdout, stderr io.Writer) int {
	if err := printCodes(args, stdout); err != nil {
		fmt.Fprintf(stderr, "rowcodes: %v\n", err)
		return 2
	}
	return 0
}

func printCodes(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: rowcodes FILE, got %d arguments", len(args))
	}
	file, err := os.Open(args[0])
	if err != nil {
		return fmt.Errorf("reading the results: %w", err)
	}
	defer file.Close()
	r, err := record.Read(file)
	if err != nil {
		return fmt.Errorf("%s: %w", args[0], err)
	}
	for _, row := range judge.Table(r) {
		if _, err := fmt.Fprintf(stdout, "%s\t%s\n", name(row), code(row)); err != nil {
			return fmt.Errorf("printing the codes: %w", err)
		}
	}
	for _, words := range problems(r) {
		if _, err := fmt.Fprintf(stdout, "why\t%s\n", words); err != nil {
			return fmt.Errorf("printing the words: %w", err)
		}
	}
	return nil
}

// What of a server's reply can stand in an error: everything from the first
// quote mark to the last, or to the end when there is only one, and a number
// that did not fit. It is not one quoted text after the other: record.Clean takes
// the backslashes before an inner quote for a path, and the pairs are lost.
var quoted = regexp.MustCompile(`(?s)".*"|".*$|number -?[0-9][^ ]*`)

// hidden leaves a quoted piece only when it is a server's refusal. A piece of a
// reply to a question can hold the answer, also when it is cut short or is one
// event of a stream, so whatever is not plainly a refusal is not shown.
func hidden(piece string) string {
	if strings.HasPrefix(piece, "number ") {
		return "number (not shown)"
	}
	if len(piece) < 2 || !strings.HasSuffix(piece, `"`) { // one quote mark, no partner
		return fmt.Sprintf("(%d bytes, not shown)", len(piece))
	}
	said, err := strconv.Unquote(piece)
	if err != nil { // two texts, or one that cleaning broke
		return fmt.Sprintf("(%d bytes, not shown)", len(piece)-2)
	}
	refusal := strings.Contains(said, `"error"`)
	for _, answer := range []string{`choices`, `token_ids`, `"text"`} {
		refusal = refusal && !strings.Contains(said, answer)
	}
	if refusal {
		return piece
	}
	return fmt.Sprintf("(%d bytes, not shown)", len(said))
}

// problems are the words of what stopped the runs and kills, each once, each on
// one line.
func problems(r record.Record) []string {
	var found []string
	add := func(words string) {
		words = quoted.ReplaceAllStringFunc(words, hidden)
		words = strings.TrimSpace(strings.ReplaceAll(words, "\n", " "))
		if words != "" && !slices.Contains(found, words) {
			found = append(found, words)
		}
	}
	for _, run := range r.Runs {
		add(run.Problem)
	}
	for _, kill := range r.Kills {
		add(kill.Problem)
	}
	return found
}

// name is what tells the rows apart: cuts and runs are the plan's, not results.
func name(row judge.Row) string {
	name := row.Name
	if row.Cut != 0 {
		name += ", cut " + strconv.Itoa(row.Cut)
	}
	if row.Run != 0 {
		name += ", run " + strconv.Itoa(row.Run)
	}
	return name
}

func code(row judge.Row) string {
	switch {
	case row.Code != judge.Counts:
		return string(row.Code)
	case row.Refused != "": // words without a code are a refusal too
		return "refused"
	}
	return "counts"
}
