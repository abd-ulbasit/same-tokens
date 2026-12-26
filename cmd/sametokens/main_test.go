package main

// These tests run the built command against cmd/fakeserver, as a user would:
// what matters is the exit code, what goes to which stream, and what is left on
// disk and running afterwards.

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// tool and fakeserver are the built commands, made once for all tests. Run with
// -count=1: "go test" does not see the sources of what is built here, and would
// keep an old "ok" after a change to them.
var tool, fakeserver string

func TestMain(m *testing.M) {
	if program := os.Getenv(asFront); program != "" {
		fmt.Fprintln(os.Stderr, serveFront(program, os.Args[1:]))
		os.Exit(1)
	}
	if os.Getenv(asEngine) != "" {
		fmt.Fprintln(os.Stderr, serveEngine(os.Args[1:]))
		os.Exit(1)
	}
	if os.Getenv(asVLLM) != "" {
		fmt.Fprintln(os.Stderr, "fakeserver:", serveVLLM(os.Args[1:])) // the start serversSaid prints
		os.Exit(1)
	}
	folder, err := os.MkdirTemp("", "sametokens-test")
	if err != nil {
		panic(err)
	}
	tool, fakeserver = filepath.Join(folder, "sametokens"), filepath.Join(folder, "bin", "fakeserver")
	for path, source := range map[string]string{tool: ".", fakeserver: "../fakeserver"} {
		if said, err := exec.Command("go", "build", "-o", path, source).CombinedOutput(); err != nil {
			panic(fmt.Sprintf("building %s: %v: %s", source, err, said))
		}
	}
	code := m.Run()
	os.RemoveAll(folder)
	os.Exit(code)
}

// six short questions, so that a whole run takes seconds.
const six = `{
  "model": "fake",
  "commit": "0",
  "questions": [
    {"number": 1, "text": "a", "tokens": [11]},
    {"number": 2, "text": "b", "tokens": [21, 22]},
    {"number": 3, "text": "c", "tokens": [31, 32, 33]},
    {"number": 4, "text": "d", "tokens": [41, 42, 43, 44]},
    {"number": 5, "text": "e", "tokens": [51, 52]},
    {"number": 6, "text": "f", "tokens": [61, 62, 63]}
  ]
}
`

// bench is a folder with everything one test needs.
type bench struct {
	t      *testing.T
	folder string
}

func newBench(t *testing.T) bench {
	t.Helper()
	b := bench{t, t.TempDir()}
	b.write("six.json", six)
	// Each server writes its id first, so that a test can see whether one was
	// left. A start that has a file hook-N runs it before the server.
	b.write("server.sh", fmt.Sprintf("#!/bin/sh\ncd '%s'\necho $$ >>pids\nn=$(($(wc -l <pids)))\n"+
		"extra=\nif [ -f hook ]; then . ./hook; fi\nif [ -f hook-$n ]; then . ./hook-$n; fi\nexec '%s' \"$@\" $extra\n", b.folder, fakeserver))
	return b
}

func (b bench) path(name string) string { return filepath.Join(b.folder, name) }

// write makes a file that may be run. A program that another test starts in the
// middle would hold it open for a moment, and Linux does not run a file that is
// open for writing ("text file busy"). So no program starts meanwhile.
func (b bench) write(name, text string) {
	b.t.Helper()
	syscall.ForkLock.RLock()
	err := os.WriteFile(b.path(name), []byte(text), 0o700)
	syscall.ForkLock.RUnlock()
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b bench) read(name string) []byte {
	b.t.Helper()
	text, err := os.ReadFile(b.path(name))
	if err != nil {
		b.t.Fatal(err)
	}
	return text
}

// args is a command line with the small plan and the fake behind "--".
func (b bench) args(verb, out string, more ...string) []string {
	args := []string{verb, "-o", b.path(out), "-questions", b.path("six.json"), "-logs", b.path("logs"),
		"-length", "32", "-at-once", "4", "-limit", "64", "-memory", "1024"}
	if verb == "run" {
		args = append(args, "-low-memory", "64", "-cuts", "8,16")
	}
	args = append(args, more...)
	return append(args, "--", b.path("server.sh"), "-state", b.folder, "-np", "8",
		"-ub", "{limit}", "-c", "{memory}", "--port", "{port}")
}

type result struct {
	code           int
	stdout, stderr string
}

// call runs the built command and then looks for servers it left behind.
func (b bench) call(args ...string) result {
	b.t.Helper()
	cmd := exec.Command(tool, args...)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		b.t.Fatal(err)
	}
	b.noneLeft()
	return result{cmd.ProcessState.ExitCode(), out.String(), errs.String()}
}

// noneLeft fails when a server that was started is still there. "behind" has
// the engines that a front started (front_test.go).
func (b bench) noneLeft() {
	b.t.Helper()
	text, _ := os.ReadFile(b.path("pids")) // none when nothing was started
	behind, _ := os.ReadFile(b.path("behind"))
	// An engine behind a front is not the tool's child: after the kill it can be
	// there for a moment, until the system has taken it away.
	for late := time.Now().Add(5 * time.Second); time.Now().Before(late) && alive(string(behind)); {
		time.Sleep(10 * time.Millisecond)
	}
	for _, field := range strings.Fields(string(text) + string(behind)) {
		pid, err := strconv.Atoi(field)
		if err != nil || pid <= 1 {
			b.t.Fatalf("not a process id: %q", field)
		}
		if !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			syscall.Kill(pid, syscall.SIGKILL)
			b.t.Errorf("server %d was left running", pid)
		}
	}
}

// alive says whether one of these processes is still there.
func alive(pids string) bool {
	return slices.ContainsFunc(strings.Fields(pids), func(field string) bool {
		pid, err := strconv.Atoi(field)
		return err == nil && pid > 1 && syscall.Kill(pid, 0) == nil
	})
}

// files are the names in the bench, to see that nothing half made is left.
func (b bench) filesLike(part string) []string {
	b.t.Helper()
	found, err := filepath.Glob(b.path("*" + part + "*"))
	if err != nil {
		b.t.Fatal(err)
	}
	return found
}

// want fails unless the code is right, and each text is on its stream.
func want(t *testing.T, got result, code int, stdout, stderr string) {
	t.Helper()
	if got.code != code || !strings.Contains(got.stdout, stdout) || !strings.Contains(got.stderr, stderr) {
		t.Fatalf("code %d, want %d, with %q on standard output and %q on standard error\n%s\n%s",
			got.code, code, stdout, stderr, got.stdout, got.stderr)
	}
}

func sum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
