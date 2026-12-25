package situations

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"

	"github.com/abd-ulbasit/same-tokens/internal/llama"
)

// llama.cpp can say it is ready before its log holds the settings.
func TestAServerThatLogsItsSettingsLateCounts(t *testing.T) {
	t.Parallel()
	p, pids := fakePlan(t)
	p.Command, p.Cuts = append(p.Command, "-lie", "late-log"), []int{8}
	// Three questions: each more is one more server for the kills, and three still
	// push each other out of the little memory.
	p.Questions = p.Questions[:3]
	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	for _, row := range judge.Table(got) {
		if row.Name != record.Killed && row.Code != judge.Counts {
			t.Errorf("%s: %q, %s", row.Name, row.Code, row.Refused)
		}
	}
	for i, s := range got.Servers {
		if s.LargestStep != 512 || !s.SharedMemory || s.Streams != 1 {
			t.Errorf("server %d: %+v", i+1, s)
		}
	}
}

const someSettings = "llama_context: n_ubatch = 512\n"

func logFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestALogWithoutItsLastSettingIsADoubt(t *testing.T) {
	for _, c := range []struct {
		name, log, want string
		ends            bool
	}{
		{"never there", someSettings, "not done within 100ms", false},
		{"half written", someSettings + "srv  server_run_i: model loaded", "not done within 100ms", false},
		{"the server ends", someSettings, "the server ended", true},
	} {
		done := make(chan struct{})
		r := &running{client: llama.Client{}, done: done}
		limit := 100 * time.Millisecond
		if c.ends {
			limit = time.Hour
			time.AfterFunc(50*time.Millisecond, func() { close(done) })
		}
		ctx, cancel := r.within(context.Background(), limit)
		info, err := r.settings(ctx, logFile(t, c.log))
		cancel()
		if err == nil || !strings.Contains(err.Error(), `no line "model loaded"`) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
		if info != (record.Server{}) {
			t.Errorf("%s: settings from a log that is not complete: %+v", c.name, info)
		}
	}
}

// The log is read until the line is there, and a server that has ended has
// written all it will: its log is read once more.
func TestTheSettingsAreReadOnceTheLineIsThere(t *testing.T) {
	path := logFile(t, someSettings)
	r := &running{client: llama.Client{}, done: make(chan struct{})}
	ctx, cancel := r.within(context.Background(), patience)
	defer cancel()
	time.AfterFunc(100*time.Millisecond, func() {
		file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err == nil {
			_, err = file.WriteString("llama_context: kv_unified = true\nsrv  server_run_i: model loaded\n")
			file.Close()
		}
		if err != nil {
			t.Error(err)
		}
	})
	if info, err := r.settings(ctx, path); err != nil || info.LargestStep != 512 || !info.SharedMemory {
		t.Errorf("%+v, %v", info, err)
	}
	gone, cancelGone := context.WithCancel(context.Background())
	cancelGone()
	if info, err := r.settings(gone, path); err != nil || info.LargestStep != 512 {
		t.Errorf("a complete log after the wait is over: %+v, %v", info, err)
	}
}

// Waiting for the line is part of starting: one StartLimit covers both. The
// server here takes most of it to be ready and then never logs the line, so a
// second limit of its own for the log would show.
func TestWaitingForTheLineHasTheLimitForStarting(t *testing.T) {
	p, _ := fakePlan(t)
	// sleep is the slow start itself. The fake's log goes nowhere.
	command, pids := script(t, "sleep 5\nexec '"+fakeserver+`' "$@" 2>/dev/null`, p.Command[3:]...)
	p.Command, p.StartLimit, p.Logs = command, 8*time.Second, t.TempDir()
	// So that a wait without any limit fails here instead of hanging.
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()

	began := time.Now()
	r := p.start(ctx, 1024, 512, "log")
	took := time.Since(began)
	if err := r.stop(); err != nil {
		t.Error(err)
	}
	noneLeft(t, pids)
	if r.failed != nil || r.doubt == nil || !strings.Contains(r.doubt.Error(), `no line "model loaded"`) ||
		!strings.Contains(r.doubt.Error(), "not done within 8s") {
		t.Errorf("failed %v, doubt %v", r.failed, r.doubt)
	}
	// One limit ends after 8 s, a second one not before 13 s. The room between
	// is for a busy machine.
	if took >= 12*time.Second {
		t.Errorf("starting took %v with a limit of 8s", took)
	}
	if want := (record.Server{Start: r.info.Start, Memory: 1024, Limit: 512}); r.info != want || r.info.Start == "" {
		t.Errorf("settings %+v", r.info)
	}
}
