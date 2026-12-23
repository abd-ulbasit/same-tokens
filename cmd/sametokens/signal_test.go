package main

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// interrupt runs the command until a server start says, through a pipe, that it
// is there. Then the signal goes to the command's process group, as Ctrl-C in a
// terminal does.
func interrupt(t *testing.T, b bench, signal syscall.Signal) {
	t.Helper()
	if err := syscall.Mkfifo(b.path("reached"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(tool, b.args("run", "out.json")...)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { cmd.Wait(); close(ended) }()
	defer func() { cmd.Process.Kill(); <-ended }()
	reached := make(chan error, 1)
	go func() {
		_, err := os.ReadFile(b.path("reached"))
		reached <- err
	}()
	select {
	case err := <-reached:
		if err != nil {
			t.Fatal(err)
		}
	case <-ended:
		t.Fatalf("ended by itself:\n%s", errs.String())
	}
	if err := syscall.Kill(-cmd.Process.Pid, signal); err != nil {
		t.Fatal(err)
	}
	// Whoever waits presses again. That must not end the tool before its servers.
	for range 20 {
		select {
		case <-ended:
		case <-time.After(5 * time.Millisecond):
			_ = syscall.Kill(-cmd.Process.Pid, signal) // it may have ended just now
		}
	}
	// The limits of the run are minutes. Far longer than a stop takes, also on
	// a loaded machine, and shorter than any of them.
	select {
	case <-ended:
	case <-time.After(90 * time.Second):
		t.Fatal("did not stop")
	}
	b.noneLeft()
	got := result{cmd.ProcessState.ExitCode(), out.String(), errs.String()}
	want(t, got, 2, "", "stopped by a signal")
	if got.stdout != "" {
		t.Errorf("standard output:\n%s", got.stdout)
	}
	if left := b.filesLike("out.json"); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}
}

// The first server never gets ready.
func TestCtrlCAtTheStart(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.write("hook-1", "echo >reached\nexec sleep 600\n")
	interrupt(t, b, syscall.SIGINT)
}

// Starts 1 to 4 are the situations before the kills. Start 5 is the server of
// the first kill, start 6 the one that should answer its second half.
//
// Here the test itself is the fifth server: it is ready, its log is complete,
// and it holds the stream open, so the signal comes while the tool is waiting in
// the answer it means to cut.
func TestCtrlCInTheStreamThatIsToBeKilled(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	if err := syscall.Mkfifo(b.path("port"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The last word of the command is the port.
	b.write("hook-5", "eval port=\\${$#}\necho '0.00.000.000 I srv  server_run_i: model loaded' >&2\n"+
		"echo $port >port\nexec sleep 600\n")
	served := make(chan error, 1)
	go func() { served <- holdStream(b) }()
	interrupt(t, b, syscall.SIGINT)
	// interrupt only signals once the stream has said it is there.
	if err := <-served; err != nil {
		t.Error(err)
	}
}

// holdStream waits for the port, answers on it that it is ready, and on a stream
// says "reached" and then waits until the client gives up.
func holdStream(b bench) error {
	text, err := os.ReadFile(b.path("port"))
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:"+strings.TrimSpace(string(text)))
	if err != nil {
		return err
	}
	given := make(chan error, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("POST /completion", func(_ http.ResponseWriter, r *http.Request) {
		// Read it all, or the server does not notice that the client has gone.
		io.Copy(io.Discard, r.Body)
		// Not empty: macOS can lose the end of a pipe that nothing was written to.
		err := os.WriteFile(b.path("reached"), []byte("\n"), 0o600)
		<-r.Context().Done()
		given <- err
	})
	server := &http.Server{Handler: mux}
	go server.Serve(listener)
	defer server.Close()
	return <-given
}

// A closed terminal sends HUP.
func TestHangUp(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.write("hook-1", "echo >reached\nexec sleep 600\n")
	interrupt(t, b, syscall.SIGHUP)
}

// Under nohup HUP is ignored, and a long run has to stay that way. The first
// server sends it to the tool, which is its parent.
func TestHangUpUnderNohup(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.write("hook-1", "kill -HUP $PPID\n")
	args := append([]string{"-c", `trap "" HUP; exec "$0" "$@"`, tool}, b.args("run", "out.json")...)
	said, err := exec.Command("/bin/sh", args...).CombinedOutput()
	if err != nil {
		t.Errorf("%v:\n%s", err, said)
	}
	b.noneLeft()
}

func TestTermBetweenTheHalvesOfAKill(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.write("hook-6", "echo >reached\nexec sleep 600\n")
	interrupt(t, b, syscall.SIGTERM)
	if !strings.Contains(string(b.read("pids")), "\n") {
		t.Error("no server was started")
	}
}
