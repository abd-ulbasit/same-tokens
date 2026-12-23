package server

// The servers in these tests are this test binary run again. childMark in the
// environment says so, and the arguments say which part it plays. Every part
// that stays writes its process id down, so that a test can look for it.

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"testing"
	"time"
)

const childMark = "SERVER_TEST_CHILD"

func TestMain(m *testing.M) {
	if os.Getenv(childMark) != "" {
		child(os.Args[1], os.Args[2:])
		return
	}
	os.Setenv(childMark, "1")
	os.Exit(m.Run())
}

func child(role string, args []string) {
	switch role {
	case "listen": // PIDS PORT
		note(args[0])
		listen(args[1])
	case "deaf": // PIDS PORT: a server that will not stop when asked
		signal.Ignore(syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
		note(args[0])
		listen(args[1])
	case "leave": // PIDS PORT: a server that moves to a process group of its own
		must(syscall.Setpgid(0, 0))
		note(args[0])
		listen(args[1])
	case "parent": // PIDS ROLE ARGS...: starts ROLE as a child and stays
		note(args[0])
		spawn(&syscall.SysProcAttr{}, args[1:])
		stay()
	case "escape": // PIDS PORT: the child leaves the group and keeps the port
		note(args[0])
		spawn(&syscall.SysProcAttr{Setpgid: true}, []string{"listen", args[0], args[1]})
		stay()
	case "orphan": // PIDS PORT: ends by itself and leaves a server behind
		spawn(&syscall.SysProcAttr{}, []string{"listen", args[0], args[1]})
		for !answers(args[1]) {
		}
	case "idle": // PIDS PORT: a server that never listens
		note(args[0])
		stay()
	case "claim": // PORT: says whether this process could claim it
		port, err := strconv.Atoi(args[0])
		must(err)
		pickPort = func() int { return port }
		_, _, err = claimPort()
		fmt.Println(err == nil)
	case "exit": // PORT CODE
		code, err := strconv.Atoi(args[1])
		must(err)
		os.Exit(code)
	case "signal": // PORT NUMBER: ends by sending itself a signal
		number, err := strconv.Atoi(args[1])
		must(err)
		must(syscall.Kill(os.Getpid(), syscall.Signal(number)))
		stay()
	case "say": // ARGS...: shows what it was given, on both outputs
		fmt.Println("out", args)
		fmt.Fprintln(os.Stderr, "err", args)
	case "tool": // PIDS ENDING LOG: a program that uses this package
		tool(args[0], args[1], args[2])
	}
}

// tool starts a server tree, says which group it is in and when it is up, and
// then ends as told.
func tool(pids, ending, log string) {
	command := []string{os.Args[0], "parent", pids, "parent", pids, "deaf", pids, "{port}"}
	p, err := Start(context.Background(), command, 1, 1, log)
	must(err)
	fmt.Println(p.group)
	for !answers(strconv.Itoa(p.Port)) {
	}
	fmt.Println("up")
	// The test writes one line when it has seen "up".
	_, err = os.Stdin.Read(make([]byte, 1))
	must(err)
	switch ending {
	case "panic":
		panic("planned")
	case "exit":
		os.Exit(3)
	case "return":
		return
	}
	stay()
}

func spawn(attributes *syscall.SysProcAttr, args []string) {
	cmd := exec.Command(os.Args[0], args...)
	cmd.SysProcAttr = attributes
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	must(cmd.Start())
}

func listen(port string) {
	listener, err := net.Listen("tcp", "127.0.0.1:"+port)
	must(err)
	for {
		conn, err := listener.Accept()
		must(err)
		conn.Close()
	}
}

func answers(port string) bool {
	conn, err := net.Dial("tcp", "127.0.0.1:"+port)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func note(file string) {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	must(err)
	_, err = fmt.Fprintln(f, os.Getpid())
	must(err)
	must(f.Close())
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// stay blocks until somebody kills the process. A bare select would not do: Go
// ends a program in which nothing can ever happen.
func stay() {
	for {
		time.Sleep(time.Hour)
	}
}
