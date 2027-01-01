package situations

// The same situations for our engine, played by the fake: the record it gives,
// held against the judge and written, and the servers it was made on.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/own"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// quickEngine is the test binary as the fake of our engine, with no pause before
// a last token: it would be waited for twice after every start. A test that
// needs its kills to land in an answer gives -hold-after and -hold-length. It
// writes its arguments and what it is asked to its log.
const quickEngine = "quick-engine"

func serveQuickEngine(args []string) error {
	var o fake.EngineOptions
	flags := flag.NewFlagSet(quickEngine, flag.ContinueOnError)
	flags.StringVar(&o.State, "state", "", "")
	flags.StringVar(&o.Lie, "lie", "none", "")
	flags.IntVar(&o.Together, "together", 8, "")
	flags.IntVar(&o.Blocks, "blocks", 0, "")
	flags.BoolVar(&o.BreakRule1, "break-rule-1", false, "")
	flags.Int("threads", 1, "")
	port := flags.Int("port", 0, "")
	holdAfter := flags.Int("hold-after", -1, "starts before the first engine that is killed")
	holdLength := flags.Int("hold-length", 0, "the length of an answer that will be killed")
	slow := flags.Duration("slow-first", 0, "how long the first request of the first start waits")
	var meeting fake.Meeting
	flags.Var(&meeting, "meet", "which questions wait for each other")
	if err := flags.Parse(args); err != nil {
		return err
	}
	engine, err := fake.NewEngine(o)
	if err != nil {
		return err
	}
	start, err := countedStart(filepath.Join(o.State, "quick-starts"))
	if err != nil {
		return err
	}
	engine = meeting.Hold(start, engine)
	holds := *holdAfter >= 0 && start > *holdAfter
	fmt.Fprintf(os.Stderr, "arguments %q\n", args)
	var once sync.Once
	logged := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		var q wire.Question
		if json.Unmarshal(body, &q) == nil && len(q.Tokens) > 0 {
			fmt.Fprintf(os.Stderr, "asked %d\n", q.Tokens[0])
			if start == 1 {
				once.Do(func() { time.Sleep(*slow) })
			}
			// Only a first half asks for the whole length on these engines.
			if holds && q.Length == *holdLength {
				w = &allButLast{ResponseWriter: w, left: q.Length, gone: r.Context().Done()}
			}
		} else {
			fmt.Fprintf(os.Stderr, "state %d\n", time.Now().UnixNano())
		}
		engine.ServeHTTP(w, r)
	})
	return http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", *port), logged)
}

// countedStart says which start of a server with this state this one is, from 1.
func countedStart(path string) (int, error) {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	if _, err := file.WriteString("."); err != nil {
		return 0, err
	}
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	return int(info.Size()), nil
}

// allButLast sends every line of an answer but the last, and then waits for the
// reader to go. So the answer cannot have ended when the kill arrives, however
// long that takes.
type allButLast struct {
	http.ResponseWriter
	left int // lines until the last one
	gone <-chan struct{}
}

func (w *allButLast) Write(line []byte) (int, error) {
	if w.left -= bytes.Count(line, []byte("\n")); w.left <= 0 {
		<-w.gone
		return 0, errors.New("the reader is gone, the last line was never sent")
	}
	return w.ResponseWriter.Write(line)
}

func (w *allButLast) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// enginePlanOf is a plan for a command that serves a fake of our engine. No two
// of the questions begin alike, and the memory of 6 blocks is too little for all
// of them at once.
func enginePlanOf(t *testing.T, command []string) Plan {
	t.Helper()
	return Plan{
		Kind:      own.Kind,
		Command:   command,
		Questions: [][]int{{11}, {21, 22}, {31, 32, 33}},
		Length:    32, AtOnce: 4, Cuts: []int{8, 16}, Memory: 64, LowMemory: 6,
		StartLimit: time.Minute, AnswerLimit: time.Minute, Logs: filepath.Join(t.TempDir(), "logs"),
	}
}

func engineArgs(t *testing.T, more []string) []string {
	return append([]string{"-state", t.TempDir(), "-together", "8", "-blocks", "{memory}"}, more...)
}

// quickPlan is a plan for that engine.
func quickPlan(t *testing.T, more ...string) (p Plan, pids string) {
	t.Helper()
	command, pids := script(t, asServer+"="+quickEngine+" exec '"+os.Args[0]+`' "$@"`, engineArgs(t, more)...)
	return enginePlanOf(t, command), pids
}

func engineRun(t *testing.T, p Plan, pids string) record.Record {
	t.Helper()
	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	return got
}

// refusals is the code of each row that does not count.
func refusals(rows []judge.Row) map[string]judge.Code {
	codes := map[string]judge.Code{}
	for i, row := range rows {
		if row.Code != judge.Counts {
			codes[strings.Join([]string{row.Name, string(rune('a' + i))}, " ")] = row.Code
		}
	}
	return codes
}

func TestTheHonestEngineGivesARecordThatTheJudgeCounts(t *testing.T) {
	t.Parallel()
	// 7 engines before the kills: alone, again, together twice, little memory and
	// the two cuts. Answers have 32 tokens.
	// Three questions meet on the third to the fifth: together and little memory.
	p, pids := quickPlan(t, "-hold-after", "7", "-hold-length", "32",
		"-meet", fake.Meeting{First: 3, Last: 5, Size: 3}.String())
	got := engineRun(t, p, pids)
	rows := judge.Table(got)
	// Again, together twice, little memory, and two cuts each finished and killed.
	if len(rows) != 8 || len(refusals(rows)) != 0 {
		t.Fatalf("%d rows: %+v", len(rows), rows)
	}
	if got.Speaks != "engine" || !slices.Equal(got.Unsaid, own.Kind.Unsaid) {
		t.Errorf("speaks %q, unsaid %q", got.Speaks, got.Unsaid)
	}
	alone := got.Runs[0].Answers
	freshStarts(t, got)
	if err := record.Write(io.Discard, got); err != nil {
		t.Error(err)
	}
	for _, run := range got.Runs {
		for _, a := range run.Answers {
			// The fake's scores depend on the tokens before them alone, so a new
			// request for the rest gives those of the same positions.
			if a.Start != run.Before.Start || !slices.Equal(a.Scores, alone[a.Question-1].Scores[run.Cut:]) {
				t.Errorf("%s, cut %d, question %d: mark %q and scores %v", run.Situation, run.Cut, a.Question, a.Start, a.Scores)
			}
		}
	}
	for _, k := range got.Kills {
		whole := alone[k.Question-1].Scores
		if k.Marked != k.Start || !slices.Equal(k.Scores, whole[:len(k.Received)]) ||
			k.Rest.Start != k.Before.Start || !slices.Equal(k.Rest.Scores, whole[k.Cut:]) {
			t.Errorf("kill of question %d at cut %d: %+v", k.Question, k.Cut, k)
		}
	}
}

// freshStarts wants a server for each run, and in the kills the engine that
// answered a second half to be the next one killed.
func freshStarts(t *testing.T, r record.Record) {
	t.Helper()
	runs, servers := startsOf(r)
	seen := map[string]bool{}
	for _, mark := range runs {
		seen[mark] = true
	}
	if len(runs) != 7 || len(seen) != 7 || servers != 7+2*3+1 {
		t.Errorf("runs on %q, %d servers", runs, servers)
	}
	for i := 1; i < len(r.Kills); i++ {
		if r.Kills[i].Start != r.Kills[i-1].Before.Start {
			t.Errorf("kill %d is of %q, the second half before it was answered by %q",
				i+1, r.Kills[i].Start, r.Kills[i-1].Before.Start)
		}
	}
}

// startsOf says, by their start marks, which server made each run, and how many
// servers there were.
func startsOf(r record.Record) (runs []string, servers int) {
	for _, run := range r.Runs {
		runs = append(runs, run.Before.Start)
	}
	return runs, len(r.Servers)
}

// A kind that keeps nothing runs as it did: alone; again and both together on a
// second server; little memory; every cut on one more; then the kills.
func TestAKindThatIsNotFreshStartsItsServersAsBefore(t *testing.T) {
	t.Parallel()
	old, pids := fakePlan(t)
	old.Cuts = []int{8, 16, 24}
	got, err := Run(context.Background(), old)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	runs, servers := startsOf(got)
	if want := []string{"1", "2", "2", "2", "3", "4", "4", "4"}; !slices.Equal(runs, want) || servers != 4+3*6+1 {
		t.Errorf("runs on %q, %d servers", runs, servers)
	}
}

// small cuts a plan down for a test of one lie: there are many starts. The codes
// asked for are those of runs, so it does not matter that a kill can come too
// late for an engine that does not pause.
func small(p *Plan) { p.Questions, p.AtOnce, p.Cuts = p.Questions[:2], 2, []int{8} }

// The lies that the judge of this change can see. Each is refused with the code
// the design names, or, where the client itself refuses the line, as stopped.
func TestLiesOfTheEngineAreRefused(t *testing.T) {
	t.Parallel()
	for lie, code := range map[string]judge.Code{
		"keeps-secretly":  judge.Cached,
		"works-twice":     judge.Uncounted,
		"asked-too-often": judge.OtherTraffic,
		"other-mark":      judge.Stopped,
		"no-scores":       judge.Stopped,
	} {
		t.Run(lie, func(t *testing.T) {
			t.Parallel()
			p, pids := quickPlan(t, "-lie", lie)
			small(&p)
			rows := judge.Table(engineRun(t, p, pids))
			found := false
			for _, got := range refusals(rows) {
				found = found || got == code
			}
			if !found {
				t.Errorf("no row refused with %q: %+v", code, rows)
			}
		})
	}
}

func TestTheFastPathIsSaidByEveryServer(t *testing.T) {
	t.Parallel()
	p, pids := quickPlan(t, "-break-rule-1")
	small(&p)
	got := engineRun(t, p, pids)
	for _, server := range got.Servers {
		if server.Broken != "rule 1" {
			t.Errorf("server %s: broken %q", server.Start, server.Broken)
		}
	}
}

// saysOnly is a server that gives tokens and nothing else.
type saysOnly struct{ client.Client }

func (saysOnly) Ask(context.Context, []int, int) (client.Event, error) {
	return client.Event{Tokens: []int{1, 2}, Final: true}, nil
}

// A mark or a score that did not come is not made up from what else is known.
func TestWhatAnAnswerDoesNotCarryStaysEmpty(t *testing.T) {
	r := &running{client: saysOnly{}, info: record.Server{Start: "known"}, done: make(chan struct{})}
	a, err := r.askOne(context.Background(), question{number: 1, send: []int{3}, length: 2}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if want := (record.Answer{Question: 1, Sent: []int{3}, Tokens: []int{1, 2}}); !reflect.DeepEqual(a, want) {
		t.Errorf("answer %+v", a)
	}
	k := record.Kill{Start: "known"}
	heard(&k, client.Event{Tokens: []int{1}, Count: 1})
	if k.Marked != "" || k.Scores != nil {
		t.Errorf("mark %q, scores %v", k.Marked, k.Scores)
	}
}

func TestTheHeadListsTheFilesGivenBesides(t *testing.T) {
	folder := t.TempDir()
	extra := filepath.Join(folder, "extra.bin")
	if err := os.WriteFile(extra, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, _ := fakePlan(t)
	p.Also = []string{extra}
	head, err := newHead(p)
	if err != nil {
		t.Fatal(err)
	}
	// The sha256 of the one byte "x".
	want := record.File{Name: "extra.bin", SHA256: "2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881"}
	if !slices.Contains(head.Files, want) {
		t.Errorf("files %v", head.Files)
	}
	for _, bad := range []string{folder, filepath.Join(folder, "not-there")} {
		p.Also = []string{bad}
		if _, err := newHead(p); err == nil || !strings.Contains(err.Error(), bad) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}
