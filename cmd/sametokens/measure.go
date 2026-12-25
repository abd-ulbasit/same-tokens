package main

// run and speed: everything they share, up to the file.

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/situations"
)

// homePathHint is added when record refuses a file, which the situations find
// out as soon as the first server is up, before any question.
const homePathHint = `The results file is public and may not name a home folder. Folders are taken out of the words after --
only where they are written with "/". Change the word that still names one, or whatever makes the server
write one into its log.`

// job is what is ready before a long run starts.
type job struct {
	plan situations.Plan
	sum  string // of the questions file
	file *newFile
}

// prepare reads the questions and holds the place of the results file. The
// caller drops the file in every case.
func prepare(o options, stderr io.Writer) (job, error) {
	asked, err := readQuestions(o.questions)
	if err != nil {
		return job{}, err
	}
	o.plan.Questions = asked.tokens
	if err := checkStart(o, asked.tokens); err != nil {
		return job{}, err
	}
	file, err := reserve(o.out)
	if err != nil {
		return job{}, err
	}
	if o.plan.Logs == "" {
		if o.plan.Logs, err = os.MkdirTemp("", "sametokens-logs-"); err != nil {
			file.drop()
			return job{}, fmt.Errorf("making a folder for the logs: %w", err)
		}
	}
	fmt.Fprintf(stderr, "sametokens: %d questions. The servers' logs go to %s\n", len(asked.tokens), o.plan.Logs)
	if cuts := len(o.plan.Cuts); cuts > 0 { // a run, not speed
		// One for each kill and one more, after those for the situations before:
		// four, or, with a new server for each run, five and one for each cut.
		before := 4
		if o.plan.Kind.Fresh {
			before = 5 + cuts
		}
		fmt.Fprintf(stderr, "sametokens: the run starts %d servers. The newest file in that folder shows how far it is.\n",
			before+len(asked.tokens)*cuts+1)
	}
	return job{o.plan, asked.sha256, file}, nil
}

// interruptible ends the context on Ctrl-C, TERM and HUP, which a closed
// terminal sends. The servers are killed with it. The signals are caught until the
// process ends: given back before that, a second one would end it without a word
// and with another exit code.
func interruptible() context.Context {
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	// nohup starts a program with HUP ignored, so that it goes on.
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}
	ctx, _ := signal.NotifyContext(context.Background(), signals...)
	return ctx
}

func explain(err error) error {
	// record has no value to test for, only its words.
	if strings.Contains(err.Error(), "holds a home path") {
		return fmt.Errorf("%w\n%s", err, homePathHint)
	}
	return err
}

func runCommand(args []string, stdout, stderr io.Writer) (bool, error) {
	o, err := parseOptions("run", args)
	if err != nil {
		return false, err
	}
	ctx := interruptible()
	j, err := prepare(o, stderr)
	if err != nil {
		return false, err
	}
	defer j.file.drop()
	r, err := situations.Run(ctx, j.plan)
	if err != nil {
		return false, explain(err)
	}
	r.QuestionsSHA256 = j.sum
	if err := j.file.keep(func(w io.Writer) error { return record.Write(w, r) }, j.plan.Logs); err != nil {
		return false, explain(err)
	}
	fmt.Fprintf(stderr, "sametokens: the results are in %s\n", o.out)
	// From the file, so that this is what "show" will print.
	return show(o.out, "", stdout)
}

func speedCommand(args []string, stdout, stderr io.Writer) (bool, error) {
	o, err := parseOptions("speed", args)
	if err != nil {
		return false, err
	}
	ctx := interruptible()
	j, err := prepare(o, stderr)
	if err != nil {
		return false, err
	}
	defer j.file.drop()
	s, err := situations.Speed(ctx, j.plan)
	if err != nil {
		return false, explain(err)
	}
	s.QuestionsSHA256 = j.sum
	if err := j.file.keep(func(w io.Writer) error { return record.WriteSpeed(w, s) }, j.plan.Logs); err != nil {
		return false, explain(err)
	}
	fmt.Fprintf(stderr, "sametokens: the results are in %s\n", o.out)
	price := judge.Speed(s)
	if err := printPrice(stdout, s.Head, j.plan.Limit, price); err != nil {
		return false, err
	}
	return price.Code != judge.Counts, nil
}
