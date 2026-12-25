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
// with 1. Nothing it started goes on running, but for two cases: it is itself ended
// with signal 9, or a kill missed the engine, and then the error names its address.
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
	"os/exec"
	"os/signal"
	"path/filepath"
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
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
	run, err := write(ctx, c)
	if err != nil {
		fmt.Fprintf(errs, "kills: %v\n", err)
		return exitNoRecord
	}
	fmt.Fprintf(errs, "kills: %d rounds are written to %s\n", c.kills, c.out)
	fmt.Fprintf(errs, "kills: %s\n", unfinished(run))
	return 0
}

// unfinished says in how many rounds the victim still calculated none, one or
// both of its answers right before the kill, by its own word.
func unfinished(run kills.Run) string {
	var rounds [3]int
	for _, k := range run.Kills {
		if n := k.Last.Waiting; n >= 0 && n < len(rounds) {
			rounds[n]++
		}
	}
	return fmt.Sprintf("right before the kill the victim had 0, 1 and 2 unfinished answers in %d, %d and %d rounds",
		rounds[0], rounds[1], rounds[2])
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
func write(ctx context.Context, c config) (kills.Run, error) {
	// Seen before the run, which takes long.
	if err := canMake(c.out); err != nil {
		return kills.Run{}, fmt.Errorf("-out %s: %w", c.out, err)
	}
	for flag, file := range map[string]string{"-engine": c.engine, "-router": c.router} {
		if err := notAScript(file); err != nil {
			return kills.Run{}, fmt.Errorf("%s %s: %w", flag, file, err)
		}
	}
	want, err := reference(c.tokens, c.sampled)
	if err != nil {
		return kills.Run{}, err
	}
	run, err := record(ctx, c, want)
	var text bytes.Buffer
	if err == nil {
		err = kills.WriteRun(&text, run)
	}
	if err != nil {
		return kills.Run{}, err
	}
	return run, newFile(c.out, text.Bytes())
}

// canMake says whether path can become a new file: its folder is there and it is
// not. No record is ever replaced.
func canMake(path string) error {
	switch _, err := os.Lstat(path); {
	case err == nil:
		return errors.New("the file is there already")
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("looking for the file: %w", err)
	}
	folder, err := os.Stat(filepath.Dir(path))
	switch {
	case err != nil:
		return fmt.Errorf("looking for its folder: %w", err)
	case !folder.IsDir():
		return fmt.Errorf("%s is no folder", filepath.Dir(path))
	}
	return nil
}

// notAScript refuses a program that begins with "#!". Signal 9 would end the
// shell that runs it, and the engine behind it would live on.
func notAScript(name string) error {
	path, err := exec.LookPath(name)
	if err != nil {
		return fmt.Errorf("looking for the program: %w", err)
	}
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("opening the program: %w", err)
	}
	defer file.Close()
	start := make([]byte, 2)
	if _, err := io.ReadFull(file, start); err != nil {
		return fmt.Errorf("reading the start of the program: %w", err)
	}
	if string(start) == "#!" {
		return errors.New("it is a script: give the program itself, so that the kill hits it")
	}
	return nil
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
