package main

// The command behind HTTP, as real processes: what matters is what a reader of
// the port sees, and how the program ends.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/listen"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// asCommand in the environment makes this test binary be the command, and take
// the model file with that sha256 as the tiny model: see TestMain.
const asCommand = "ENGINE_TEST_AS_COMMAND_WITH_SHA"

// within is how long a test waits for a process. It only matters when something
// is wrong, and is below the 60 s that scripts/plant.sh gives.
const within = 30 * time.Second

// served is an engine that listens.
type served struct {
	url    string
	client *http.Client
	ended  chan error // what Wait said, when the process is gone
	said   *bytes.Buffer
}

// start runs command until it says where it listens. It is killed at the end of
// the test, or after within.
func start(t *testing.T, program string, env []string, more ...string) served {
	t.Helper()
	ctx, stop := context.WithTimeout(context.Background(), within)
	t.Cleanup(stop)
	args := append([]string{"-serve", "127.0.0.1:0", "-sizes", "tiny", "-together", "4", "-blocks", "8"}, more...)
	command := exec.CommandContext(ctx, program, args...)
	command.Env = append(append(command.Environ(), "GOMAXPROCS=4"), env...)
	errs, err := command.StderrPipe()
	if err == nil {
		err = command.Start()
	}
	if err != nil {
		t.Fatal(err)
	}
	in := bufio.NewReader(errs)
	line, err := in.ReadString('\n')
	address, found := strings.CutPrefix(strings.TrimSpace(line), "engine: listening on ")
	if err != nil || !found {
		rest, _ := io.ReadAll(in)
		t.Fatalf("%v: said %q and then %q, %v; want where it listens", args, line, rest, err)
	}
	s := served{url: "http://" + address, client: &http.Client{Timeout: within},
		ended: make(chan error, 1), said: &bytes.Buffer{}}
	go func() {
		io.Copy(s.said, in) // to its end, before Wait closes the pipe
		s.ended <- command.Wait()
	}()
	// Killed, and waited for, so that no engine outlives its test.
	t.Cleanup(func() {
		stop()
		s.ended <- <-s.ended
	})
	return s
}

func startTiny(t *testing.T, more ...string) served {
	t.Helper()
	return start(t, tool, nil, append([]string{"-model", tiny + "model.safetensors"}, more...)...)
}

func (s served) state(t *testing.T) wire.State {
	t.Helper()
	response, err := s.client.Get(s.url + "/state")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	state, err := listen.ReadState(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func (s served) post(t *testing.T, q wire.Question) (*http.Response, error) {
	t.Helper()
	body, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	return s.client.Post(s.url+"/answer", "application/json", bytes.NewReader(body))
}

// answer asks and gives the tokens of the whole answer.
func (s served) answer(t *testing.T, q wire.Question) (tokens []int) {
	t.Helper()
	response, err := s.post(t, q)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	text, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != 200 {
		t.Fatalf("status %d, %q, %v", response.StatusCode, text, err)
	}
	for _, line := range bytes.SplitAfter(text, []byte("\n")) {
		if len(line) > 0 {
			token, err := listen.ReadToken(line)
			if err != nil {
				t.Fatal(err)
			}
			tokens = append(tokens, token.Token)
		}
	}
	return tokens
}

func fileSum(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))[:16]
}

// The library's answers, at temperature 0 and at 0.8, and what the engine says
// about itself.
func TestServes(t *testing.T) {
	s := startTiny(t, "-piece", "1")
	var want, sampled struct {
		Temperature float64
		Questions   []struct {
			Prompt, Answer []int
			Seed           uint64
		}
	}
	readJSON(t, tiny+"tokens.json", &want)
	readJSON(t, tiny+"sampled.json", &sampled)
	for _, c := range []struct {
		name        string
		temperature float64
		file        any
	}{{"0", 0, &want}, {"0.8", sampled.Temperature, &sampled}} {
		for i, q := range want.Questions {
			if c.temperature != 0 {
				q = sampled.Questions[i]
			}
			got := s.answer(t, wire.Question{Tokens: q.Prompt, Length: len(q.Answer), Temperature: c.temperature, Seed: q.Seed})
			if !slices.Equal(got, q.Answer) {
				t.Errorf("temperature %s, question %d: %v, the library's %v", c.name, i+1, got, q.Answer)
			}
		}
	}
	got := s.state(t)
	conditions := fmt.Sprintf("model=%s program=%s system=%s/%s",
		fileSum(t, tiny+"model.safetensors"), fileSum(t, tool), runtime.GOOS, runtime.GOARCH)
	if got.Conditions != conditions || got.Broken != "" || len(got.Engine) != 16 || got.Questions != 12 {
		t.Errorf("%+v, want conditions %q, nothing broken, a mark of 16 and 12 questions", got, conditions)
	}
	// -piece reached the line: one question at a time, and no step had more than
	// one row. Without the limit a question is read many rows at once.
	if got.Rows != got.Steps {
		t.Errorf("%d rows in %d steps, -piece is 1", got.Rows, got.Steps)
	}
	if other := startTiny(t).state(t); other.Engine == got.Engine || other.Conditions != conditions {
		t.Errorf("started again: %+v, first %+v; want another mark, the same conditions", other, got)
	}
}

func TestBrokenVersionsSayWhatTheyBreak(t *testing.T) {
	var sampled struct {
		Temperature float64
		Questions   []struct {
			Prompt, Answer []int
			Seed           uint64
		}
	}
	readJSON(t, tiny+"sampled.json", &sampled)
	q := sampled.Questions[0]
	for _, c := range []struct{ flag, broken, end string }{
		{"-break-rule-1", "rule 1", " broken=1"},
		{"-break-rule-4", "rule 4", " broken=4"},
	} {
		s := startTiny(t, c.flag)
		state := s.state(t)
		if state.Broken != c.broken || !strings.HasSuffix(state.Conditions, c.end) {
			t.Errorf("%s: %+v, want broken %q and conditions ending in %q", c.flag, state, c.broken, c.end)
		}
		// Rule 4 counts its positions from the new tokens, so chance falls elsewhere.
		got := s.answer(t, wire.Question{Tokens: q.Prompt, Length: len(q.Answer), Temperature: sampled.Temperature, Seed: q.Seed})
		if c.broken == "rule 4" && slices.Equal(got, q.Answer) {
			t.Errorf("%s: the answer is the library's: the switch did nothing", c.flag)
		}
	}
}

// A step that fails ends the program with 2, and every reader sees a connection
// that was cut: no answer that lacks tokens ends in order.
func TestAFailedStepEndsTheProgram(t *testing.T) {
	model, sizes := brokenModel(t)
	s := start(t, os.Args[0], []string{asCommand + "=" + sizes.File}, "-model", model, "-blocks", "16")
	// Long, so that the status is out well before the first scores, which fail.
	long := make([]int, 250)
	response, err := s.post(t, wire.Question{Tokens: long, Length: 6})
	if err != nil || response.StatusCode != 200 {
		t.Fatalf("%v, %v: want the status before the step that fails", response, err)
	}
	defer response.Body.Close()
	if text, err := io.ReadAll(response.Body); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("the answer is %q and ended with %v, want it cut", text, err)
	}
	var exit *exec.ExitError
	err = <-s.ended
	s.ended <- err
	if !errors.As(err, &exit) || exit.ExitCode() != 2 {
		t.Errorf("the program ended with %v, want exit status 2", err)
	}
	if !strings.Contains(s.said.String(), "score of token") {
		t.Errorf("it said %q, want why the step failed", s.said)
	}
}

func TestWrongUsageOfServe(t *testing.T) {
	serving := []string{"-model", tiny + "model.safetensors", "-sizes", "tiny", "-serve", "127.0.0.1:0"}
	together := []string{"-together", "2", "-blocks", "4"}
	asking := []string{"-model", "m", "-sizes", "tiny", "-ask", "a", "-out", "o"}
	for _, c := range []struct {
		args []string
		said string
	}{
		{serving, "-serve needs -together and -blocks"},
		{slices.Concat(serving, together, []string{"-ask", "a"}), "without -ask and -out"},
		{slices.Concat(serving, together, []string{"-out", "o"}), "without -ask and -out"},
		{slices.Concat(serving, together, []string{"-break-rule-1", "-break-rule-4"}), "one rule at a time"},
		{slices.Concat(asking, []string{"-break-rule-4"}), "-break-rule-4 goes only with -serve"},
		{slices.Concat(serving[2:], together), "-model is needed"},
	} {
		// Every one ends at once: none may get as far as listening.
		ctx, stop := context.WithTimeout(context.Background(), within)
		said, err := exec.CommandContext(ctx, tool, c.args...).CombinedOutput()
		stop()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 2 || !strings.Contains(string(said), c.said) ||
			!strings.Contains(string(said), "usage:") {
			// Not Errorf: one that listens takes all of within, and a second would pass the time a plant has.
			t.Fatalf("%v: %v, %q; want exit status 2, %q and the usage", c.args, err, said, c.said)
		}
	}
}

func TestAddressThatIsTaken(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	address := taken.Addr().String()
	code, _, said := engineRun(t, "-model", tiny+"model.safetensors", "-sizes", "tiny",
		"-together", "2", "-blocks", "4", "-serve", address)
	if code != 2 || !strings.Contains(said, "-serve "+address) {
		t.Errorf("exit %d, %q", code, said)
	}
}
