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
//
// With -speaks vllm it is the fake of vLLM, with the flags of its command that
// sametokens asks for, see vllm.go. Its standard error is that server's log.
package main

import (
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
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
	theirVLLM = "vllm"
)

// checkSpeaks refuses a server that is not known, and a flag of the other one:
// taken and not used, it would look as if it had done something.
func checkSpeaks(flags *flag.FlagSet, speaks string) (err error) {
	if speaks != llamaCpp && speaks != ourEngine && speaks != theirVLLM {
		return fmt.Errorf("reading the flags: -speaks is %q, want %s, %s or %s", speaks, llamaCpp, ourEngine, theirVLLM)
	}
	flags.Visit(func(f *flag.Flag) {
		of := ""
		switch f.Name {
		case "np", "c", "ub":
			of = llamaCpp
		case "together", "blocks", "break-rule-1":
			of = ourEngine
		}
		if slices.Contains(vllmOnly, f.Name) {
			of = theirVLLM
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
	speaks := flags.String("speaks", llamaCpp, "the server to be: llama.cpp, engine or vllm")
	flags.IntVar(&engine.Together, "together", 8, "engine: requests at most at once")
	flags.IntVar(&engine.Blocks, "blocks", 256, "engine: blocks of 16 tokens of memory")
	flags.BoolVar(&engine.BreakRule1, "break-rule-1", false, "engine: the fast path")
	vllm := vllmFlags{}
	vllm.register(flags)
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
		switch *speaks {
		case ourEngine:
			lies = fake.EngineLies()
		case theirVLLM:
			lies = fake.VLLMLies()
		}
		_, err := fmt.Fprintln(logTo, strings.Join(lies, "\n"))
		return err
	case *ghost:
		return runGhost(o.State)
	}
	var handler http.Handler
	var err error
	switch *speaks {
	case ourEngine:
		engine.Lie, engine.State, engine.Pause = o.Lie, o.State, fake.EnginePause
		handler, err = fake.NewEngine(engine)
	case theirVLLM:
		handler, err = vllm.server(o.Lie, o.State, *port, logTo)
	default:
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
	line := "0.00.000.000 I srv  server_on_li: listening on http://%s\n"
	if *speaks == theirVLLM {
		line = "INFO:     listening on http://%s\n" // the standard error is vLLM's log
	}
	fmt.Fprintf(logTo, line, listener.Addr())
	return http.Serve(listener, handler)
}
