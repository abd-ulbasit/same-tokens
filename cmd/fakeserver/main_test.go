package main

import (
	"bufio"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// The test binary is also the server: started with this variable it runs main.
const asServer = "FAKESERVER_UNDER_TEST"

func TestMain(m *testing.M) {
	if os.Getenv(asServer) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

type process struct {
	cmd *exec.Cmd
	url string
}

// start runs the server on a free port and waits for the line that names it.
func start(t *testing.T, args ...string) process {
	t.Helper()
	cmd := exec.Command(os.Args[0], append(args, "--port", "0")...)
	cmd.Env = append(os.Environ(), asServer+"=1")
	log, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})
	lines := bufio.NewScanner(log)
	for lines.Scan() {
		if _, url, ok := strings.Cut(lines.Text(), "listening on "); ok {
			go io.Copy(io.Discard, log)
			return process{cmd, url}
		}
	}
	t.Fatal("the server ended before it listened")
	return process{}
}

const endless = `{"prompt":[1],"n_predict":4000,"temperature":0,"ignore_eos":true,` +
	`"return_tokens":true,"cache_prompt":false,"stream":true,"timings_per_token":true}`

// stream starts a long answer and waits for its first line.
func stream(t *testing.T, p process) *bufio.Reader {
	t.Helper()
	response, err := http.Post(p.url+"/completion", "application/json", strings.NewReader(endless))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	lines := bufio.NewReader(response.Body)
	if _, err := lines.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	return lines
}

func TestKilledInTheMiddle(t *testing.T) {
	state := t.TempDir()
	first := start(t, "-state", state, "-np", "2", "-c", "5000", "-ub", "1")
	lines := stream(t, first)
	if err := first.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, lines) // the stream ends with the process
	first.cmd.Wait()
	status := first.cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Errorf("ended with %v", first.cmd.ProcessState)
	}
	if _, err := http.Get(first.url + "/health"); err == nil {
		t.Error("the port still answers")
	}
	if _, err := os.Stat(filepath.Join(state, "answering")); err != nil {
		t.Errorf("no mark for the answer that was in progress: %v", err)
	}

	second := start(t, "-state", state)
	response, err := http.Get(second.url + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if mark := response.Header.Get("Process-Start-Time-Unix"); mark != "2" {
		t.Errorf("start mark %q, want 2", mark)
	}
}

func TestBadCommandLines(t *testing.T) {
	state := t.TempDir()
	for name, args := range map[string][]string{
		"a flag of llama.cpp": {"-state", state, "-kvu"},
		"a word left over":    {"-state", state, "model.gguf"},
		"no state folder":     {"-np", "1"},
		"no slots":            {"-state", state, "-np", "0"},
		"a port out of range": {"-state", state, "--port", "70000"},
	} {
		if err := run(args, io.Discard); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
