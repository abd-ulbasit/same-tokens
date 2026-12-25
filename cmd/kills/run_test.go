package main

// The whole command with real processes: the engine and the router built from
// this repository, and the tiny model. Each is started through a stand-in that
// writes down its process number, so that a test can see that it is gone.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
)

const tiny = "../../reference/tiny/"

// built is the folder with the engine, the router and this command. Run with
// -count=1: "go test" does not see the sources of what is built here.
var built string

func TestMain(m *testing.M) {
	standIn() // returns when this is not one
	folder, err := os.MkdirTemp("", "kills-test")
	if err != nil {
		panic(err)
	}
	built = folder
	for name, source := range map[string]string{"engine": "../engine", "router": "../router", "kills": "."} {
		if said, err := exec.Command("go", "build", "-o", filepath.Join(built, name), source).CombinedOutput(); err != nil {
			panic(fmt.Sprintf("building %s: %v: %s", name, err, said))
		}
	}
	code := m.Run()
	os.RemoveAll(folder)
	os.Exit(code)
}

func quiet() *log.Logger { return log.New(io.Discard, "", 0) }

type command struct {
	dir  string
	args map[string]string
}

func aCommand(t *testing.T) command {
	t.Helper()
	c := command{dir: t.TempDir()}
	c.args = map[string]string{
		"-engine": c.standIn(t, "engine", "become", filepath.Join(built, "engine")),
		"-router": c.standIn(t, "router", "become", filepath.Join(built, "router")),
		"-model":  tiny + "model.safetensors", "-sizes": "tiny",
		"-tokens": tiny + "tokens.json", "-sampled": tiny + "sampled.json",
		"-kills": "4", "-out": filepath.Join(c.dir, "run"),
	}
	return c
}

func (c command) list(more ...string) []string {
	var list []string
	for flag, value := range c.args {
		list = append(list, flag, value)
	}
	return append(list, more...)
}

func (c command) started() []int { return c.numbers("started") }

// numbers reads the process numbers that stand-ins wrote into a file.
func (c command) numbers(name string) []int {
	data, _ := os.ReadFile(filepath.Join(c.dir, name)) // none when there is no file
	var numbers []int
	for _, word := range strings.Fields(string(data)) {
		if n, err := strconv.Atoi(word); err == nil {
			numbers = append(numbers, n)
		}
	}
	return numbers
}

// allGone says that nothing the command started goes on running. It ends what
// does, so that a failed test leaves nothing behind.
func (c command) allGone(t *testing.T, atLeast int) {
	t.Helper()
	started := c.started()
	if len(started) < atLeast {
		t.Errorf("%d processes were started, want %d or more", len(started), atLeast)
	}
	for _, n := range started {
		if err := syscall.Kill(n, 0); !errors.Is(err, syscall.ESRCH) {
			t.Errorf("process %d is still there: %v", n, err)
			_ = syscall.Kill(n, syscall.SIGKILL)
		}
	}
}

// runIt runs the command in this process.
func (c command) runIt(t *testing.T, more ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var said bytes.Buffer
	code := run(ctx, c.list(more...), &said)
	return code, said.String()
}

func readRun(t *testing.T, path string) kills.Run {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := kills.ReadRun(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestKillsWithRealEngines(t *testing.T) {
	c := aCommand(t)
	code, said := c.runIt(t)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, said)
	}
	got := readRun(t, c.args["-out"])
	var rounds [3]int
	for _, k := range got.Kills {
		rounds[k.Last.Waiting]++
	}
	want := fmt.Sprintf("0, 1 and 2 unfinished answers in %d, %d and %d rounds", rounds[0], rounds[1], rounds[2])
	if !strings.Contains(said, want) {
		t.Errorf("it said %q, want %q", said, want)
	}
	// Two engines, a new one after each kill, and the router.
	c.allGone(t, 7)
	if got.Where != "processes" || got.Length != 180 || len(got.Kills) != 4 {
		t.Fatalf("%q, length %d, %d kills", got.Where, got.Length, len(got.Kills))
	}
	// Alone, by question and temperature. The two engines agree, and are two.
	alone := map[string]kills.Answer{}
	for i, a := range got.Alone[0] {
		other := got.Alone[1][i]
		key := fmt.Sprint(a.Question, a.Temperature)
		alone[key] = a
		same(t, "alone, "+key, other, a)
		if len(a.Lines) != 180 || a.Lines[0].Engine == other.Lines[0].Engine {
			t.Fatalf("alone, %s: %d lines, both engines %q", key, len(a.Lines), a.Lines[0].Engine)
		}
	}
	if len(alone) != 12 || len(got.Alone[1]) != 12 {
		t.Fatalf("%d and %d answers alone, want 12", len(alone), len(got.Alone[1]))
	}
	next := got.Kills[0].Survivor
	for r, k := range got.Kills {
		cut := planned(r, 6, 180).cut
		if k.Signal != 9 || k.Last.Engine != k.Victim || k.Next == "" || k.Survivor != next || k.After.Waiting != 0 {
			t.Errorf("round %d: %+v", r+1, k)
		}
		next = k.Next
		handed := 0
		for _, a := range k.Answers {
			same(t, fmt.Sprintf("round %d, question %d at %g", r+1, a.Question, a.Temperature),
				a, alone[fmt.Sprint(a.Question, a.Temperature)])
			if a.Lines[0].Engine == k.Victim {
				handed++
				if len(a.Lines) != 180 || a.Lines[cut-1].Engine != k.Victim || a.Lines[cut].Engine != k.Survivor {
					t.Errorf("round %d: the hand-over is not behind line %d", r+1, cut)
				}
			}
		}
		if handed != 2 {
			t.Errorf("round %d: %d answers began at the victim", r+1, handed)
		}
	}
}

func same(t *testing.T, name string, got, want kills.Answer) {
	t.Helper()
	if got.Problem != "" || len(got.Lines) != len(want.Lines) {
		t.Fatalf("%s: %d lines and %q", name, len(got.Lines), got.Problem)
	}
	for i, line := range got.Lines {
		if line.Token != want.Lines[i].Token || line.Fingerprint != want.Lines[i].Fingerprint {
			t.Fatalf("%s, token %d: %+v, alone %+v", name, i+1, line, want.Lines[i])
		}
	}
}

// Both switches reach the engines.
func TestSwitchesAreHandedOn(t *testing.T) {
	for _, flag := range []string{"-break-rule-1", "-break-rule-4"} {
		c := aCommand(t)
		c.args["-kills"] = "1"
		code, said := c.runIt(t, flag)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", flag, code, said)
		}
		want := map[string]string{"-break-rule-1": "rule 1", "-break-rule-4": "rule 4"}[flag]
		k := readRun(t, c.args["-out"]).Kills[0]
		if k.Broken != want || k.Last.Broken != want || k.Before.Broken != want {
			t.Errorf("%s: broken %q", flag, k.Broken)
		}
		c.allGone(t, 4)
	}
}

// A signal in the middle of the rounds ends everything.
func TestSignal(t *testing.T) {
	for _, signal := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		c := aCommand(t)
		c.args["-kills"] = "100000"
		program := exec.Command(filepath.Join(built, "kills"), c.list()...)
		var said bytes.Buffer
		program.Stderr = &said
		if err := program.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() { ended <- program.Wait() }()
		// The fifth process is the engine of the second kill: the rounds run.
		for deadline := time.After(time.Minute); len(c.started()) < 5; {
			select {
			case err := <-ended:
				t.Fatalf("it ended, %v: %s", err, &said)
			case <-deadline:
				program.Process.Kill()
				t.Fatalf("no round after a minute: %s", &said)
			case <-time.After(10 * time.Millisecond):
			}
		}
		if err := program.Process.Signal(signal); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ended:
		case <-time.After(time.Minute):
			program.Process.Kill()
			t.Fatalf("still there a minute after %v", signal)
		}
		if _, err := os.Lstat(c.args["-out"]); program.ProcessState.ExitCode() != 2 || err == nil {
			t.Errorf("%v: %v, %q, the record: %v", signal, program.ProcessState, &said, err)
		}
		c.allGone(t, 5)
	}
}
