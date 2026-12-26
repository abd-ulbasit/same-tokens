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

const usage = "usage: gate evidence|milestone-1|milestone-5|vllm|tables FOLDER"

// reference is where the outside reference lies, seen from the top of the
// repository, which is where make and the scripts run the gate.
const reference = "reference"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out, errs io.Writer) int {
	checks := map[string]func(string) ([]string, error){
		"evidence": quiet(gate.Evidence), "milestone-1": quiet(gate.Milestone1), "tables": quiet(gate.Tables),
		"milestone-5": func(dir string) ([]string, error) { return gate.Milestone5(dir, reference) },
		"vllm":        gate.VLLM,
	}
	if len(args) != 2 || checks[args[0]] == nil {
		fmt.Fprintln(errs, usage)
		return 2
	}
	notes, err := checks[args[0]](args[1])
	for _, note := range notes {
		fmt.Fprintf(out, "note    %s\n", note)
	}
	if err != nil {
		fmt.Fprintln(errs, err)
		fmt.Fprintf(errs, "gate %s %s: FAILED\n", args[0], args[1])
		return 1
	}
	fmt.Fprintf(out, "ok      gate %s %s\n", args[0], args[1])
	return 0
}

// quiet is a check that has nothing to note.
func quiet(check func(string) error) func(string) ([]string, error) {
	return func(dir string) ([]string, error) { return nil, check(dir) }
}
