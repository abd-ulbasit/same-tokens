package main

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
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

// The test binary is also the server: started with this variable it runs main.
const asServer = "FAKESERVER_UNDER_TEST"

// With this one too, the server ends when its standard input does: when the test
// that holds the other end is gone, however it went, Ctrl-C and -timeout too.
const endsWithInput = "FAKESERVER_ENDS_WITH_ITS_INPUT"

func TestMain(m *testing.M) {
	if os.Getenv(asServer) != "" {
		// The second process of the lie survives must not: it waits on its own
		// input for the server to end, and then ends by itself.
		if os.Getenv(endsWithInput) != "" && !slices.Contains(os.Args, "-ghost") {
			go func() {
				io.Copy(io.Discard, os.Stdin)
				os.Exit(7)
			}()
		}
		main()
		return
	}
	os.Exit(m.Run())
}

type process struct {
	cmd   *exec.Cmd
	url   string
	ghost int // the id of the process outside the group, 0 for none
}

// start runs the server on a free port and waits for the line that names it.
func start(t *testing.T, args ...string) process {
	t.Helper()
	cmd := exec.Command(os.Args[0], append(args, "--port", "0")...)
	cmd.Env = append(os.Environ(), asServer+"=1", endsWithInput+"=1")
	if _, err := cmd.StdinPipe(); err != nil { // closed by Wait, or with this process
		t.Fatal(err)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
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
	ghost := 0
	for lines.Scan() {
		if _, id, ok := strings.Cut(lines.Text(), ghostLine); ok {
			ghost, _ = strconv.Atoi(id)
		}
		if _, url, ok := strings.Cut(lines.Text(), "listening on "); ok {
			// llama.cpp's form, for both servers that are started here.
			if !strings.HasPrefix(lines.Text(), "0.00.000.000 I srv  server_on_li: listening on ") {
				t.Errorf("the listening line is %q", lines.Text())
			}
			go io.Copy(io.Discard, log)
			return process{cmd, url, ghost}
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

func TestEndsWithItsInput(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-state", t.TempDir(), "--port", "0")
	cmd.Env = append(os.Environ(), asServer+"=1", endsWithInput+"=1")
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	input.Close()
	cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Errorf("ended with %v", cmd.ProcessState)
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

func TestDiesEarly(t *testing.T) {
	p := start(t, "-state", t.TempDir(), "-lie", "dies-early")
	rest, err := io.ReadAll(stream(t, p))
	if events := 1 + strings.Count(string(rest), "data: "); events != 2 || strings.Contains(string(rest), `"stop":true`) {
		t.Errorf("%d events (%v): %s", events, err, rest)
	}
	p.cmd.Wait()
	// It ended by itself, by no signal.
	if code := p.cmd.ProcessState.ExitCode(); code != 3 {
		t.Errorf("ended with %v", p.cmd.ProcessState)
	}
	if _, err := http.Get(p.url + "/health"); err == nil {
		t.Error("the port still answers")
	}
}

// killGroup does what the tool does: signal 9 for the whole process group.
func killGroup(t *testing.T, p process) {
	t.Helper()
	if err := syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	p.cmd.Wait()
}

func TestSurvives(t *testing.T) {
	p := start(t, "-state", t.TempDir(), "-lie", "survives")
	if p.ghost == 0 {
		t.Fatal("no process outside the group")
	}
	// Whatever happens, nothing is left running.
	t.Cleanup(func() { syscall.Kill(p.ghost, syscall.SIGKILL) })
	lines := stream(t, p)
	killGroup(t, p)
	if rest, _ := io.ReadAll(lines); strings.Contains(string(rest), `"stop":true`) {
		t.Error("the stream was finished")
	}
	response, err := (&http.Client{Timeout: time.Minute}).Get(p.url + "/health")
	if err != nil {
		t.Fatalf("after the kill nobody answers: %v", err)
	}
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Errorf("status %d", response.StatusCode)
	}
}

// Without the lie nothing answers after the same kill.
func TestAnHonestServerDoesNotSurvive(t *testing.T) {
	p := start(t, "-state", t.TempDir())
	killGroup(t, p)
	if _, err := http.Get(p.url + "/health"); err == nil {
		t.Error("the port still answers")
	}
}

// A server that was not answering leaves nothing behind: the lie is about the
// kill in the middle of an answer, and the servers a tool stops between answers
// must go as honest ones do.
func TestASurvivorStaysOnlyAfterAKillInAnAnswer(t *testing.T) {
	p := start(t, "-state", t.TempDir(), "-lie", "survives")
	t.Cleanup(func() { syscall.Kill(p.ghost, syscall.SIGKILL) })
	// One whole answer, so that this is not only about a server never asked.
	response, err := http.Post(p.url+"/completion", "application/json", strings.NewReader(
		strings.Replace(endless, `"stream":true`, `"stream":false`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(response.Body); err != nil || response.StatusCode != 200 {
		t.Fatalf("status %d: %v", response.StatusCode, err)
	}
	response.Body.Close()
	killGroup(t, p)
	// The second process needs a moment to see that it is to go.
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		again, err := client.Get(p.url + "/health")
		if errors.Is(err, syscall.ECONNREFUSED) {
			return
		}
		if err == nil {
			again.Body.Close()
		}
		if time.Now().After(deadline) {
			t.Fatalf("the port still answers: %v", err)
		}
	}
}

// The process that stays ends by itself, so a forgotten one does not pile up.
func TestSurvivorEndsByItself(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// The mark that a server leaves which ends in the middle of an answer.
	state := t.TempDir()
	if err := os.WriteFile(filepath.Join(state, "answering"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := serveGhost(listener, strings.NewReader(""), state, 10*time.Millisecond); err != nil {
		t.Error(err)
	}
	if _, err := http.Get("http://" + listener.Addr().String() + "/health"); err == nil {
		t.Error("the port still answers")
	}
}

func TestListAndUnknownLie(t *testing.T) {
	out := &strings.Builder{}
	if err := run([]string{"-list"}, out); err != nil || !strings.Contains(out.String(), "traffic-in-first-half\n") {
		t.Errorf("%v: %q", err, out.String())
	}
	err := run([]string{"-state", t.TempDir(), "-lie", "nonsense"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "nonsense") {
		t.Errorf("error %v", err)
	}
}
