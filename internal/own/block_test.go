package own

// The size of a block of the engine, 16 tokens. The design's rules for our
// engine lean on it, and no results file can say it, so it is pinned here
// against the engine program itself.

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/server"
)

// built is the engine program, made once for the test.
func built(t *testing.T) string {
	t.Helper()
	program := filepath.Join(t.TempDir(), "engine")
	said, err := exec.Command("go", "build", "-o", program, "../../cmd/engine").CombinedOutput()
	if err != nil {
		t.Fatalf("building the engine: %v: %s", err, said)
	}
	return program
}

// start starts the engine with the tiny model and waits until it is ready.
func start(ctx context.Context, t *testing.T, program string) Client {
	t.Helper()
	command := []string{program, "-serve", "127.0.0.1:{port}", "-model", model, "-sizes", "tiny",
		"-together", "4", "-blocks", "{memory}"}
	process, err := server.Start(ctx, command, 8, 0, filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := process.Kill(); err != nil {
			t.Error(err)
		}
	})
	c := Client{Port: process.Port}
	again := time.NewTicker(10 * time.Millisecond)
	defer again.Stop()
	for c.Ready(ctx) != nil {
		select {
		case <-process.Done():
			t.Fatal("the engine ended before it was ready")
		case <-ctx.Done():
			t.Fatal("the engine was not ready in time")
		case <-again.C:
		}
	}
	return c
}

// A second question that begins like the first finds the whole blocks of those
// first tokens: its rows for them are not calculated. 16 the same are one block,
// 15 are none.
func TestABlockHas16Tokens(t *testing.T) {
	program := built(t)
	// Only matters when something is wrong.
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	for same, kept := range map[int]int64{16: 16, 15: 0} {
		c := start(ctx, t, program)
		first, second := make([]int, 20), make([]int, 20)
		for i := range first {
			first[i], second[i] = 3+i, 3+i
			if i >= same {
				second[i] = 40 + i // the tiny model knows 64 tokens
			}
		}
		for _, question := range [][]int{first, second} {
			if _, err := c.Ask(ctx, question, 4); err != nil {
				t.Fatal(err)
			}
		}
		counted, err := c.Counters(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// Every token is calculated once, but for the last of each answer.
		missing := counted.Read + counted.Written - 2 - counted.Counted.Rows
		if missing != kept {
			t.Errorf("%d tokens the same: %d rows missing of %+v, want %d", same, missing, *counted.Counted, kept)
		}
	}
}

// The judge takes an engine for new when all it counted is 0. So a new one has
// to count nothing, also nothing from loading its model.
func TestANewEngineHasCountedNothing(t *testing.T) {
	// Only matters when something is wrong.
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	got, err := start(ctx, t, built(t)).Counters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Calls != 0 || got.Read != 0 || got.Written != 0 || got.Pushed != 0 ||
		got.Counted.Asked != 0 || got.Counted.Rows != 0 {
		t.Errorf("a new engine: %+v %+v", got, *got.Counted)
	}
}
