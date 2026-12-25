package situations

// A server whose log has a line for each step, as vLLM's: when its log is read,
// and what goes into the record.

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/llama"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/server"
	"github.com/abd-ulbasit/same-tokens/internal/vllm"
)

// saysCalls is a server whose counters say that it made this many steps.
type saysCalls struct {
	client.Client
	calls int64
}

func (s saysCalls) Counters(context.Context) (record.Counters, error) {
	return record.Counters{Start: "1", Calls: s.calls}, nil
}

// growing is a log that has one line more at every reading, up to most. No test
// here waits for a time to pass before a line is there.
func growing(most int64, readings *int64) client.Kind {
	return client.Kind{Name: "vllm", Steps: func(io.Reader) (*record.Steps, error) {
		*readings++
		return &record.Steps{Lines: min(*readings, most)}, nil
	}}
}

func TestTheLogIsReadUntilItHasALineForEachStep(t *testing.T) {
	for name, c := range map[string]struct {
		calls, most, lines, readings int64
	}{
		"there at once":    {1, 9, 1, 1},
		"more than needed": {0, 9, 1, 1},
		"behind":           {3, 9, 3, 3},
	} {
		var readings int64
		r := &running{client: saysCalls{calls: c.calls}, kind: growing(c.most, &readings),
			log: logFile(t, ""), done: make(chan struct{})}
		got, err := r.counters(context.Background(), patience)
		if err != nil || got.Steps == nil || got.Steps.Lines != c.lines || readings != c.readings {
			t.Errorf("%s: %+v, %d readings, %v", name, got.Steps, readings, err)
		}
	}
}

// What is there when the wait is over goes into the record, without an error:
// the judge decides, not the reader.
func TestALogThatStaysBehind(t *testing.T) {
	ended := make(chan struct{})
	close(ended)
	for name, c := range map[string]struct {
		limit time.Duration
		done  chan struct{}
		says  string // of the problem
	}{
		"the limit is over":    {50 * time.Millisecond, make(chan struct{}), "within 50ms"},
		"the server has ended": {time.Hour, ended, "the server ended"},
	} {
		var readings int64
		r := &running{client: saysCalls{calls: 1 << 40}, kind: growing(2, &readings), log: logFile(t, ""),
			done: c.done, logLate: new(bool)}
		got, err := r.counters(context.Background(), c.limit)
		if err == nil || !strings.Contains(err.Error(), c.says) ||
			got.Steps == nil || got.Steps.Lines < 1 || got.Steps.Lines > 2 {
			t.Errorf("%s: %+v, %v", name, got.Steps, err)
		}
	}
}

// A log that was waited for to the limit once is waited for only shortly after
// it: each full wait can take as long as an answer may. A reading that ends
// without its line says so, every time.
func TestALogIsWaitedForOnce(t *testing.T) {
	late, readings := new(bool), int64(0)
	r := &running{client: saysCalls{calls: 1 << 40}, kind: growing(2, &readings), log: logFile(t, ""),
		done: make(chan struct{}), logLate: late}
	if _, err := r.counters(context.Background(), 50*time.Millisecond); err == nil || !*late {
		t.Fatalf("the first reading: %v, %v", err, *late)
	}
	began := time.Now()
	got, err := r.counters(context.Background(), 20*time.Second)
	if took := time.Since(began); err == nil || !strings.Contains(err.Error(), "lines of steps") ||
		got.Steps == nil || took > 10*time.Second {
		t.Errorf("the second, after %v: %+v, %v", took, got.Steps, err)
	}
}

// The first server's log stays one line short, and the next one's is 100 ms
// late. The later line is still waited for.
func TestALaterLogIsStillWaitedFor(t *testing.T) {
	late := new(bool)
	read := func(after, limit time.Duration) (record.Counters, error) {
		from := time.Now().Add(after)
		kind := client.Kind{Name: "vllm", Steps: func(io.Reader) (*record.Steps, error) {
			if time.Now().Before(from) {
				return &record.Steps{Lines: 2}, nil
			}
			return &record.Steps{Lines: 3}, nil
		}}
		r := &running{client: saysCalls{calls: 3}, kind: kind, log: logFile(t, ""),
			done: make(chan struct{}), logLate: late}
		return r.counters(context.Background(), limit)
	}
	if got, err := read(time.Hour, 50*time.Millisecond); err == nil || got.Steps.Lines != 2 {
		t.Fatalf("the first server: %+v, %v", got.Steps, err)
	}
	if got, err := read(100*time.Millisecond, patience); err != nil || got.Steps.Lines != 3 {
		t.Errorf("the next server: %+v, %v", got.Steps, err)
	}
}

// The whole run with a log that has no lines: every row and every kill asks its
// questions and says that its log lacks lines.
func TestARunWhoseLogHasNoLines(t *testing.T) {
	// None: record refuses a file with features, see its closed.go.
	machineHas(t, "")
	p, pids := fakePlan(t)
	small(&p)
	// Long enough for an answer of the fake on a busy machine; waited out once.
	p.AnswerLimit = 15 * time.Second
	p.Kind.Steps = func(io.Reader) (*record.Steps, error) { return &record.Steps{}, nil }
	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	for _, run := range got.Runs {
		if len(run.Answers) == 0 || !strings.Contains(run.Problem, "lines of steps") {
			t.Errorf("a run: %d answers, %q", len(run.Answers), run.Problem)
		}
	}
	for _, k := range got.Kills {
		if !strings.Contains(k.Problem, "lines of steps") {
			t.Errorf("a kill: %q", k.Problem)
		}
	}
	if len(got.Runs) == 0 || len(got.Kills) == 0 {
		t.Errorf("%d runs, %d kills", len(got.Runs), len(got.Kills))
	}
}

// firstHalf makes one kill on a server whose log cannot be read at the nth time.
// The first reading is the one of starting.
func TestAFirstHalfIsWholeOrNotThere(t *testing.T) {
	broken := errors.New("the log is broken")
	for name, nth := range map[string]int64{"before the question": 2, "after the death": 3} {
		p, pids := fakePlan(t)
		var readings int64
		p.Kind.Steps = func(io.Reader) (*record.Steps, error) {
			if readings++; readings == nth {
				return nil, broken
			}
			return &record.Steps{Lines: 1 << 40}, nil
		}
		if err := os.MkdirAll(p.Logs, 0o700); err != nil {
			t.Fatal(err)
		}
		s := &session{plan: p}
		r := p.start(context.Background(), p.Memory, p.Limit, "log")
		k := record.Kill{Question: 1, Cut: 8}
		s.firstHalf(context.Background(), r, &k)
		if err := r.stop(); err != nil {
			t.Error(err)
		}
		noneLeft(t, pids)
		if k.First != nil || !strings.Contains(k.Problem, broken.Error()) || len(k.Received) < k.Cut {
			t.Errorf("%s: %+v, %q, %d arrived", name, k.First, k.Problem, len(k.Received))
		}
	}
}

func TestALogThatCannotBeRead(t *testing.T) {
	broken := errors.New("broken")
	bad := client.Kind{Steps: func(io.Reader) (*record.Steps, error) { return nil, broken }}
	r := &running{client: saysCalls{}, kind: bad, log: logFile(t, ""), done: make(chan struct{})}
	if got, err := r.counters(context.Background(), patience); !errors.Is(err, broken) || got != (record.Counters{}) {
		t.Errorf("%+v, %v", got, err)
	}
	r.kind, r.log = growing(1, new(int64)), t.TempDir()+"/not-there"
	if got, err := r.counters(context.Background(), patience); err == nil || got != (record.Counters{}) {
		t.Errorf("no log: %+v, %v", got, err)
	}
}

func TestAKindWithoutSuchALogHasNoSteps(t *testing.T) {
	r := &running{client: saysCalls{calls: 5}, done: make(chan struct{})}
	got, err := r.counters(context.Background(), patience)
	if err != nil || got.Steps != nil {
		t.Errorf("%+v, %v", got, err)
	}
}

// Handmade log: the server is ready, its log has the line that ends the start
// and no setting. There is nothing to wait for, and the judge gets what is there.
func TestAReadyVLLMWhoseLogLacksASetting(t *testing.T) {
	r := &running{client: vllm.Client{}, kind: vllm.Kind, done: make(chan struct{})}
	ctx, cancel := r.within(context.Background(), time.Hour)
	defer cancel()
	log := logFile(t, "INFO:     Application startup complete.\n")
	if info, err := r.settings(ctx, log); err != nil || info != (record.Server{}) || ctx.Err() != nil {
		t.Errorf("%+v, %v", info, err)
	}
}

func TestSettingsThatStayIncompleteOfAKindWithAName(t *testing.T) {
	var readings int64
	r := &running{client: llama.Client{}, kind: growing(1, &readings), done: make(chan struct{})}
	ctx, cancel := r.within(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := r.settings(ctx, logFile(t, ""))
	if err == nil || strings.Contains(err.Error(), "model loaded") ||
		!strings.Contains(err.Error(), "no line that ends its start") {
		t.Errorf("%v", err)
	}
}

// numbered is llama.cpp with a log of steps that is a count of its readings, so
// that a record shows when each was made. atStream is the count when a question
// of a kill is sent.
type numbered struct {
	llama.Client
	readings, atStream *atomic.Int64
}

func (n numbered) Stream(ctx context.Context, send []int, length int, each func(client.Event)) error {
	n.atStream.Store(n.readings.Load())
	return n.Client.Stream(ctx, send, length, each)
}

// The log of a server that is killed is read before its question is sent and
// after its death.
func TestTheLogOfAKilledServer(t *testing.T) {
	// None: record refuses a file with features, see its closed.go.
	machineHas(t, "")
	p, pids := fakePlan(t)
	small(&p)
	var readings, atStream atomic.Int64
	atStream.Store(-1) // no question of a stream since the last kill
	p.Kind.Steps = func(io.Reader) (*record.Steps, error) {
		return &record.Steps{Lines: 1 << 40, Reads: readings.Add(1)}, nil
	}
	p.Kind.New = func(port int) client.Client { return numbered{llama.Client{Port: port}, &readings, &atStream} }
	var sent, killed []int64
	honest := killServer
	killServer = func(process *server.Process) (server.End, error) {
		sent, killed = append(sent, atStream.Swap(-1)), append(killed, readings.Load())
		return honest(process)
	}
	t.Cleanup(func() { killServer = honest })
	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	// Only the killed servers: the others are stopped with no question of a
	// stream before.
	var during, after []int64
	for i, at := range sent {
		if at >= 0 {
			during, after = append(during, at), append(after, killed[i])
		}
	}
	if len(got.Kills) != 2 || len(during) != 2 {
		t.Fatalf("%d kills, %d with a question", len(got.Kills), len(during))
	}
	for i, k := range got.Kills {
		if k.First == nil || k.First.Before.Reads != during[i] || k.First.After.Reads != after[i]+1 {
			t.Errorf("kill %d: %+v; the question went after %d readings, the kill after %d", i+1, k.First, during[i], after[i])
		}
	}
}

// Which of the five the processor has, in one order, whatever else it has.
func TestFeatures(t *testing.T) {
	for info, want := range map[string]string{
		"processor\t: 0\nflags\t\t: fpu amx_tile avx512f avx2 avx512_bf16x amx_bf16\n": "avx2 avx512f amx_tile amx_bf16",
		"flags\t\t: avx512_bf16 avx2\n":          "avx2 avx512_bf16",
		"processor\t: 0\nFeatures\t: fp asimd\n": "",
	} {
		if got, err := features(info); err != nil || got != want {
			t.Errorf("%q: %q, %v; want %q", info, got, err, want)
		}
	}
	if _, err := features("processor\t: 0\n"); err == nil {
		t.Error("no error without a line of them")
	}
}

// machineHas plays the processor's features, so that no test depends on the
// processor it runs on.
func machineHas(t *testing.T, features string) {
	t.Helper()
	honest := processorFeatures
	processorFeatures = func() (string, error) { return features, nil }
	t.Cleanup(func() { processorFeatures = honest })
}

// Only a kind with such a log gets them, and only Linux says them: the machine
// is played.
func TestTheFeaturesInTheHead(t *testing.T) {
	machineHas(t, "avx2 amx_tile")
	p, _ := fakePlan(t)
	head, err := newHead(p)
	if err != nil || head.Features != "" {
		t.Errorf("llama.cpp: %q, %v", head.Features, err)
	}
	p.Kind = growing(1, new(int64))
	head, err = newHead(p)
	if err != nil || head.Features != "avx2 amx_tile" {
		t.Errorf("%q, %v", head.Features, err)
	}
	broken := errors.New("no file")
	processorFeatures = func() (string, error) { return "", broken }
	if _, err := newHead(p); !errors.Is(err, broken) {
		t.Errorf("%v", err)
	}
}
