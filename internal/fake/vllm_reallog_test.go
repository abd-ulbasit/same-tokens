package fake

// The scheduler of the fake against the one of vLLM: the eight questions of
// internal/vllm/testdata/steps29.log, step by step. Its counts of reads and of
// running requests and its usage show who was pushed out and when, who came
// back first and when each block was taken. Steps are made by hand, so no
// clock and no network decide who is in which step.

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// afterStamp is what a line says without the process and the time.
func afterStamp(t *testing.T, line string) string {
	t.Helper()
	_, said, found := strings.Cut(line, "[loggers.py:209] ")
	if !found {
		t.Fatalf("not the line of a step: %q", line)
	}
	return said
}

// stepLines gives what each line of a log of steps says.
func stepLines(t *testing.T, log string) (said []string) {
	t.Helper()
	for line := range strings.Lines(log) {
		said = append(said, afterStamp(t, strings.TrimSuffix(line, "\n")))
	}
	return said
}

// questions9to16 are the ones the real server was asked.
func questions9to16(t *testing.T) (asked [][]int) {
	t.Helper()
	const path = "../../questions/48.json"
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Questions []struct {
			Number int
			Tokens []int
		}
	}
	if err := json.Unmarshal(text, &file); err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	for _, q := range file.Questions {
		if q.Number >= 9 && q.Number <= 16 {
			asked = append(asked, q.Tokens)
		}
	}
	if len(asked) != 8 {
		t.Fatalf("%s has %d of the questions 9 to 16", path, len(asked))
	}
	return asked
}

func TestVLLMGivesTheRealLogOfPushOuts(t *testing.T) {
	t.Parallel()
	real, err := os.ReadFile("../vllm/testdata/steps29.log")
	if err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	l := handLine(28) // 29 blocks, one of them kept back
	l.log = &log
	// The first question had its first step before the others arrived.
	for i, question := range questions9to16(t) {
		l.add(question, 128)
		if i == 0 {
			l.step()
		}
	}
	for len(l.running)+len(l.waiting) > 0 {
		l.step()
	}
	want, got := stepLines(t, string(real)), stepLines(t, log.String())
	for i := range min(len(want), len(got)) {
		if got[i] != want[i] {
			t.Fatalf("line %d differs\nvLLM: %s\nfake: %s", i+1, want[i], got[i])
		}
	}
	if len(got) != len(want) {
		t.Fatalf("vLLM wrote %d lines, the fake %d", len(want), len(got))
	}
}
