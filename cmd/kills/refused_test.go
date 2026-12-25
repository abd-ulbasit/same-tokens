package main

// What ends without a record: the whole command with real processes, and
// something that must stop it.

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// A script is refused before anything starts: signal 9 would end its shell.
func TestAScriptIsRefused(t *testing.T) {
	for _, flag := range []string{"-engine", "-router"} {
		c := aCommand(t)
		script := filepath.Join(c.dir, "script")
		what := "#!/bin/sh\necho $$ >>" + filepath.Join(c.dir, "started") + "\n" + c.args[flag] + " \"$@\"\n"
		if err := os.WriteFile(script, []byte(what), 0o755); err != nil {
			t.Fatal(err)
		}
		c.args[flag] = script
		code, said := c.runIt(t)
		if _, err := os.Lstat(c.args["-out"]); code != 2 || err == nil || len(c.started()) != 0 ||
			!strings.Contains(said, flag+" "+script+": it is a script") {
			t.Errorf("exit %d, %q, the record: %v, %d started", code, said, err, len(c.started()))
		}
	}
}

// A program that starts the engine as its child is what the kill ends, and the
// engine lives on. That is no kill of an engine: there is no record.
func TestAKillThatMissesTheEngine(t *testing.T) {
	c := aCommand(t)
	c.args["-engine"] = c.standIn(t, "parent", "parent", filepath.Join(built, "engine"))
	// The engines that are left are for this test to end.
	t.Cleanup(func() {
		for _, n := range c.numbers("children") {
			_ = syscall.Kill(n, syscall.SIGKILL) // it may be gone already
		}
	})
	code, said := c.runIt(t)
	if _, err := os.Lstat(c.args["-out"]); code != 2 || err == nil ||
		!strings.Contains(said, "round 1: the engine at 127.0.0.1:") ||
		!strings.Contains(said, "still running and has to be ended by hand") {
		t.Errorf("exit %d, %q, the record: %v", code, said, err)
	}
	if n := len(c.numbers("children")); n != 2 {
		t.Errorf("%d engines behind the stand-ins, want 2", n)
	}
	c.allGone(t, 3)
}

// Without a record the end is 2, never 1, and nothing is left.
func TestNoRecord(t *testing.T) {
	engine := filepath.Join(built, "engine")
	for _, c := range []struct {
		flag, value, said string
		as                []string // makes the flag's value a stand-in of this kind
		started           int
	}{
		{flag: "-kills", value: "0", said: "-kills is 0"},
		{flag: "-model", said: "-model is needed"},
		{flag: "-tokens", value: "missing", said: "opening the reference tokens"},
		{flag: "-sampled", value: "missing", said: "opening the reference at a temperature"},
		{flag: "-engine", value: "missing", said: "-engine missing: looking for the program"},
		{flag: "-engine", as: []string{"exit"}, said: "waiting for a new engine", started: 1},
		{flag: "-router", as: []string{"exit"}, said: "waiting for the router", started: 3},
		// The second engine does not start.
		{flag: "-engine", as: []string{"once", engine}, said: "waiting for a new engine", started: 2},
	} {
		command := aCommand(t)
		if c.as != nil {
			c.value = command.standIn(t, "other", c.as...)
		}
		command.args[c.flag] = c.value
		code, said := command.runIt(t)
		if _, err := os.Lstat(command.args["-out"]); code != 2 || !strings.Contains(said, c.said) || err == nil {
			t.Errorf("%s %s: exit %d, %q, the record: %v", c.flag, c.value, code, said, err)
		}
		command.allGone(t, c.started)
	}
}

func TestARecordIsNotReplaced(t *testing.T) {
	// A folder that is not there, or is none, is seen before anything starts.
	for name, said := range map[string]string{"missing/run": "looking for its folder", "engine/run": "-out"} {
		c := aCommand(t)
		c.args["-out"] = filepath.Join(c.dir, name)
		if code, got := c.runIt(t); code != 2 || !strings.Contains(got, said) || len(c.started()) != 0 {
			t.Errorf("%s: exit %d, %q, %d started", name, code, got, len(c.started()))
		}
	}

	c := aCommand(t)
	if err := os.WriteFile(c.args["-out"], []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, said := c.runIt(t)
	if data, _ := os.ReadFile(c.args["-out"]); code != 2 || string(data) != "old" || len(c.started()) != 0 ||
		!strings.Contains(said, "the file is there already") {
		t.Errorf("exit %d, %q, the file holds %q", code, said, data)
	}
	if err := newFile(c.args["-out"], []byte("new")); err == nil {
		t.Error("newFile replaced a file")
	}
}
