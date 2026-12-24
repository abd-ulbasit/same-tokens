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

// run serves until the process is killed. The log goes to logTo.
func run(args []string, logTo io.Writer) error {
	o := fake.Options{Log: logTo}
	flags := flag.NewFlagSet("fakeserver", flag.ContinueOnError)
	flags.SetOutput(logTo)
	flags.IntVar(&o.Slots, "np", 8, "requests at most at once")
	flags.IntVar(&o.Memory, "c", 4096, "tokens of shared memory")
	flags.IntVar(&o.Limit, "ub", 512, "tokens in a step at most")
	flags.StringVar(&o.State, "state", "", "folder that outlives the process (needed)")
	flags.StringVar(&o.Lie, "lie", "none", "what to lie about, see -list")
	list := flags.Bool("list", false, "print the lies and stop")
	ghost := flags.Bool("ghost", false, "used by the lie survives, not by hand")
	port := flags.Int("port", 8080, "port on 127.0.0.1, 0 for a free one")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("reading the flags: %w", err)
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("reading the flags: %q is not a flag", flags.Arg(0))
	}
	switch {
	case *list:
		_, err := fmt.Fprintln(logTo, strings.Join(fake.Lies(), "\n"))
		return err
	case *ghost:
		return runGhost(o.State)
	}
	handler, err := fake.New(o)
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
