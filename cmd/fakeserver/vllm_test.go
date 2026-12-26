package main

// -speaks vllm, as processes that the tool's own code starts, asks and kills.
// What each lie breaks is held in package fake. The whole tool cannot write a
// file for this server until package judge has rules for it, so here the parts
// it is made of are used by hand, with the command it will use.

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/server"
	"github.com/abd-ulbasit/same-tokens/internal/vllm"
)

// vllmCommand is the command of the design, with this program in the place of
// vLLM's.
func vllmCommand(state string) []string {
	return []string{os.Args[0], "-speaks", "vllm", "-state", state,
		"--host", "127.0.0.1", "--port", "{port}", "--served-model-name", "m", "--dtype", "float32", "--seed", "0",
		"--no-enable-prefix-caching", "--enable-logging-iteration-details", "--max-num-batched-tokens", "2048",
		"--no-async-scheduling", "--block-size", "32", "--max-model-len", "256",
		"--num-gpu-blocks-override", "{memory}"}
}

type vllmProcess struct {
	*server.Process
	client vllm.Client
	log    string
}

func startVLLM(t *testing.T, state string) vllmProcess {
	t.Helper()
	log := filepath.Join(t.TempDir(), "log")
	p, err := server.Start(t.Context(), vllmCommand(state), 128, 1, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Kill() })
	asked := vllm.Client{Port: p.Port}
	ctx := patience(t)
	for asked.Ready(ctx) != nil {
		select {
		case <-p.Done():
			said, _ := os.ReadFile(log)
			t.Fatalf("the server ended before it was ready: %s", said)
		case <-ctx.Done():
			t.Fatal("the server was not ready in time")
		case <-time.After(time.Millisecond):
		}
	}
	return vllmProcess{p, asked, log}
}

func (p vllmProcess) steps(t *testing.T) record.Steps {
	t.Helper()
	file, err := os.Open(p.log)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	steps, err := vllm.Steps(file)
	if err != nil {
		t.Fatal(err)
	}
	return *steps
}

// The settings are in the file that takes the server's output, the log outlives
// the server, and the next one has another start mark and gives the same rest.
func TestVLLMKilledAsAProcess(t *testing.T) {
	t.Setenv(asServer, "1")
	state, question := t.TempDir(), []int{1, 2, 3}
	p := startVLLM(t, state)
	file, err := os.Open(p.log)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	settings, complete, err := p.client.Settings(context.Background(), file)
	if err != nil || !complete || settings.Build != "vLLM v0.36.0" || !strings.Contains(settings.Info,
		"async_scheduling=False") || !strings.Contains(settings.Info, "enable_prefix_caching=False") {
		t.Errorf("%+v %v %v", settings, complete, err)
	}
	before, err := p.client.Counters(patience(t))
	if err != nil {
		t.Fatal(err)
	}
	var received []int
	_ = p.client.Stream(patience(t), question, 40, func(e client.Event) {
		if received = append(received, e.Tokens...); len(received) == 32 {
			p.Kill()
		}
	})
	left := p.steps(t)
	if len(received) < 32 || len(received) >= 40 || left.Reads != 1 || left.Context != 3 ||
		left.Lines < int64(len(received)) || left.Next != left.Lines-1 || left.Odd != 0 {
		t.Errorf("%d tokens, %+v", len(received), left)
	}
	again := startVLLM(t, state)
	rest, err := again.client.Ask(patience(t), slices.Concat(question, received[:32]), 8)
	counted, err2 := again.client.Counters(patience(t))
	if err != nil || err2 != nil || counted.Start == before.Start || counted.Calls != again.steps(t).Lines ||
		!slices.Equal(rest.Tokens[:len(received)-32], received[32:]) {
		t.Errorf("%v %v, %+v after %+v, %v", err, err2, counted, before, rest.Tokens)
	}
}

// Every flag that sametokens asks of vLLM's command, this program knows.
func TestVLLMFlagsOfTheTool(t *testing.T) {
	source, err := os.ReadFile("../sametokens/vllm_flags.go")
	if err != nil {
		t.Fatal(err)
	}
	asked := regexp.MustCompile(`(?m)^\t\{"--([a-z-]+)", `).FindAllStringSubmatch(string(source), -1)
	if len(asked) < 12 {
		t.Fatalf("found only %d flags in the tool", len(asked))
	}
	command := vllmCommand("")
	for _, flag := range asked {
		if !slices.Contains(command, "--"+flag[1]) || flag[1] != "port" && !slices.Contains(vllmOnly, flag[1]) {
			t.Errorf("--%s is not known to -speaks vllm", flag[1])
		}
	}
}

func TestVLLMListAndFlags(t *testing.T) {
	var said strings.Builder
	if err := run([]string{"-speaks", "vllm", "-list"}, &said); err != nil || !strings.Contains(said.String(), "hides-a-read") {
		t.Errorf("%v: %s", err, said.String())
	}
	for _, args := range [][]string{
		{"-speaks", "vllm", "-np", "8"},
		{"--dtype", "float32"},
		{"-speaks", "engine", "--max-model-len", "256"},
		{"-speaks", "vllm", "--host", "0.0.0.0", "-state", t.TempDir()},
		{"-speaks", "vllm", "--block-size", "16", "-state", t.TempDir()},
		{"-speaks", "vllm", "--served-model-name", "x", "-state", t.TempDir()},
	} {
		// No server can listen on this port: a flag that is let through ends here.
		if err := run(append(args, "-port", "-1"), &said); err == nil || !strings.Contains(err.Error(), "reading the flags") {
			t.Errorf("%v: %v", args, err)
		}
	}
}
