package main

// The flags of run and speed, with the design's values as defaults.

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/llama"
	"github.com/abd-ulbasit/same-tokens/internal/situations"
)

// options is what a command line of run or speed says.
type options struct {
	out, questions string
	plan           situations.Plan // without the questions
}

// parseOptions reads the arguments after "run" or "speed". What the situations
// themselves refuse, such as cuts that do not rise, is left to them.
func parseOptions(verb string, args []string) (options, error) {
	var o options
	at := slices.Index(args, "--")
	if at < 0 || at == len(args)-1 {
		return o, fmt.Errorf("%w: the server's command goes after --", errUsage)
	}
	o.plan.Command, o.plan.Kind = args[at+1:], llama.Kind
	flags := newFlags(verb)
	flags.StringVar(&o.out, "o", "", "")
	flags.StringVar(&o.questions, "questions", "questions/48.json", "")
	flags.IntVar(&o.plan.Limit, "limit", 0, "")
	flags.IntVar(&o.plan.Memory, "memory", 0, "")
	flags.IntVar(&o.plan.Length, "length", 128, "")
	flags.IntVar(&o.plan.AtOnce, "at-once", 8, "")
	flags.DurationVar(&o.plan.StartLimit, "start-limit", 5*time.Minute, "")
	flags.DurationVar(&o.plan.AnswerLimit, "answer-limit", 10*time.Minute, "")
	flags.StringVar(&o.plan.Logs, "logs", "", "")
	cuts := "32,64,96"
	if verb == "run" {
		flags.IntVar(&o.plan.LowMemory, "low-memory", 0, "")
		flags.StringVar(&cuts, "cuts", cuts, "")
	}
	if err := flags.Parse(args[:at]); err != nil {
		return o, fmt.Errorf("%w: %w", errUsage, err)
	}
	switch {
	case flags.NArg() > 0:
		return o, fmt.Errorf("%w: %q before -- is not a flag", errUsage, flags.Arg(0))
	case o.out == "":
		return o, fmt.Errorf("%w: -o FILE is needed", errUsage)
	case o.plan.Limit < 1 || o.plan.Memory < 1:
		return o, fmt.Errorf("%w: -limit and -memory are needed, 1 or more", errUsage)
	case verb == "run" && o.plan.LowMemory < 1:
		return o, fmt.Errorf("%w: -low-memory is needed, 1 or more", errUsage)
	}
	if verb != "run" {
		return o, nil
	}
	for _, text := range strings.Split(cuts, ",") {
		cut, err := strconv.Atoi(text)
		if err != nil {
			return o, fmt.Errorf("%w: -cuts %q is not a list of numbers such as 32,64,96", errUsage, cuts)
		}
		o.plan.Cuts = append(o.plan.Cuts, cut)
	}
	return o, nil
}

// newFlags is a set of flags that says nothing itself: errors and the usage are
// printed in one place.
func newFlags(verb string) *flag.FlagSet {
	flags := flag.NewFlagSet(verb, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	return flags
}
