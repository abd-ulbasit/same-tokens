// Command fakeserver runs the fake server of package fake as a process, so that
// the tool can start it and kill it as it does llama-server. If it did not
// behave like a server process, the tests of the tool's kills would mean nothing.
//
// -lie names one lie of package fake, -list prints them all. One lie, survives,
// is made here: see survive.go.
//
// Its flags are its own and those of llama.cpp that carry a number the fake
// needs: -np, -c, -ub and --port. llama.cpp's other flags (-m, --device, -ngl,
// -t, -kvu, -lv, --metrics) are not accepted: there is no model, device or
// thread to choose, memory is always shared, and the log and the counters are
// always there. A command for the tool is, for example:
//
//	fakeserver -state FOLDER -np 8 -ub {limit} --port {port} -c {memory}
//
// With -speaks engine it is the fake of our own engine, with the flags of
// cmd/engine that say how it works: -together, -blocks and -break-rule-1.
//
//	fakeserver -speaks engine -state FOLDER -together 8 -blocks {memory} --port {port}
package main

import (
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
)

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "fakeserver:", err)
		os.Exit(1)
	}
}

// What -speaks can be.
const (
	llamaCpp  = "llama.cpp"
	ourEngine = "engine"
)

// checkSpeaks refuses a server that is not known, and a flag of the other one:
// taken and not used, it would look as if it had done something.
func checkSpeaks(flags *flag.FlagSet, speaks string) (err error) {
	if speaks != llamaCpp && speaks != ourEngine {
		return fmt.Errorf("reading the flags: -speaks is %q, want %s or %s", speaks, llamaCpp, ourEngine)
	}
	flags.Visit(func(f *flag.Flag) {
		of := ""
		switch f.Name {
		case "np", "c", "ub":
			of = llamaCpp
		case "together", "blocks", "break-rule-1":
			of = ourEngine
		}
		if of != "" && of != speaks && err == nil {
			err = fmt.Errorf("reading the flags: -%s goes only with -speaks %s", f.Name, of)
		}
	})
	return err
}

// run serves until the process is killed. The log goes to logTo.
func run(args []string, logTo io.Writer) error {
	o := fake.Options{Log: logTo}
	engine := fake.EngineOptions{}
	flags := flag.NewFlagSet("fakeserver", flag.ContinueOnError)
	flags.SetOutput(logTo)
	flags.IntVar(&o.Slots, "np", 8, "requests at most at once")
	flags.IntVar(&o.Memory, "c", 4096, "tokens of shared memory")
	flags.IntVar(&o.Limit, "ub", 512, "tokens in a step at most")
	flags.StringVar(&o.State, "state", "", "folder that outlives the process (needed)")
	flags.StringVar(&o.Lie, "lie", "none", "what to lie about, see -list")
	speaks := flags.String("speaks", llamaCpp, "the server to be: llama.cpp or engine")
	flags.IntVar(&engine.Together, "together", 8, "engine: requests at most at once")
	flags.IntVar(&engine.Blocks, "blocks", 256, "engine: blocks of 16 tokens of memory")
	flags.BoolVar(&engine.BreakRule1, "break-rule-1", false, "engine: the fast path")
	list := flags.Bool("list", false, "print the lies and stop")
	ghost := flags.Bool("ghost", false, "used by the lie survives, not by hand")
	port := flags.Int("port", 8080, "port on 127.0.0.1, 0 for a free one")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("reading the flags: %w", err)
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("reading the flags: %q is not a flag", flags.Arg(0))
	}
	if err := checkSpeaks(flags, *speaks); err != nil {
		return err
	}
	switch {
	case *list:
		lies := fake.Lies()
		if *speaks == ourEngine {
			lies = fake.EngineLies()
		}
		_, err := fmt.Fprintln(logTo, strings.Join(lies, "\n"))
		return err
	case *ghost:
		return runGhost(o.State)
	}
	var handler http.Handler
	var err error
	if *speaks == ourEngine {
		engine.Lie, engine.State, engine.Pause = o.Lie, o.State, fake.EnginePause
		handler, err = fake.NewEngine(engine)
	} else {
		handler, err = fake.New(o)
	}
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return fmt.Errorf("listening on port %d: %w", *port, err)
	}
	if o.Lie == "survives" {
		keep, err := leaveGhost(listener, logTo, o.State)
		if err != nil {
			return err
		}
		defer keep.Close()
	}
	fmt.Fprintf(logTo, "0.00.000.000 I srv  server_on_li: listening on http://%s\n", listener.Addr())
	return http.Serve(listener, handler)
}
