package main

// The flags of run, speed and price, with the design's values as defaults.

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/llama"
	"github.com/abd-ulbasit/same-tokens/internal/own"
	"github.com/abd-ulbasit/same-tokens/internal/situations"
	"github.com/abd-ulbasit/same-tokens/internal/vllm"
)

const llamaCpp = "llama.cpp"

// kinds are what -server can name.
var kinds = map[string]client.Kind{llamaCpp: llama.Kind, "engine": engineKind(), "vllm": vllm.Kind}

// engineKind is our engine, with what the checks at the start ask of a kind.
func engineKind() client.Kind {
	kind := own.Kind
	kind.Block = engineBlock
	return kind
}

// options is what a command line of run, speed or price says.
type options struct {
	out, questions string
	fastSwitch     string          // price: what the fast rounds have more
	plan           situations.Plan // without the questions
}

// parseOptions reads the arguments after "run", "speed" or "price". What the
// situations themselves refuse, such as cuts that do not rise, is left to them.
func parseOptions(verb string, args []string) (options, error) {
	var o options
	at := slices.Index(args, "--")
	if at < 0 || at == len(args)-1 {
		return o, fmt.Errorf("%w: the server's command goes after --", errUsage)
	}
	o.plan.Command = args[at+1:]
	flags := newFlags(verb)
	cuts, speaks := "32,64,96", llamaCpp
	o.define(flags, verb, &cuts, &speaks)
	if err := flags.Parse(args[:at]); err != nil {
		return o, fmt.Errorf("%w: %w", errUsage, err)
	}
	var known bool
	if o.plan.Kind, known = kinds[speaks]; !known {
		return o, fmt.Errorf("%w: -server %q: it is llama.cpp, engine or vllm", errUsage, speaks)
	}
	limited := false
	flags.Visit(func(f *flag.Flag) { limited = limited || f.Name == "limit" })
	if flags.NArg() > 0 {
		return o, fmt.Errorf("%w: %q before -- is not a flag", errUsage, flags.Arg(0))
	}
	if err := o.needed(verb, limited); err != nil {
		return o, fmt.Errorf("%w: %w", errUsage, err)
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

// define gives flags those of verb.
func (o *options) define(flags *flag.FlagSet, verb string, cuts, speaks *string) {
	length := 128
	if verb == "price" {
		length = 64
	}
	flags.StringVar(&o.out, "o", "", "")
	flags.StringVar(&o.questions, "questions", "questions/48.json", "")
	flags.IntVar(&o.plan.Memory, "memory", 0, "")
	flags.IntVar(&o.plan.Length, "length", length, "")
	flags.IntVar(&o.plan.AtOnce, "at-once", 8, "")
	flags.DurationVar(&o.plan.StartLimit, "start-limit", 5*time.Minute, "")
	flags.DurationVar(&o.plan.AnswerLimit, "answer-limit", 10*time.Minute, "")
	flags.StringVar(&o.plan.Logs, "logs", "", "")
	flags.Func("also", "", func(path string) error {
		o.plan.Also = append(o.plan.Also, path)
		return nil
	})
	if verb != "price" {
		flags.IntVar(&o.plan.Limit, "limit", 0, "")
	}
	// Not for speed, which compares a limit with 1: our engine has none.
	if verb != "speed" {
		flags.StringVar(speaks, "server", *speaks, "")
	}
	switch verb {
	case "run":
		flags.IntVar(&o.plan.LowMemory, "low-memory", 0, "")
		flags.StringVar(cuts, "cuts", *cuts, "")
	case "price":
		flags.StringVar(&o.fastSwitch, "switch", "", "")
	}
}

// needed says what a command line of verb lacks, or has too much.
func (o options) needed(verb string, limited bool) error {
	engine := o.plan.Kind.Name == own.Kind.Name
	blocks := !o.plan.Kind.Limit // memory is blocks, and there is no limit
	switch {
	case o.out == "":
		return errors.New("-o FILE is needed")
	case verb == "price" && !engine:
		return errors.New("the price is of our engine alone: -server engine is needed")
	case verb == "price" && o.fastSwitch == "":
		return errors.New("-switch=ARGUMENT is needed: what makes the engine take the fast path")
	case blocks && limited:
		name := o.plan.Kind.Name
		return fmt.Errorf("-server %s takes no -limit: %s has none", name, called[name])
	case blocks && o.plan.Memory < 1:
		return errors.New("-memory is needed, 1 or more")
	case !blocks && (o.plan.Limit < 1 || o.plan.Memory < 1):
		return errors.New("-limit and -memory are needed, 1 or more")
	case verb == "run" && o.plan.LowMemory < 1:
		return errors.New("-low-memory is needed, 1 or more")
	}
	return nil
}
