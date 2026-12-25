// Command sametokens runs the situations against a server, writes down what it
// saw and prints the table that judge gives for it.
//
// It exists to tie the parts together: package situations runs, package record
// keeps, package judge decides and package table prints. If it were wrong, a
// result could be lost or an old one taken for new, a server could be left
// running, or a script could read a refused result as one that counts.
//
// Standard output carries the table and nothing else, because a kept table is
// compared byte for byte with a new one. Everything else goes to standard error.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/abd-ulbasit/same-tokens/internal/situations"
)

const usage = `usage:
  sametokens run -o FILE -limit N -memory N -low-memory N [flags] -- COMMAND...
  sametokens speed -o FILE -limit N -memory N [flags] -- COMMAND...
  sametokens price -server engine -o FILE -memory N -switch=ARGUMENT [flags] -- COMMAND...
  sametokens show [-speed SPEED-FILE] FILE      (a results file, or a price file without -speed)
flags: -questions FILE -length N -at-once N -start-limit TIME -answer-limit TIME -logs DIR
       (-length is 128 answer tokens, and 64 for price)
       -also FILE (more than once: a file of the server that COMMAND does not name)
       -cuts N,N (run only); -server llama.cpp|engine|vllm (run; price takes engine alone)
       (only llama.cpp takes -limit)
In COMMAND, put quotes around '{port}', '{memory}' and '{limit}'.
`

// The exit codes. 0: every row, or the price, counts, whatever it says.
const (
	exitRefused = 1 // something is refused
	exitFailed  = 2 // the tool could not run, or it was used wrongly
)

// errUsage marks a command line that was not understood.
var errUsage = errors.New("wrong usage")

func main() {
	os.Exit(sametokens(os.Args[1:], os.Stdout, os.Stderr, situations.Load))
}

func sametokens(args []string, stdout, stderr io.Writer, load func() (float64, error)) int {
	refused, err := dispatch(args, stdout, stderr, load)
	switch {
	case errors.Is(err, context.Canceled):
		fmt.Fprintln(stderr, "sametokens: stopped by a signal. The servers were killed and no results file was written.")
	case errors.Is(err, errUsage):
		fmt.Fprintf(stderr, "sametokens: %v\n%s", err, usage)
	case err != nil:
		fmt.Fprintf(stderr, "sametokens: %v\n", err)
	case refused:
		return exitRefused
	default:
		return 0
	}
	return exitFailed
}

// dispatch runs one command. refused says that something it printed is refused.
func dispatch(args []string, stdout, stderr io.Writer, load func() (float64, error)) (refused bool, err error) {
	if len(args) == 0 {
		return false, fmt.Errorf("%w: no command", errUsage)
	}
	switch args[0] {
	case "run":
		return runCommand(args[1:], stdout, stderr)
	case "speed":
		return speedCommand(args[1:], stdout, stderr)
	case "price":
		return priceCommand(interruptible(), args[1:], stdout, stderr, load)
	case "show":
		return showCommand(args[1:], stdout)
	}
	return false, fmt.Errorf("%w: there is no command %q", errUsage, args[0])
}
