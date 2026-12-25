package main

// -speaks engine, as a process of its own: what the tool starts and kills.

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/own"
)

// engineAt is our client for a process that speaks like our engine.
func engineAt(t *testing.T, p process) own.Client {
	t.Helper()
	_, port, _ := strings.Cut(p.url, "127.0.0.1:")
	n, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	return own.Client{Port: n}
}

// patience only matters when something is wrong.
func patience(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func startEngine(t *testing.T, more ...string) process {
	t.Helper()
	return start(t, append([]string{"-speaks", "engine", "-together", "8", "-blocks", "64"}, more...)...)
}

// The stream is killed while the last token has not come.
func TestEngineKilledInTheMiddle(t *testing.T) {
	state := t.TempDir()
	p := startEngine(t, "-state", state)
	got := 0
	err := engineAt(t, p).Stream(patience(t), []int{1, 2, 3}, 40, func(client.Event) {
		if got++; got == 32 {
			killGroup(t, p)
		}
	})
	if err == nil || got < 32 || got >= 40 {
		t.Errorf("%d tokens, %v", got, err)
	}
	again := startEngine(t, "-state", state, "-break-rule-1")
	server, _, err := engineAt(t, again).Settings(patience(t), nil)
	counted, err2 := engineAt(t, again).Counters(patience(t))
	if err != nil || err2 != nil || server.Broken != "rule 1" || counted.Start != "FAKE000000000002" {
		t.Errorf("%+v %v, %+v %v", server, err, counted, err2)
	}
}

// The process ends by itself before the third line of an answer.
func TestEngineDiesEarly(t *testing.T) {
	p := startEngine(t, "-state", t.TempDir(), "-lie", "dies-early")
	got := 0
	err := engineAt(t, p).Stream(patience(t), []int{1, 2, 3}, 8, func(client.Event) { got++ })
	if err == nil || got > 2 {
		t.Errorf("%d tokens, %v", got, err)
	}
	p.cmd.Wait()
	if code := p.cmd.ProcessState.ExitCode(); code != 3 {
		t.Errorf("exit code %d", code)
	}
}

// After a kill in the middle of an answer something still answers on the port.
func TestEngineSurvives(t *testing.T) {
	p := startEngine(t, "-state", t.TempDir(), "-lie", "survives")
	if p.ghost == 0 {
		t.Fatal("no process outside the group")
	}
	t.Cleanup(func() { syscall.Kill(p.ghost, syscall.SIGKILL) })
	// Killed at the first line: the last one of 4000 is far off.
	killed := false
	_ = engineAt(t, p).Stream(patience(t), []int{1}, 900, func(client.Event) {
		if !killed {
			killed = true
			killGroup(t, p)
		}
	})
	response, err := (&http.Client{Timeout: time.Minute}).Get(p.url + "/state")
	if err != nil {
		t.Fatalf("after the kill nobody answers: %v", err)
	}
	response.Body.Close()
}

func TestEngineListAndRefusals(t *testing.T) {
	out := &strings.Builder{}
	if err := run([]string{"-speaks", "engine", "-list"}, out); err != nil ||
		!strings.Contains(out.String(), "keeps-secretly\n") || strings.Contains(out.String(), "drafts\n") {
		t.Errorf("%v: %q", err, out.String())
	}
	for _, c := range []struct{ args, names string }{
		{"-speaks engine -lie drafts", "drafts"},
		{"-speaks engine -lie nonsense", "nonsense"},
		{"-lie other-score", "other-score"},
		{"-speaks nothing", "nothing"},
		{"-speaks engine -np 8", "-np"},
		{"-speaks engine -c 8", "-c"},
		{"-together 8", "-together"},
		{"-break-rule-1", "-break-rule-1"},
	} {
		// No port is -1: a flag that is taken after all ends here, and does not serve.
		args := append(strings.Fields(c.args), "-state", t.TempDir(), "--port", "-1")
		if err := run(args, io.Discard); err == nil || !strings.Contains(err.Error(), c.names) {
			t.Errorf("%s: %v", c.args, err)
		}
	}
}

// The program waits before the last token of its first answers: the tool's kill
// has to come before it.
func TestEngineProgramPauses(t *testing.T) {
	p := startEngine(t, "-state", t.TempDir())
	begun := time.Now()
	if _, err := engineAt(t, p).Ask(patience(t), []int{1, 2, 3}, 4); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(begun); took < fake.EnginePause {
		t.Errorf("the answer took %v, at least %v expected", took, fake.EnginePause)
	}
}
