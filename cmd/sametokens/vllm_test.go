package main

// What the command line makes of -server vllm, and what each kind of server is
// asked before anything starts. No server is started here.

import (
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/client"
)

// vllmArgs is a command line of run for vLLM.
func vllmArgs(more ...string) []string {
	args := append([]string{"-server", "vllm", "-o", "out.json", "-memory", "128", "-low-memory", "29", "-also", "w"}, more...)
	return append(append(args, "--"), designCommand...)
}

// designCommand is the command of the design.
var designCommand = []string{"python", "-m", "vllm.entrypoints.cli.main", "serve", "MODEL", "--host", "127.0.0.1",
	"--port", "{port}", "--served-model-name", "m", "--dtype", "float32", "--seed", "0",
	"--no-enable-prefix-caching", "--enable-logging-iteration-details", "--max-num-batched-tokens", "2048",
	"--no-async-scheduling", "--block-size", "32", "--max-model-len", "256",
	"--num-gpu-blocks-override", "{memory}"}

func TestServerVLLM(t *testing.T) {
	o, err := parseOptions("run", vllmArgs())
	if err != nil || o.plan.Kind.Name != "vllm" || o.plan.Kind.Steps == nil || o.plan.Limit != 0 {
		t.Errorf("%+v, %v", o.plan.Kind, err)
	}
	for name, c := range map[string]struct {
		says string
		args []string
	}{
		"a limit":       {"-server vllm takes no -limit", vllmArgs("-limit", "512")},
		"no memory":     {"-memory is needed", vllmArgs("-memory", "0")},
		"no low memory": {"-low-memory is needed", vllmArgs("-low-memory", "0")},
	} {
		if _, err := parseOptions("run", c.args); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// What the three kinds say about their memory and their limit.
func TestWhatEachKindCounts(t *testing.T) {
	for name, want := range map[string]client.Kind{
		"llama.cpp": {Limit: true}, "engine": {Block: 16}, "vllm": {Block: 32, Kept: 1},
	} {
		got := kinds[name]
		if got.Block != want.Block || got.Kept != want.Kept || got.Limit != want.Limit || (got.Steps != nil) != (name == "vllm") {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// vLLM's memory is blocks of 32 tokens, one of which it keeps back, and both
// memories must hold the longest question with its answer.
func TestWhatVLLMIsStartedWith(t *testing.T) {
	// 74 tokens of question and 128 of answer need 201 rows: 7 blocks and the one
	// kept back.
	asked := [][]int{make([]int, 74), {1}}
	for name, c := range map[string]struct {
		change func(*options)
		says   string
	}{
		"just enough":          {func(o *options) { o.plan.Memory, o.plan.LowMemory = 8, 8 }, ""},
		"memory too small":     {func(o *options) { o.plan.Memory = 7 }, "-memory 7 blocks of 32 are too few"},
		"low memory too small": {func(o *options) { o.plan.LowMemory = 7 }, "-low-memory 7 blocks of 32 are too few"},
		"no memory left":       {func(o *options) { o.plan.Memory = 1 }, "too few"},
		"no -also":             {func(o *options) { o.plan.Also = nil }, "-also"},
		"a limit in the command": {func(o *options) {
			o.plan.Command = []string{"v", "{port}", "{memory}", "{limit}"}
		}, "has {limit}: vLLM as we start it has no limit"},
		"no {memory}": {func(o *options) { o.plan.Command = []string{"v", "{port}"} }, "no {memory}"},
		"no {port}":   {func(o *options) { o.plan.Command = []string{"v", "{memory}"} }, "no {port}"},
		"one at once": {func(o *options) { o.plan.AtOnce = 1 }, "-at-once 1"},
	} {
		o, err := parseOptions("run", vllmArgs())
		if err != nil {
			t.Fatal(err)
		}
		o.plan.AtOnce = 8
		c.change(&o)
		err = checkStart(o, asked)
		if (c.says == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
	// 3 blocks of which 2 are left are 64 rows: 65 tokens in all fit, 66 do not.
	short := [][]int{make([]int, 10), {1}}
	for length, fits := range map[int]bool{55: true, 56: false} {
		o, err := parseOptions("run", vllmArgs("-low-memory", "3"))
		if err != nil {
			t.Fatal(err)
		}
		o.plan.Length, o.plan.AtOnce = length, 8
		if err := checkStart(o, short); (err == nil) != fits {
			t.Errorf("10 and %d tokens in 3 blocks: %v", length, err)
		}
	}
}

// vLLM cuts short, without a word, an answer that does not fit --max-model-len
// with its question.
func TestTheModelLengthOfVLLM(t *testing.T) {
	// 74 tokens of question and 128 of answer: 202.
	asked := [][]int{make([]int, 74), {1}}
	for value, says := range map[string]string{
		"202": "", "201": "--max-model-len 201 is too small", "4k": "write it as a number",
	} {
		checkCommand(t, asked, withFlag("--max-model-len", "--max-model-len", value), says)
	}
}

// withFlag is the design's command with the flag, and its value when it has one,
// replaced by words.
func withFlag(flag string, words ...string) []string {
	at := slices.Index(designCommand, flag)
	end := at + 1
	if end < len(designCommand) && !strings.HasPrefix(designCommand[end], "--") {
		end++
	}
	return slices.Concat(designCommand[:at], words, designCommand[end:])
}

func checkCommand(t *testing.T, asked [][]int, command []string, says ...string) {
	t.Helper()
	o, err := parseOptions("run", vllmArgs())
	if err != nil {
		t.Fatal(err)
	}
	o.plan.AtOnce, o.plan.Command = 8, command
	err = checkStart(o, asked)
	if (says[0] == "") != (err == nil) {
		t.Errorf("%q: %v, want %q", command, err, says)
		return
	}
	for _, one := range says {
		if err != nil && !strings.Contains(err.Error(), one) {
			t.Errorf("%q: %v, want %q", command, err, one)
		}
	}
}

// Every flag of the design's command changes what is measured or what can be
// seen of it, so each must be there, once, with its value.
func TestTheFlagsOfVLLM(t *testing.T) {
	asked := [][]int{{1, 2}, {3}}
	checkCommand(t, asked, designCommand, "")
	for _, flag := range []string{"--host", "--port", "--served-model-name", "--dtype", "--seed",
		"--no-enable-prefix-caching", "--enable-logging-iteration-details", "--max-num-batched-tokens",
		"--no-async-scheduling", "--block-size", "--max-model-len", "--num-gpu-blocks-override"} {
		says := flag + " is missing"
		if flag == "--port" || flag == "--num-gpu-blocks-override" {
			says = "has no {" // the place for the number went with it
		}
		checkCommand(t, asked, withFlag(flag), says)
	}
	for flag, value := range map[string]string{"--host": "0.0.0.0", "--served-model-name": "n", "--seed": "1",
		"--max-num-batched-tokens": "1", "--block-size": "16"} {
		checkCommand(t, asked, withFlag(flag, flag, value), flag+" is "+value)
		checkCommand(t, asked, withFlag(flag, flag+"="+value), flag+" is "+value)
	}
	checkCommand(t, asked, withFlag("--seed", "--seed=0"), "")
	checkCommand(t, asked, withFlag("--seed", "--seed"), "--seed has no value")
	checkCommand(t, asked, withFlag("--dtype", "--dtype", "auto"), "")
	checkCommand(t, asked, withFlag("--served-model-name", "--served_model_name", "m"), "")
	checkCommand(t, asked, withFlag("--served-model-name", "--served-model-name", "m", "other"), "one name")
	checkCommand(t, asked, withFlag("--num-gpu-blocks-override", "--num-gpu-blocks-override", "29", "--x", "{memory}"),
		"--num-gpu-blocks-override is 29")
	checkCommand(t, asked, withFlag("--no-async-scheduling", "--no-async-scheduling=False"), "takes no value")
	// Everything that is wrong is named at once.
	checkCommand(t, asked, append(slices.Clone(designCommand[:9]), "{memory}"), "--served-model-name is missing", "--block-size is missing")
}

// What would undo or repeat a flag. vLLM reads "_" as "-", takes a flag cut
// short, lets the last one of two win, and reads more flags from a file.
func TestWhatUndoesAFlagOfVLLM(t *testing.T) {
	asked := [][]int{{1, 2}, {3}}
	for words, says := range map[string]string{
		"--max_model_len 100":                     "--max-model-len is there twice",
		"--max-model-len=256":                     "--max-model-len is there twice",
		"--seed 0":                                "--seed is there twice",
		"--enable-prefix-caching":                 "--enable-prefix-caching",
		"--enable_prefix_caching":                 "--enable-prefix-caching",
		"--async-scheduling":                      "--async-scheduling",
		"--no-enable-logging-iteration-details":   "--no-enable-logging-iteration-details",
		"--max-model 100":                         "write --max-model in full",
		"--enable-prefix":                         "write --enable-prefix in full",
		"--config file.yaml":                      "--config",
		"--config=file.yaml":                      "--config",
		"--max-num-seqs 8 --enforce-eager":        "",
		"--compilation_config.mode none --max-x_": "",
	} {
		checkCommand(t, asked, slices.Concat(designCommand, strings.Fields(words)), says)
	}
}
