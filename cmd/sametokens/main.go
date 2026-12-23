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
)

const usage = `usage:
  sametokens run -o FILE -limit N -memory N -low-memory N [flags] -- COMMAND...
  sametokens speed -o FILE -limit N -memory N [flags] -- COMMAND...
  sametokens show [-speed SPEED-FILE] FILE
flags: -questions FILE -length N -at-once N -cuts N,N (run only) -start-limit TIME -answer-limit TIME -logs DIR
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
	os.Exit(sametokens(os.Args[1:], os.Stdout, os.Stderr))
}

func sametokens(args []string, stdout, stderr io.Writer) int {
	refused, err := dispatch(args, stdout, stderr)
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
func dispatch(args []string, stdout, stderr io.Writer) (refused bool, err error) {
	if len(args) == 0 {
		return false, fmt.Errorf("%w: no command", errUsage)
	}
	switch args[0] {
	case "run":
		return runCommand(args[1:], stdout, stderr)
	case "speed":
		return speedCommand(args[1:], stdout, stderr)
	case "show":
		return showCommand(args[1:], stdout)
	}
	return false, fmt.Errorf("%w: there is no command %q", errUsage, args[0])
}
