package main

// What is refused, and that nothing is left on disk then.

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// refused runs the command and demands exit code 2, the words in said, nothing
// on standard output, no progress and no new file.
func refused(t *testing.T, args []string, out string, said ...string) {
	t.Helper()
	code, stdout, stderr := engineRun(t, args...)
	if code != 2 || stdout != "" {
		t.Errorf("%q: exit %d, standard output %q", args, code, stdout)
	}
	for _, words := range said {
		if !strings.Contains(stderr, words) {
			t.Errorf("%q: errors do not say %q:\n%s", args, words, stderr)
		}
	}
	if strings.Contains(stderr, "tokens read") {
		t.Errorf("%q: a question was answered:\n%s", args, stderr)
	}
	if left, _ := filepath.Glob(out + "*"); len(left) != 0 {
		t.Errorf("%q: left on disk: %v", args, left)
	}
}

func TestWrongUsage(t *testing.T) {
	ask, _, _ := tinyAsk(t)
	out := filepath.Join(t.TempDir(), "run.json")
	all := []string{"-model", tiny + "model.safetensors", "-sizes", "tiny", "-ask", ask, "-out", out}
	for i := 0; i < len(all); i += 2 {
		refused(t, slices.Concat(all[:i], all[i+2:]), out, all[i]+" ", "usage:")
	}
	for _, c := range []struct {
		more []string
		said string
	}{
		{[]string{"-sizes", "big"}, `"big"`},
		{[]string{"-threads", "0"}, "-threads"},
		{[]string{"-piece", "-1"}, "-piece"},
		{[]string{"-together", "-1"}, "-together is -1"},
		{[]string{"-blocks", "-2"}, "-blocks is -2"},
		{[]string{"-together", "2"}, "-together is 2 and -blocks is 0"},
		{[]string{"-blocks", "9"}, "-together is 0 and -blocks is 9"},
		{[]string{"-fast"}, "-fast"},
		{[]string{"more"}, `"more"`},
	} {
		refused(t, slices.Concat(all, c.more), out, c.said, "usage:")
	}
}

// Every case is refused before the model is read: the model is not there.
func TestRefusedAsks(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run.json")
	for _, c := range []struct {
		ask  string
		said string
	}{
		{`0, [[1]], []`, "questions[0] (question 1): length 0, want at least 1 token"},
		{`24, [], []`, "questions: there is none"},
		{`24, [[1],[]], []`, "questions[1] (question 2): a question of 0 tokens"},
		{`24, [[1],[2,-1]], []`, "questions[1] (question 2): token -1 at position 1"},
		{`24, [[64]], []`, "questions[0] (question 1): token 64 at position 0"},
		{`256, [[1]], []`, "questions[0] (question 1): 1 tokens and 256 of the answer"},
		{`9223372036854775807, [[1]], []`, "questions[0] (question 1)"},
		{`24, [[1]], [[0,0]]`, "watch[0]: there is no question 0"},
		{`24, [[1]], [[2,0]]`, "watch[0]: there is no question 2"},
		{`24, [[1]], [[1,-1]]`, "watch[0]: position -1"},
		{`24, [[1,2,3]], [[1,2],[1,1]]`, "watch[1]: position 1 of question 1 comes before its last token, at 2"},
		{`24, [[1]], [[1,24]]`, "watch[0]: position 24 of question 1 is never read"},
		{`24, [[1]], [[1,0],[1,3],[1,0]]`, "watch[2]: the same place as watch[0]"},
	} {
		var ask report.Ask
		var watch [][2]int
		parts := "[" + c.ask + "]"
		if err := json.Unmarshal([]byte(parts), &[]any{&ask.Length, &ask.Questions, &watch}); err != nil {
			t.Fatal(err)
		}
		for _, w := range watch {
			ask.Watch = append(ask.Watch, report.Place{Question: w[0], Position: w[1]})
		}
		path := writeAsk(t, ask)
		refused(t, []string{"-model", "no-such-model", "-sizes", "tiny", "-ask", path, "-out", out},
			out, path+": "+c.said)
	}
}

// The last position the engine reads, and the largest length that fits.
func TestLargestThatFits(t *testing.T) {
	ask := writeAsk(t, report.Ask{Length: 255, Questions: [][]int{{63}},
		Watch: []report.Place{{Question: 1, Position: 254}}})
	out := filepath.Join(t.TempDir(), "run.json")
	code, _, stderr := engineRun(t, "-model", tiny+"model.safetensors", "-sizes", "tiny", "-ask", ask, "-out", out)
	if code != 0 || !strings.Contains(stderr, "255 written") {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}
}

func TestUnreadableFiles(t *testing.T) {
	ask, _, _ := tinyAsk(t)
	out := filepath.Join(t.TempDir(), "run.json")
	missing := filepath.Join(t.TempDir(), "missing")
	garbage := writeFile(t, "garbage", []byte("not a model"))
	model := tiny + "model.safetensors"
	for _, c := range []struct{ model, sizes, ask, out, said string }{
		{missing, "tiny", ask, out, missing},
		{garbage, "tiny", ask, out, garbage},
		{model, "smollm2", ask, out, "want " + engine.SmolLM2.File},
		{model, "tiny", missing, out, missing},
		{model, "tiny", garbage, out, "reading the ask file"},
		{model, "tiny", ask, filepath.Join(missing, "run.json"), "cannot write"},
	} {
		refused(t, []string{"-model", c.model, "-sizes", c.sizes, "-ask", c.ask, "-out", c.out}, out, c.said)
	}
}

// A run that exists is not replaced, and this is seen before the model is read.
func TestOutThatExists(t *testing.T) {
	ask, _, _ := tinyAsk(t)
	out := writeFile(t, "run.json", []byte("an earlier run"))
	code, _, stderr := engineRun(t, "-model", "no-such-model", "-sizes", "tiny", "-ask", ask, "-out", out)
	if code != 2 || !strings.Contains(stderr, "exists already") {
		t.Errorf("exit %d:\n%s", code, stderr)
	}
	if kept, err := os.ReadFile(out); err != nil || string(kept) != "an earlier run" {
		t.Errorf("the earlier run is now %q, %v", kept, err)
	}
}

// Two engines with one -out: one makes the file and the other is refused,
// whether the first one is still at work or done. The file is whole.
func TestTwoEnginesWithOneName(t *testing.T) {
	ask, _, _ := tinyAsk(t)
	out := filepath.Join(t.TempDir(), "run.json")
	args := []string{"-model", tiny + "model.safetensors", "-sizes", "tiny", "-ask", ask, "-out", out}
	var said [2]strings.Builder
	var commands [2]*exec.Cmd
	for i := range commands {
		commands[i] = exec.Command(tool, args...)
		commands[i].Stderr = &said[i]
		if err := commands[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	var codes []int
	for i, command := range commands {
		_ = command.Wait() // the code says it
		codes = append(codes, command.ProcessState.ExitCode())
		if codes[i] == 2 && !strings.Contains(said[i].String(), "exists already") {
			t.Errorf("the refused one says:\n%s", said[i].String())
		}
	}
	if slices.Sort(codes); !slices.Equal(codes, []int{0, 2}) {
		t.Fatalf("exit codes %v, want one 0 and one 2:\n%s%s", codes, said[0].String(), said[1].String())
	}
	var run report.Run
	readJSON(t, out, &run)
	if len(run.Answers) != 6 {
		t.Errorf("%d answers", len(run.Answers))
	}
}

// brokenModel is the tiny model with the largest bfloat16 in every weight of the
// last normalize: it loads, and the first scores are not finite. Sizes names the
// one file the engine takes, so the sizes given with it name this one.
func brokenModel(t *testing.T) (string, engine.Sizes) {
	t.Helper()
	file, err := os.ReadFile(tiny + "model.safetensors")
	if err != nil {
		t.Fatal(err)
	}
	start := 8 + int(binary.LittleEndian.Uint64(file))
	var header map[string]json.RawMessage
	var norm struct {
		Offsets [2]int `json:"data_offsets"`
	}
	if err := json.Unmarshal(file[8:start], &header); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(header["model.norm.weight"], &norm); err != nil {
		t.Fatal(err)
	}
	for at := start + norm.Offsets[0]; at < start+norm.Offsets[1]; at += 2 {
		binary.LittleEndian.PutUint16(file[at:], 0x7f7f)
	}
	s := engine.Tiny
	s.File = fmt.Sprintf("%x", sha256.Sum256(file))
	return writeFile(t, "broken.safetensors", file), s
}

// The command knows the sizes of two real files only, so this starts below it.
func TestAQuestionThatFailsLeavesNoRun(t *testing.T) {
	ask, _, _ := tinyAsk(t)
	out := filepath.Join(t.TempDir(), "run.json")
	model, sizes := brokenModel(t)
	for _, c := range []struct {
		together, blocks int
		said             []string
	}{
		{0, 0, []string{"answering question 1 of 6", "score of token"}},
		{4, 8, []string{"step 0 with 6 questions in the line", "score of token"}},
	} {
		o := options{model: model, sizeName: "tiny", sizes: sizes, ask: ask, out: out, threads: 1,
			together: c.together, blocks: c.blocks, load: func() (float64, error) { return 0, nil }}
		err := answerAsk(o, io.Discard)
		for _, said := range c.said {
			if err == nil || !strings.Contains(err.Error(), said) {
				t.Errorf("together %d: %v, want %q", c.together, err, said)
			}
		}
		if left, _ := filepath.Glob(out + "*"); len(left) != 0 {
			t.Errorf("together %d: left on disk: %v", c.together, left)
		}
	}
}

// Four threads on one processor would be recorded as four.
func TestMoreThreadsThanProcessors(t *testing.T) {
	ask, _, _ := tinyAsk(t)
	out := filepath.Join(t.TempDir(), "run.json")
	command := exec.Command(tool, "-model", tiny+"model.safetensors", "-sizes", "tiny", "-ask", ask,
		"-out", out, "-threads", "4")
	command.Env = append(command.Environ(), "GOMAXPROCS=1")
	said, err := command.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 || !strings.Contains(string(said), "-threads is 4, GOMAXPROCS is 1") {
		t.Errorf("%v:\n%s", err, said)
	}
	if left, _ := filepath.Glob(out + "*"); len(left) != 0 {
		t.Errorf("left on disk: %v", left)
	}
}
