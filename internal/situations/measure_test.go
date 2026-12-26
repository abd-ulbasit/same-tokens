package situations

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/llama"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/server"
)

// metricsOnce answers GET /metrics well the first good times, and then with an
// error that names a folder.
func metricsOnce(good int) http.HandlerFunc {
	var calls atomic.Int32
	return func(w http.ResponseWriter, _ *http.Request) {
		if int(calls.Add(1)) > good {
			http.Error(w, "cannot read /opt/models/secret.gguf", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Process-Start-Time-Unix", "1")
		for _, name := range []string{"n_decode", "prompt_tokens", "prompt_tokens_cached", "tokens_predicted",
			"kv_preemptions", "kv_preempted_tokens", "spec_decode_num_drafts"} {
			io.WriteString(w, "llamacpp:"+name+"_total 0\n")
		}
	}
}

func TestCountersThatCannotBeReadAreWrittenDown(t *testing.T) {
	for _, c := range []struct {
		name          string
		good, answers int
	}{
		// A server that cannot be counted is not asked: a frozen one would
		// cost a whole limit more for the questions and one for the counters.
		{"before the run", 0, 0},
		{"after the run", 1, 3},
	} {
		var asked atomic.Int32
		r, _ := stub(t, func(int, <-chan struct{}) { asked.Add(1) }, metricsOnce(c.good))
		run := r.measure(context.Background(), record.Run{}, questions(3), 1, patience)
		if int(asked.Load()) != c.answers || len(run.Answers) != c.answers {
			t.Errorf("%s: %d asked, %d answers, want %d", c.name, asked.Load(), len(run.Answers), c.answers)
		}
		if !strings.Contains(run.Problem, "reading the counters") || !strings.Contains(run.Problem, "(path)") ||
			strings.Contains(run.Problem, "secret") {
			t.Errorf("%s: problem %q", c.name, run.Problem)
		}
	}
}

// The port of a killed server is still answered by somebody outside its process
// group, here by the test. Where that is said is up to the caller of onServer.
func TestAPortThatStillAnswersAfterTheKillIsSaidWhereTheCallerWants(t *testing.T) {
	p, pids := fakePlan(t)
	p.Command, pids = script(t, "exec sleep 60")
	p.StartLimit, p.Logs = 100*time.Millisecond, t.TempDir()
	s := &session{plan: p, record: record.Record{Runs: []record.Run{{}}}}
	var problem string
	var limit int
	err := s.onServer(context.Background(), 1024, 1, func(r *running) *string {
		listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(r.process.Port)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { listener.Close() })
		// The limit to start is short, and the script may not have run yet.
		waitForALine(t, pids)
		limit = r.info.Limit
		return &problem
	})
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	if !strings.Contains(problem, "still answers") || s.record.Runs[0].Problem != "" {
		t.Errorf("problem %q, the last run has %q", problem, s.record.Runs[0].Problem)
	}
	if limit != 1 || len(s.record.Servers) != 1 || s.record.Servers[0].Limit != 1 {
		t.Errorf("limit %d, servers %+v", limit, s.record.Servers)
	}
}

// waitForALine waits until the file holds a whole line.
func waitForALine(t *testing.T, path string) {
	t.Helper()
	deadline := time.After(patience)
	for {
		if text, err := os.ReadFile(path); err == nil && strings.Contains(string(text), "\n") {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("no line in %s after %v", path, patience)
		case <-time.After(10 * time.Millisecond): // between two looks
		}
	}
}

func TestAServerThatIsGoneStopsWithoutAnError(t *testing.T) {
	command, pids := script(t, "exit 3")
	process, err := server.Start(context.Background(), command, 1, 1, t.TempDir()+"/log")
	if err != nil {
		t.Fatal(err)
	}
	<-process.Done()
	if err := (&running{process: process, client: llama.Client{Port: process.Port}}).stop(); err != nil {
		t.Error(err)
	}
	noneLeft(t, pids)
}
