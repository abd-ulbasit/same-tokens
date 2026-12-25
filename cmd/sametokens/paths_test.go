package main

// price, through main's own way in, run in this process so that the load can be
// given.

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/table"
)

// priceArgs is a command line of price for a script that takes -threads, which
// the fake does not have, and runs the fake of the engine.
func priceArgs(t *testing.T, b bench, more ...string) []string {
	t.Helper()
	b.write("three.json", three)
	b.write("engine.sh", fmt.Sprintf("#!/bin/sh\necho $$ >>'%s'\nshift 2\nexec '%s' \"$@\"\n", b.path("pids"), fakeserver))
	args := []string{"price", "-server", "engine", "-o", b.path("price.json"), "-questions", b.path("three.json"),
		"-logs", b.path("logs"), "-length", "32", "-at-once", "4", "-memory", "64", "-switch=-break-rule-1"}
	return append(append(args, more...), "--", b.path("engine.sh"), "-threads", "1",
		"-speaks", "engine", "-state", b.folder, "-together", "8", "-blocks", "{memory}", "--port", "{port}")
}

// priced runs a command line with a load that is always the same.
func priced(args []string, load float64) result {
	var stdout, stderr bytes.Buffer
	code := sametokens(args, &stdout, &stderr, func() (float64, error) { return load, nil })
	return result{code, stdout.String(), stderr.String()}
}

func TestPriceWritesItsFileAndPrintsWhatTheJudgeMakesOfIt(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	got := priced(priceArgs(t, b), 0.5)
	kept, err := record.ReadPrice(bytes.NewReader(b.read("price.json")))
	if err != nil {
		t.Fatalf("%v\n%s", err, got.stderr)
	}
	paths := judge.PathPrice(kept)
	// The fake's times are not those of an engine, so the noise rule may refuse.
	if paths.Code != judge.Counts && paths.Code != judge.TooNoisy {
		t.Errorf("refused: %s, %s", paths.Code, paths.Refused)
	}
	var words bytes.Buffer
	if err := table.Price(&words, kept, paths); err != nil {
		t.Fatal(err)
	}
	code := 0
	if paths.Code != judge.Counts {
		code = 1
	}
	if got.code != code || got.stdout != words.String() {
		t.Errorf("code %d, printed %q\nwant %d and %q", got.code, got.stdout, code, words.String())
	}
	if kept.QuestionsSHA256 != sum(b.read("three.json")) || !strings.Contains(got.stderr, "starts 16 engines") {
		t.Errorf("sum %q, said:\n%s", kept.QuestionsSHA256, got.stderr)
	}
}

// A machine that is busy gets no engine and no file, and the tool ends with 2.
func TestPriceOnABusyMachine(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	got := priced(priceArgs(t, b), 7)
	want(t, got, exitFailed, "", "the load is 7.00")
	if left := append(b.filesLike("price.json"), b.filesLike("pids")...); len(left) != 0 || got.stdout != "" {
		t.Errorf("files %v, printed %q", left, got.stdout)
	}
}

func TestPriceSaysWhyItsRoundsStopped(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	args := priceArgs(t, b)
	// The second engine ends at once.
	b.write("engine.sh", fmt.Sprintf("#!/bin/sh\necho $$ >>'%s'\n[ $(wc -l <'%[1]s') -eq 2 ] && exit 3\nshift 2\nexec '%s' \"$@\"\n",
		b.path("pids"), fakeserver))
	got := priced(args, 0)
	want(t, got, exitRefused, "REFUSED", "round 2: ")
	// Under the refused price, in the same output: the judge's words alone name
	// the number of engines.
	at := strings.Index(got.stdout, "REFUSED")
	if at < 0 || !strings.Contains(got.stdout[at:], "\nsametokens: round 2: ") || !strings.Contains(got.stdout[at:], "the server ended") {
		t.Errorf("printed:\n%s", got.stdout)
	}
	if n := len(strings.Fields(string(b.read("pids")))); n != 2 {
		t.Errorf("%d engines started", n)
	}
}

func TestPriceFlags(t *testing.T) {
	base := []string{"-server", "engine", "-o", "p", "-memory", "256", "-switch=-break-rule-1"}
	with := func(more ...string) []string { return append(slices.Concat(base, more), "--", "x") }
	o, err := parseOptions("price", with())
	if err != nil || o.plan.Length != 64 || o.plan.AtOnce != 8 || o.fastSwitch != "-break-rule-1" || !o.plan.Kind.Fresh {
		t.Errorf("%+v, %v", o, err)
	}
	for says, args := range map[string][]string{
		"-server engine is needed": {"-o", "p", "-memory", "256", "-switch=x", "--", "x"},
		"-switch=ARGUMENT":         with("-switch="),
		"-memory is needed":        with("-memory", "0"),
		"not defined: -limit":      with("-limit", "1"),
		"not defined: -cuts":       with("-cuts", "8"),
		"not defined: -low-memory": with("-low-memory", "8"),
	} {
		if _, err := parseOptions("price", args); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("want %q: %v", says, err)
		}
	}
}
