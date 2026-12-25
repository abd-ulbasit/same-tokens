package vllm

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func readFile(t testing.TB, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func steps(t testing.TB, log string) record.Steps {
	t.Helper()
	got, err := Steps(strings.NewReader(log))
	if err != nil {
		t.Fatal(err)
	}
	return *got
}

// The sums of the lines, worked out apart from the code under test (awk).
var real20 = record.Steps{Lines: 20, Reads: 3, Context: 264, Next: 17}

// Each log is of the server whose counters say: iterations 20 and 168, tokens
// written 20 = 3 + 17 and 1024 = 11 + 1013, the second with 3 push-outs.
func TestStepsOfARealLog(t *testing.T) {
	for name, want := range map[string]record.Steps{
		"server.log":  real20,
		"steps29.log": {Lines: 168, Reads: 11, Context: 420, Next: 1013},
	} {
		if got := steps(t, readFile(t, name)); got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
}

// add counts one step line by the words around its numbers, not as Steps does.
func add(s record.Steps, line string) record.Steps {
	words := strings.Fields(line)
	number := func(before, after string) int64 {
		for i := 1; i+1 < len(words); i++ {
			if words[i] == before && strings.TrimSuffix(words[i+1], ",") == after {
				n, _ := strconv.ParseInt(words[i-1], 10, 64)
				return n
			}
		}
		panic("no " + before + " " + after + " in " + line)
	}
	s.Lines++
	s.Reads += number("context", "requests")
	s.Context += number("context", "tokens")
	s.Next += number("generation", "tokens")
	return s
}

// A log that is being written can end anywhere. Then there are fewer lines, and
// never a smaller number in one.
func TestStepsOfALogCutAtEveryByte(t *testing.T) {
	log := readFile(t, "server.log")
	var whole record.Steps // of the lines that have ended
	start := 0
	for cut := 0; cut <= len(log); cut++ {
		if cut > 0 && log[cut-1] == '\n' {
			if line := log[start : cut-1]; strings.Contains(line, "Iteration(") {
				whole = add(whole, line)
			}
			start = cut
		}
		if got := steps(t, log[:cut]); got != whole {
			t.Fatalf("cut at byte %d: %+v, want %+v", cut, got, whole)
		}
	}
	if whole != real20 {
		t.Fatalf("the walk ended at %+v", whole)
	}
}

// stepLines are the lines of the real log that are about steps, each with its end.
func stepLines(t *testing.T) []string {
	var lines []string
	for line := range strings.Lines(readFile(t, "steps29.log")) {
		if strings.Contains(line, "Iteration(") {
			lines = append(lines, line)
		}
	}
	return lines
}

// Handmade: no server writes these. No line of a step is passed over: what is not the line that was expected is
// counted as odd.
func TestHandmadeStepsThatAreOdd(t *testing.T) {
	all := stepLines(t)
	// The first line: 1 read, 19 context tokens. The second: 7, 54 and 1 next one.
	changed := func(old, new string) string {
		line := strings.Replace(all[1], old, new, 1)
		if line == all[1] {
			t.Fatalf("%q is not in %q", old, all[1])
		}
		return all[0] + line + all[2]
	}
	two := record.Steps{Lines: 3, Odd: 1, Reads: 1, Context: 19, Next: 8} // the second not added
	for name, c := range map[string]struct {
		log  string
		want record.Steps
	}{
		"dummy":                 {changed(", CPU", " (dummy), CPU"), two},
		"with the time it took": {changed(", CPU", ", iteration elapsed time: 1.50 ms, CPU"), two},
		"with pictures":         {changed("%\n", "%, encoder inputs: 1, encoder output embeddings: 2\n"), two},
		"another engine":        {changed("Engine 000", "Engine 001"), two},
		"another process":       {changed("(APIServer", "(EngineCore"), two},
		"another level":         {changed(" INFO ", " WARNING "), two},
		"written into":          {changed("(APIServer", "Loading (APIServer"), two},
		"a space behind":        {changed("%\n", "% \n"), two},
		"a number too long":     {changed("54 context tokens", "9999999999999 context tokens"), two},
		"a negative number":     {changed("54 context tokens", "-54 context tokens"), two},
		"two lines in one": {all[0] + strings.TrimSuffix(all[1], "\n") + all[2],
			record.Steps{Lines: 2, Odd: 1, Reads: 1, Context: 19}},
		"one missing": {all[0] + all[2], record.Steps{Lines: 2, Odd: 1, Reads: 1, Context: 19, Next: 8}},
		"one twice":   {all[0] + all[0], record.Steps{Lines: 2, Odd: 1, Reads: 2, Context: 38}},
		"not from 0":  {all[1], record.Steps{Lines: 1, Odd: 1, Reads: 7, Context: 54, Next: 1}},
	} {
		if got := steps(t, c.log); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestStepsOfALogThatCannotBeRead(t *testing.T) {
	broken := errors.New("broken")
	got, err := Steps(iotest.ErrReader(broken))
	if got != nil || !errors.Is(err, broken) || !strings.Contains(err.Error(), "line 1") {
		t.Errorf("%v, %v", got, err)
	}
}

// Whatever a log holds, every line with a step in it is counted, and the sums do
// not depend on where a last line without its end stops.
func FuzzSteps(f *testing.F) {
	log := readFile(f, "server.log")
	f.Add(log[len(log)-700:], "Iteration(")
	f.Add("Iteration(0): 1 context requests\n", "")
	f.Fuzz(func(t *testing.T, log, tail string) {
		got := steps(t, log)
		lines := 0
		for line := range strings.Lines(log) {
			if strings.HasSuffix(line, "\n") && strings.Contains(line, "Iteration(") {
				lines++
			}
		}
		if got.Lines != int64(lines) || got.Odd > got.Lines || min(got.Odd, got.Reads, got.Context, got.Next) < 0 {
			t.Errorf("%q: %+v, %d lines", log, got, lines)
		}
		if strings.HasSuffix(log, "\n") && !strings.Contains(tail, "\n") && steps(t, log+tail) != got {
			t.Errorf("%q: a line without its end changed the sums", tail)
		}
	})
}
