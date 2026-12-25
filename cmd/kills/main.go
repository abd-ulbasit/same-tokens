// Command kills starts two engines and the router, kills one engine in each
// round with signal 9 while answers are on the way, and writes what it saw to a
// record of package kills. It judges nothing: "verdict kills processes" does.
//
// It exists so that the program that kills cannot also decide what its run
// shows. If it were wrong, the record could tell of kills that did not happen as
// written: another engine killed, a state read at another time, a question that
// was asked again, or a round left out. A round that cannot be done ends the
// run without a record.
//
// It ends with 0 when a record was written and with 2 when there is none, never
// with 1. Nothing it started goes on running. Only when it is itself ended with
// signal 9 it can stop nothing.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

const usage = "usage: kills -engine FILE -router FILE -model FILE -sizes smollm2|tiny -tokens FILE -sampled FILE " +
	"-kills N -out FILE [-break-rule-1] [-break-rule-4]"

const exitNoRecord = 2

// limit is the longest that is waited for one thing: an engine that loads, an
// answer alone, or a whole round. It only matters when something is wrong.
const limit = 5 * time.Minute

type config struct {
	engine, router, model, sizes, tokens, sampled, out string
	kills                                              int
	switches                                           []string // passed on to both engines
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	code := run(ctx, os.Args[1:], os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, errs io.Writer) int {
	c, err := parse(args)
	if err != nil {
		fmt.Fprintf(errs, "kills: %v (%s)\n", err, usage)
		return exitNoRecord
	}
	if err := write(ctx, c); err != nil {
		fmt.Fprintf(errs, "kills: %v\n", err)
		return exitNoRecord
	}
	fmt.Fprintf(errs, "kills: %d rounds are written to %s\n", c.kills, c.out)
	return 0
}

func parse(args []string) (config, error) {
	var c config
	flags := flag.NewFlagSet("kills", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // errors and the usage are printed in one place
	files := []struct {
		name string
		into *string
	}{{"engine", &c.engine}, {"router", &c.router}, {"model", &c.model}, {"sizes", &c.sizes},
		{"tokens", &c.tokens}, {"sampled", &c.sampled}, {"out", &c.out}}
	for _, f := range files {
		flags.StringVar(f.into, f.name, "", "")
	}
	flags.IntVar(&c.kills, "kills", 0, "")
	broken := map[string]*bool{"break-rule-1": new(bool), "break-rule-4": new(bool)}
	for name, set := range broken {
		flags.BoolVar(set, name, false, "")
	}
	if err := flags.Parse(args); err != nil {
		return c, err
	}
	if flags.NArg() > 0 {
		return c, fmt.Errorf("%q is not a flag", flags.Arg(0))
	}
	for _, f := range files {
		if *f.into == "" {
			return c, fmt.Errorf("-%s is needed", f.name)
		}
	}
	if c.kills < 1 {
		return c, fmt.Errorf("-kills is %d, want 1 or more", c.kills)
	}
	for _, name := range []string{"break-rule-1", "break-rule-4"} {
		if *broken[name] {
			c.switches = append(c.switches, "-"+name)
		}
	}
	return c, nil
}

// write makes the run and puts its record into a new file.
func write(ctx context.Context, c config) error {
	// Seen before the run, which takes long. No record is ever replaced.
	if _, err := os.Lstat(c.out); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("-out %s: it is there already, or cannot be looked at: %v", c.out, err)
	}
	want, err := reference(c.tokens, c.sampled)
	if err != nil {
		return err
	}
	run, err := record(ctx, c, want)
	var text bytes.Buffer
	if err == nil {
		err = kills.WriteRun(&text, run)
	}
	if err != nil {
		return err
	}
	return newFile(c.out, text.Bytes())
}

// newFile makes path with data in it, or leaves nothing there.
func newFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("making the file of the record: %w", err)
	}
	_, err = file.Write(data)
	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(fmt.Errorf("writing the record to %s: %w", path, err), os.Remove(path))
	}
	return nil
}

// reference reads the questions, their seeds and the length of the answers, as
// the judge reads them.
func reference(tokensPath, sampledPath string) (verdict.KillsReference, error) {
	tokens, err := os.Open(tokensPath)
	if err != nil {
		return verdict.KillsReference{}, fmt.Errorf("opening the reference tokens: %w", err)
	}
	defer tokens.Close()
	sampled, err := os.Open(sampledPath)
	if err != nil {
		return verdict.KillsReference{}, fmt.Errorf("opening the reference at a temperature: %w", err)
	}
	defer sampled.Close()
	want, err := verdict.ReadKillsReference(tokens, sampled)
	if err != nil {
		return verdict.KillsReference{}, fmt.Errorf("%s and %s: %w", tokensPath, sampledPath, err)
	}
	return want, nil
}
