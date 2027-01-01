package main

// -server and -also, and a whole run of our engine against the fake of it.

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
)

// engineArgs is a command line of run for our engine.
func engineArgs(more ...string) []string {
	args := append([]string{"-server", "engine", "-o", "out.json", "-memory", "256", "-low-memory", "80"}, more...)
	return append(args, "--", "engine", "-serve", "127.0.0.1:{port}", "-blocks", "{memory}")
}

func TestServerAndAlso(t *testing.T) {
	o, err := parseOptions("run", engineArgs("-also", "a", "-also", "b"))
	if err != nil {
		t.Fatal(err)
	}
	if o.plan.Kind.Name != "engine" || !o.plan.Kind.Fresh || o.plan.Limit != 0 || !slices.Equal(o.plan.Also, []string{"a", "b"}) {
		t.Errorf("kind %q, limit %d, also %q", o.plan.Kind.Name, o.plan.Limit, o.plan.Also)
	}
	llama := []string{"-o", "out.json", "-limit", "512", "-memory", "4096", "-low-memory", "600", "--", "x"}
	for name, args := range map[string][]string{"no -server": llama, "by name": append([]string{"-server", "llama.cpp"}, llama...)} {
		o, err := parseOptions("run", args)
		if err != nil || o.plan.Kind.Name != "" || o.plan.Kind.Fresh || o.plan.Also != nil {
			t.Errorf("%s: %+v, %v", name, o.plan, err)
		}
	}
	if o, err := parseOptions("speed", []string{"-also", "a", "-o", "s", "-limit", "512", "-memory", "4096", "--", "x"}); err != nil || len(o.plan.Also) != 1 {
		t.Errorf("speed with -also: %q, %v", o.plan.Also, err)
	}
}

func TestServerThatIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		verb, says string
		args       []string
	}{
		"a limit":            {"run", "takes no -limit", engineArgs("-limit", "512")},
		"a limit of 0":       {"run", "takes no -limit", engineArgs("-limit", "0")},
		"no memory":          {"run", "-memory is needed", engineArgs("-memory", "0")},
		"no such server":     {"run", "llama.cpp, engine or vllm", engineArgs("-server", "other")},
		"the price by speed": {"speed", "-server", []string{"-server", "engine", "-o", "s", "-memory", "256", "--", "x"}},
	} {
		if _, err := parseOptions(c.verb, c.args); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Our engine's memory is blocks of 16 tokens, and it has no limit to name.
func TestWhatTheEngineIsStartedWith(t *testing.T) {
	// 40 tokens of question and 128 of answer need 167 rows: 11 blocks.
	asked := [][]int{make([]int, 40), {1}}
	check := func(command []string, memory, low int) error {
		o, err := parseOptions("run", engineArgs())
		if err != nil {
			t.Fatal(err)
		}
		o.plan.Memory, o.plan.LowMemory, o.plan.Length, o.plan.AtOnce = memory, low, 128, 8
		if command != nil {
			o.plan.Command = command
		}
		return checkStart(o, asked)
	}
	for _, c := range []struct {
		command     []string
		memory, low int
		says        string
	}{
		{nil, 11, 80, ""},
		{nil, 10, 80, "too few"},
		{[]string{"e", "{port}"}, 256, 80, "no {memory}"},
		{[]string{"e", "{memory}"}, 256, 80, "no {port}"},
		{[]string{"e", "{port}", "{memory}", "{limit}"}, 256, 80, "has {limit}"},
	} {
		err := check(c.command, c.memory, c.low)
		if (c.says == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.says) {
			t.Errorf("command %q, memory %d: %v, want %q", c.command, c.memory, err, c.says)
		}
	}
	// 16 blocks hold 256 rows and no more: 129 tokens of question and 128 of
	// answer need 256, one token more needs 257.
	for longest, fits := range map[int]bool{129: true, 130: false} {
		if fitsBlocks(longest+128, 16, 16) != fits {
			t.Errorf("a question of %d tokens in 16 blocks: want %v", longest, fits)
		}
	}
}

// The count said at the start: with a new engine for each run there are 5 before
// the kills and one for each cut, not 4.
func TestTheNumberOfServersSaidAtTheStart(t *testing.T) {
	b := newBench(t)
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"-limit", "64"}, "starts 17 servers"},
		{[]string{"-server", "engine"}, "starts 20 servers"},
	} {
		args := append(c.args, "-o", b.path("out.json"), "-questions", b.path("six.json"), "-logs", b.path("logs"),
			"-memory", "1024", "-low-memory", "64", "-length", "32", "-cuts", "8,16", "--", "x", "{port}", "{memory}")
		if c.args[0] == "-limit" {
			args = append(args, "{limit}")
		}
		o, err := parseOptions("run", args)
		if err != nil {
			t.Fatal(err)
		}
		var said bytes.Buffer
		j, err := prepare(o, &said)
		if err != nil {
			t.Fatal(err)
		}
		j.file.drop()
		if !strings.Contains(said.String(), c.says) {
			t.Errorf("%q: %s", c.args, said.String())
		}
	}
	if _, err := os.Stat(b.path("out.json")); err == nil {
		t.Error("a results file was left")
	}
}

// three short questions that begin unlike each other: with a new engine for each
// run there are many starts, and the fake pauses in each.
const three = `{"model": "fake", "commit": "0", "questions": [
  {"number": 1, "text": "a", "tokens": [11]},
  {"number": 2, "text": "b", "tokens": [21, 22]},
  {"number": 3, "text": "c", "tokens": [31, 32, 33]}]}
`

func TestAWholeRunOfTheEngine(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.write("three.json", three)
	b.engineScript("")
	got := b.call("run", "-server", "engine", "-o", b.path("out.json"), "-questions", b.path("three.json"),
		"-logs", b.path("logs"), "-length", "96", "-at-once", "4", "-cuts", "8", "-memory", "64", "-low-memory", "14",
		// 6 engines before the kills: alone, again, together twice, little memory
		// and one cut.
		"--", b.path("engine.sh"), "-state", b.folder, "-together", "8", "-blocks", "{memory}", "--port", "{port}",
		"-hold-after", "6", "-hold-length", "96", "-meet", askedTogether(3))
	want(t, got, 0, "3 questions, 96 tokens each", b.path("out.json"))
	// Again, together twice, little memory, finished and killed.
	if strings.Contains(got.stdout, "REFUSED") || strings.Count(got.stdout, "0 of 3") != 12 {
		t.Errorf("want 6 rows with 0 of 3 tokens and scores changed:\n%s", got.stdout)
	}
	// The table of our engine says which path it was and what was compared.
	for _, line := range []string{"\nPath: safe: ", "\nCompared: a fingerprint of all scores for every new token.\n"} {
		if !strings.Contains(got.stdout, line) {
			t.Errorf("no line %q in\n%s", line, got.stdout)
		}
	}
	r := readRecord(t, b, "out.json")
	// 5 runs on engines of their own, one more for the cut, and 3 kills and one.
	if r.Speaks != "engine" || len(r.Servers) != 5+1+3+1 || len(r.Runs[0].Answers[0].Scores) != 96 {
		t.Errorf("speaks %q, %d servers", r.Speaks, len(r.Servers))
	}
	again := b.call("show", b.path("out.json"))
	want(t, again, 0, "", "")
	if again.stdout != got.stdout {
		t.Errorf("show is not what run printed:\n%q\n%q", again.stdout, got.stdout)
	}
}
