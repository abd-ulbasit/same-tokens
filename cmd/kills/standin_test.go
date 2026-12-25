package main

// A stand-in is this test binary under another name, with a file beside it that
// says what to be. It is a compiled program, as the command wants, and it writes
// down its process number before it does anything.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// standIn makes a stand-in called name. what is its kind and, for some, the
// program behind it.
func (c command) standIn(t *testing.T, name string, what ...string) string {
	t.Helper()
	path := filepath.Join(c.dir, name)
	self, err := os.Executable()
	if err == nil {
		err = os.Symlink(self, path)
	}
	if err == nil {
		err = os.WriteFile(path+".as", []byte(strings.Join(what, "\n")), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// standIn is what TestMain does first. It does not return in a stand-in.
func standIn() {
	data, err := os.ReadFile(os.Args[0] + ".as")
	if err != nil {
		return
	}
	what := strings.Split(string(data), "\n")
	dir := filepath.Dir(os.Args[0])
	note(filepath.Join(dir, "started"), os.Getpid())
	switch what[0] {
	case "exit":
		os.Exit(3)
	case "once": // the second one that starts does not
		if started, _ := os.ReadFile(filepath.Join(dir, "started")); bytes.Count(started, []byte("\n")) > 1 {
			os.Exit(3)
		}
	case "parent":
		child := exec.Command(what[1], os.Args[1:]...)
		child.Stderr = os.Stderr
		if err := child.Start(); err != nil {
			panic(err)
		}
		note(filepath.Join(dir, "children"), child.Process.Pid)
		_ = child.Wait() // until one of the two is killed
		os.Exit(3)
	}
	panic(syscall.Exec(what[1], append(append([]string{what[1]}, os.Args[1:]...), what[2:]...), os.Environ()))
}

// note adds a process number to a file.
func note(path string, n int) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err == nil {
		_, err = fmt.Fprintln(file, n)
	}
	if err != nil {
		panic(err)
	}
	file.Close()
}
