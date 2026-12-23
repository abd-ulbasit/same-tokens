// Command gate runs the checks of package gate on a folder of results and
// prints every problem. It exits with 0 only when there is none, with 1 for
// problems and with 2 when it was called wrongly. If it were wrong, a script
// could publish a folder that did not pass. It writes no file.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/abd-ulbasit/same-tokens/internal/gate"
)

const usage = "usage: gate evidence|milestone-1|tables FOLDER"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out, errs io.Writer) int {
	checks := map[string]func(string) error{
		"evidence": gate.Evidence, "milestone-1": gate.Milestone1, "tables": gate.Tables,
	}
	if len(args) != 2 || checks[args[0]] == nil {
		fmt.Fprintln(errs, usage)
		return 2
	}
	if err := checks[args[0]](args[1]); err != nil {
		fmt.Fprintln(errs, err)
		fmt.Fprintf(errs, "gate %s %s: FAILED\n", args[0], args[1])
		return 1
	}
	fmt.Fprintf(out, "ok      gate %s %s\n", args[0], args[1])
	return 0
}
