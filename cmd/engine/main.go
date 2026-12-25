// Command engine answers the questions of an ask file with our own engine, one at
// a time or several at once, and writes what it saw to a run file, with a log of
// what every step calculated. It is told no answers and says nothing about
// right or wrong: another program judges the file. With -serve it takes its
// questions over HTTP instead: see serve.go.
//
// It exists so that running and judging stay apart. If it were wrong, the file
// could say something that did not happen: another model's hash, numbers under
// the wrong question, a load that was never read, a log of steps that were never
// taken, half a run, or an old run replaced by a new one.
//
// Standard error says why there is no run, and where -serve listens. Nothing
// goes to standard output.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
)

const usage = "usage: engine -model FILE -sizes smollm2|tiny -ask FILE -out FILE [-threads 1] [-piece 0] [-together 0 -blocks 0] [-break-rule-1]\n" +
	"       engine -model FILE -sizes smollm2|tiny -serve ADDRESS -together N -blocks N [-threads 1] [-piece 0] [-break-rule-1 | -break-rule-4]"

// exitFailed means that there is no run: the engine could not, or was used
// wrongly, or a step failed while it served. It judges nothing, so it never ends with 1.
const exitFailed = 2

// errUsage marks a command line that was not understood.
var errUsage = errors.New("wrong usage")

// options is what the command line says.
type options struct {
	model, sizeName, ask, out string
	sizes                     engine.Sizes
	threads, piece            int    // piece: most rows in one step, 0 for no limit
	together, blocks          int    // both 0: each question alone
	serve                     string // the address to listen on; "" with an ask file
	breakRule1, breakRule4    bool
	// load reads the load average. A field, so that a test can see when.
	load func() (float64, error)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, errs io.Writer) int {
	o, err := parseOptions(args)
	switch {
	case err != nil:
	case o.serve != "":
		err = serveQuestions(o, errs)
	default:
		err = answerAsk(o)
	}
	if err == nil {
		return 0
	}
	fmt.Fprintf(errs, "engine: %v\n", err)
	if errors.Is(err, errUsage) {
		fmt.Fprintln(errs, usage)
	}
	return exitFailed
}

func parseOptions(args []string) (options, error) {
	o := options{load: func() (float64, error) { return loadAverage(thisSystem) }}
	flags := flag.NewFlagSet("engine", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // errors and the usage are printed in one place
	flags.StringVar(&o.model, "model", "", "")
	flags.StringVar(&o.sizeName, "sizes", "", "")
	flags.StringVar(&o.ask, "ask", "", "")
	flags.StringVar(&o.out, "out", "", "")
	flags.IntVar(&o.threads, "threads", 1, "")
	flags.IntVar(&o.piece, "piece", 0, "")
	flags.IntVar(&o.together, "together", 0, "")
	flags.IntVar(&o.blocks, "blocks", 0, "")
	flags.BoolVar(&o.breakRule1, "break-rule-1", false, "")
	flags.BoolVar(&o.breakRule4, "break-rule-4", false, "")
	flags.StringVar(&o.serve, "serve", "", "")
	if err := flags.Parse(args); err != nil {
		return o, fmt.Errorf("%w: %w", errUsage, err)
	}
	if flags.NArg() > 0 {
		return o, fmt.Errorf("%w: %q is not a flag", errUsage, flags.Arg(0))
	}
	for _, needed := range []struct {
		name, value string
		served      bool // needed with -serve too
	}{
		{"-model", o.model, true}, {"-sizes", o.sizeName, true}, {"-ask", o.ask, false}, {"-out", o.out, false},
	} {
		if needed.value == "" && (needed.served || o.serve == "") {
			return o, fmt.Errorf("%w: %s is needed", errUsage, needed.name)
		}
	}
	switch o.sizeName {
	case "smollm2":
		o.sizes = engine.SmolLM2
	case "tiny":
		o.sizes = engine.Tiny
	default:
		return o, fmt.Errorf("%w: -sizes is %q, want smollm2 or tiny", errUsage, o.sizeName)
	}
	if o.threads < 1 {
		return o, fmt.Errorf("%w: -threads is %d, want 1 or more", errUsage, o.threads)
	}
	// More threads than processors take turns, and the file would still say that
	// all of them worked.
	if most := runtime.GOMAXPROCS(0); o.threads > most {
		return o, fmt.Errorf("%w: -threads is %d, GOMAXPROCS is %d", errUsage, o.threads, most)
	}
	if o.piece < 0 {
		return o, fmt.Errorf("%w: -piece is %d, want 0 or more", errUsage, o.piece)
	}
	if err := checkTogether(o); err != nil {
		return o, err
	}
	return o, checkServe(o)
}

// checkTogether wants both numbers or neither: how many run at once says nothing
// without how much memory they share.
func checkTogether(o options) error {
	switch {
	case o.together < 0:
		return fmt.Errorf("%w: -together is %d, want 0 or more", errUsage, o.together)
	case o.blocks < 0:
		return fmt.Errorf("%w: -blocks is %d, want 0 or more", errUsage, o.blocks)
	case (o.together == 0) != (o.blocks == 0):
		return fmt.Errorf("%w: -together is %d and -blocks is %d, want both or neither", errUsage, o.together, o.blocks)
	}
	return nil
}

// checkServe holds what goes with -serve against what does not. It needs numbers
// that checkTogether has passed.
func checkServe(o options) error {
	switch {
	// An ask file has no temperature, and at 0 the switch does nothing.
	case o.serve == "" && o.breakRule4:
		return fmt.Errorf("%w: -break-rule-4 goes only with -serve", errUsage)
	case o.serve == "":
	case o.ask != "" || o.out != "":
		return fmt.Errorf("%w: -serve goes without -ask and -out", errUsage)
	case o.together == 0:
		return fmt.Errorf("%w: -serve needs -together and -blocks", errUsage)
	// So that a version that must fail is wrong in one way, and can say which.
	case o.breakRule1 && o.breakRule4:
		return fmt.Errorf("%w: -break-rule-1 and -break-rule-4: one rule at a time", errUsage)
	}
	return nil
}
