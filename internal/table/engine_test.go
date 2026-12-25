package table

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// toEngine makes a made-up file of our engine out of small: the same runs and
// kills, with the counts, marks and fingerprints that the judge asks of it, and
// without the numbers that it does not say. Every number is made up.
func toEngine(r record.Record) record.Record {
	r.Speaks = "engine"
	r.Unsaid = []string{"Cached", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"}
	r.Processor, r.Command = "a made-up processor", []string{"made-up-engine", "-serve", "127.0.0.1:{port}"}
	for i := range r.Servers {
		s := &r.Servers[i]
		s.Build, s.LargestStep, s.SharedMemory, s.Streams = "program=0000 system=made/up", 0, false, 0
		s.Info = s.Build
	}
	for i := range r.Runs {
		run := &r.Runs[i]
		counts(&run.Before, &run.After, run.Answers)
		for j := range run.Answers {
			sign(&run.Answers[j], run.Before.Start)
		}
		if run.Situation == record.Together {
			run.After.Calls = run.Before.Calls + 4
		}
		if run.Situation == record.LowMemory {
			run.After.Pushed, run.After.Lost = 1, 0
			run.After.Counted.Rows += 9
		}
	}
	for i := range r.Kills {
		k := &r.Kills[i]
		rest := []record.Answer{k.Rest}
		counts(&k.Before, &k.After, rest)
		sign(&k.Rest, k.Before.Start)
		k.Scores, k.Marked = marks(k.Rest.Question, len(k.Received)), k.Start
	}
	return r
}

func counts(before, after *record.Counters, answers []record.Answer) {
	before.Counted, after.Counted = &record.Counted{}, &record.Counted{Asked: int64(len(answers))}
	for _, a := range answers {
		after.Counted.Rows += int64(len(a.Sent) + len(a.Tokens) - 1)
	}
}

// marks are the fingerprints of the first n new tokens of a whole answer.
func marks(question, n int) []string {
	var all []string
	for i := range n {
		all = append(all, string("abcd"[i])+strings.Repeat("0", 14)+string("123"[question-1]))
	}
	return all
}

func sign(a *record.Answer, start string) {
	whole := marks(a.Question, 4)
	a.Scores, a.Start = whole[4-len(a.Tokens):], start
}

// mixedEngine differs in made-up places, so that the two counts, and the two
// places, are never the same in a row that has both.
func mixedEngine() record.Record {
	r := toEngine(small(1))
	other := "ffffffffffffffff"
	r.Runs[2].Answers[0].Scores[0] = other
	r.Runs[2].Answers[1].Scores[2] = other
	r.Runs[3].Answers[0].Tokens = []int{10, 11, 99, 13}
	r.Runs[3].Answers[0].Scores[1] = other
	r.Runs[3].Answers[0].Scores[2] = other
	r.Runs[5].Answers[2].Scores[0] = other
	r.Kills[4].Counts = []int{1, 2, 4}
	return r
}

func disagreeing() record.Record {
	r := toEngine(small(1))
	r.Servers[1].Broken = "rule 1"
	r.Servers[1].Info += " broken=1"
	return r
}

func TestSavedEngineTables(t *testing.T) {
	for _, c := range []struct {
		file   string
		record record.Record
	}{{"engine", mixedEngine()}, {"engine-two-paths", disagreeing()}} {
		saved(t, c.file, printed(t, c.record.Head, judge.Table(c.record), nil))
	}
}

// An engine that never said what it is has no path to name, and does not add one
// beside those that did.
func TestThePathIsNamedByEnginesThatSaidWhatTheyAre(t *testing.T) {
	dead := record.Server{Memory: 256}
	safe, fast := record.Server{Build: "b"}, record.Server{Build: "b", Broken: "rule 1"}
	const isSafe, isFast = "safe: no server says that it breaks a rule", "fast: the servers break rule 1 on purpose"
	for _, c := range []struct {
		servers []record.Server
		want    string
	}{
		{nil, "not recorded"},
		{[]record.Server{dead, dead}, "not recorded"},
		{[]record.Server{safe, dead}, isSafe},
		{[]record.Server{dead, fast}, isFast},
		{[]record.Server{safe, fast}, "not one value: " + isSafe + " | " + isFast},
	} {
		if got := pathLine(c.servers); got != c.want {
			t.Errorf("%+v: %q, want %q", c.servers, got, c.want)
		}
	}
}

func saved(t *testing.T, file, got string) {
	t.Helper()
	path := filepath.Join("testdata", file+".txt")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s: got\n%s\nwant\n%s", path, got, want)
	}
}

// line is the row of the table that begins with name, cut into its columns.
func line(t *testing.T, table, name string) []string {
	t.Helper()
	for _, l := range strings.Split(table, "\n") {
		if rest, found := strings.CutPrefix(l, name+" "); found {
			return regexp.MustCompile(`  +`).Split(strings.TrimSpace(rest), -1)
		}
	}
	t.Fatalf("no row %q in:\n%s", name, table)
	return nil
}

func engineHead() record.Head { return toEngine(small(1)).Head }

func TestEngineColumns(t *testing.T) {
	row := judge.Row{Name: record.Together, Run: 1, Asked: 48, Changed: 2, First: 3, Last: 4,
		Compared: 100, OtherScores: 5, ScoresFirst: 1, ScoresLast: 2, PerStep: 6.78}
	got := printed(t, engineHead(), []judge.Row{row}, nil)
	title := strings.Join(line(t, got, "3 questions, 4 tokens each"), "|")
	if title != "changed|changed at|scores changed|at|tokens per step|pushed out" {
		t.Errorf("columns %q", title)
	}
	cells := line(t, got, "together, run 1")
	want := []string{"2 of 48", "3 to 4", "5 of 48", "1 to 2", "6.7", "0"}
	if strings.Join(cells, "|") != strings.Join(want, "|") {
		t.Errorf("cells %q, want %q", cells, want)
	}
}

// A row in which nothing was compared must not look like one that found nothing.
func TestNothingCompared(t *testing.T) {
	for _, c := range []struct {
		row  judge.Row
		want string
	}{
		{judge.Row{Asked: 48}, "not compared|-|not compared|-|-|0"},
		{judge.Row{Compared: 9}, "not compared|-|not compared|-|-|0"},
		{judge.Row{Asked: 48, Changed: 2, First: 3, Last: 3}, "2 of 48|3|not compared|-|-|0"},
		{judge.Row{Asked: 48, Compared: 9}, "0 of 48|-|0 of 48|-|-|0"},
	} {
		c.row.Name = record.LowMemory
		got := printed(t, engineHead(), []judge.Row{c.row}, nil)
		if cells := strings.Join(line(t, got, record.LowMemory), "|"); cells != c.want {
			t.Errorf("%+v: %q, want %q", c.row, cells, c.want)
		}
	}
}

func TestRefusedEngineRowShowsNoCount(t *testing.T) {
	odd := judge.Row{Name: record.Killed, Asked: 48, Changed: 7771, First: 7772, Last: 7773, Compared: 7774,
		OtherScores: 7775, ScoresFirst: 7776, ScoresLast: 7777, PerStep: 7778, Pushed: 7779}
	for _, c := range []struct {
		code  judge.Code
		words string
	}{{judge.Stopped, "it stopped"}, {judge.Stopped, ""}, {judge.Counts, "it stopped"}} {
		odd.Code, odd.Refused = c.code, c.words
		got := printed(t, engineHead(), []judge.Row{odd}, nil)
		if !strings.Contains(got, "REFUSED") || strings.Contains(got, "777") || strings.Contains(got, "of 48") ||
			strings.Contains(got, "Killed rows") {
			t.Errorf("code %q, words %q: a refused row shows a result:\n%s", c.code, c.words, got)
		}
	}
}

func TestPathLine(t *testing.T) {
	for _, c := range []struct {
		broken []string
		want   string
	}{
		{[]string{"", ""}, "Path: safe: no server says that it breaks a rule"},
		{[]string{"rule 1", "rule 1"}, "Path: fast: the servers break rule 1 on purpose"},
		{[]string{"rule 4"}, "Path: the servers break rule 4 on purpose"},
		{[]string{"", "rule 1"}, "Path: not one value: safe: no server says that it breaks a rule | fast: the servers break rule 1 on purpose"},
		{nil, "Path: not recorded"},
	} {
		h := engineHead()
		h.Servers = nil
		for _, broken := range c.broken {
			h.Servers = append(h.Servers, record.Server{Build: "b", Broken: broken})
		}
		got := printed(t, h, nil, nil)
		if !strings.Contains(got, "\n"+c.want+"\nCompared: a fingerprint of all scores for every new token.\n") {
			t.Errorf("%q: no %q in:\n%s", c.broken, c.want, got)
		}
		if strings.Contains(got, "Largest step") || strings.Contains(got, "requests per step") {
			t.Errorf("words of llama.cpp under our engine:\n%s", got)
		}
	}
}

func TestEngineNotes(t *testing.T) {
	got := printed(t, engineHead(), nil, nil)
	const want = `
changed at, at: the earliest and the latest position at which an answer first differs, in tokens, then in scores.
tokens per step: tokens written per step, a lower bound: a step may only read.
This table is about what happened in these situations, for this model, on this type of processor.
`
	if !strings.HasSuffix(got, want) {
		t.Errorf("got\n%s", got)
	}
}

func TestEngineWriterErrors(t *testing.T) {
	r := mixedEngine()
	full := len(printed(t, r.Head, judge.Table(r), nil))
	broken := errors.New("broken")
	for n := range full {
		if err := Print(&failing{n, broken}, r.Head, judge.Table(r), nil); !errors.Is(err, broken) {
			t.Fatalf("after %d of %d bytes: got %v", n, full, err)
		}
		if err := Print(&failing{n, nil}, r.Head, judge.Table(r), nil); !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("short after %d of %d bytes: got %v", n, full, err)
		}
	}
}
