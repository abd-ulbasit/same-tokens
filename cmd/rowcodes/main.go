// Command rowcodes prints, for each row of a results file, its name and either
// "counts" or the code of its refusal, and nothing else.
//
// It exists for the rehearsal of the second server (scripts/vllm-table.sh),
// which may keep codes and sizes only. The table and the judge's words for a
// refusal can hold how many answers changed, so neither can be kept. If it were
// wrong, a number that nobody may see before the real run would be in the log of
// a rehearsal.
package main

import (
	"fmt"
	"io"
	"os"
	"strconv"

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
	return nil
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
