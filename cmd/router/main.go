// Command router puts package rescue on a port: it takes questions, asks the
// engines, and carries an answer on when one of them breaks off. It keeps
// nothing on disk: if it dies, the answers in its hands are lost.
//
// It is a program of its own so that it lives on when an engine is killed. If
// it were wrong, it could ask an engine that was never named, or give up on an
// answer at once.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/abd-ulbasit/same-tokens/internal/rescue"
)

const usage = "usage: router -listen ADDRESS -engines HOST:PORT,HOST:PORT [-patience 60s]"

// exitFailed means that the router could not run or was used wrongly.
const exitFailed = 2

type options struct {
	listen   string
	engines  []string
	patience time.Duration
}

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run returns only when something is wrong: a router runs until it is killed.
func run(args []string, errs io.Writer) int {
	o, err := parseOptions(args)
	if err != nil {
		fmt.Fprintf(errs, "router: %v (%s)\n", err, usage)
		return exitFailed
	}
	listener, err := net.Listen("tcp", o.listen)
	if err != nil {
		fmt.Fprintf(errs, "router: listening on %s: %v\n", o.listen, err)
		return exitFailed
	}
	fmt.Fprintf(errs, "router: %v\n", serve(listener, o, errs))
	return exitFailed
}

func serve(listener net.Listener, o options, errs io.Writer) error {
	err := newServer(o, errs).Serve(listener)
	return fmt.Errorf("serving on %s: %w", listener.Addr(), err)
}

func newServer(o options, errs io.Writer) *http.Server {
	said := log.New(errs, "router: ", log.LstdFlags)
	return &http.Server{
		Handler:           &rescue.Router{Engines: o.engines, Patience: o.patience, Log: said},
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          said,
	}
}

func parseOptions(args []string) (options, error) {
	var o options
	var engines string
	flags := flag.NewFlagSet("router", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // errors and the usage are printed in one place
	flags.StringVar(&o.listen, "listen", "", "")
	flags.StringVar(&engines, "engines", "", "")
	flags.DurationVar(&o.patience, "patience", time.Minute, "")
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	switch {
	case flags.NArg() > 0:
		return o, fmt.Errorf("%q is not a flag", flags.Arg(0))
	case o.listen == "":
		return o, errors.New("-listen is needed")
	case engines == "":
		return o, errors.New("-engines is needed")
	case o.patience <= 0:
		return o, fmt.Errorf("-patience is %v, want more than 0", o.patience)
	}
	o.engines = strings.Split(engines, ",")
	for _, engine := range o.engines {
		if !isAddress(engine) {
			return o, fmt.Errorf("-engines: engine %q is not HOST:PORT", engine)
		}
	}
	return o, nil
}

// isAddress says whether engine is HOST:PORT and can stand in a URL as it is.
func isAddress(engine string) bool {
	host, port, err := net.SplitHostPort(engine)
	if err != nil || host == "" || strings.ContainsAny(host, "/?#@") || strings.ContainsFunc(engine, unicode.IsSpace) {
		return false
	}
	number, err := strconv.ParseUint(port, 10, 16)
	return err == nil && number > 0
}
