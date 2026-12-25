package fake

// The fake against the engine program with the tiny model, both asked over HTTP
// through package own.

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/own"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	starting "github.com/abd-ulbasit/same-tokens/internal/server"
)

// realEngine starts cmd/engine with room for eight at once and waits for it.
func realEngine(t *testing.T, program string, blocks int) own.Client {
	t.Helper()
	ctx := patience(t)
	command := []string{program, "-serve", "127.0.0.1:{port}", "-model", "../../reference/tiny/model.safetensors",
		"-sizes", "tiny", "-together", "8", "-blocks", "{memory}"}
	process, err := starting.Start(context.Background(), command, blocks, 0, filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := process.Kill(); err != nil {
			t.Error(err)
		}
	})
	c := own.Client{Port: process.Port}
	for c.Ready(ctx) != nil {
		select {
		case <-process.Done():
			t.Fatal("the engine ended before it was ready")
		case <-ctx.Done():
			t.Fatal("the engine was not ready in time")
		case <-time.After(10 * time.Millisecond):
		}
	}
	return c
}

// small gives n questions of so many tokens that the tiny model knows.
func small(n, tokens, length int) (all []*asked) {
	for i := range n {
		a := &asked{length: length}
		for j := range tokens {
			a.send = append(a.send, (1+i*9+j*(2*i+1))%64)
		}
		all = append(all, a)
	}
	return all
}

// sendAll asks all, one after the other or at once. The answers have their
// lengths, fingerprints and marks, or own refuses them.
func sendAll(t *testing.T, c own.Client, all []*asked, atOnce bool) record.Counters {
	t.Helper()
	ctx := patience(t)
	var done sync.WaitGroup
	for _, a := range all {
		ask := func() { a.got, a.err = c.Ask(ctx, a.send, a.length) }
		if atOnce {
			done.Go(ask)
		} else {
			ask()
		}
	}
	done.Wait()
	for i, a := range all {
		if a.err != nil || len(a.got.Tokens) != a.length || len(a.got.Scores) != a.length || a.got.Start == "" {
			t.Errorf("question %d: %v, %+v", i+1, a.err, a.got)
		}
	}
	got := countedBy(t, c)
	got.Start = "" // another one after every start
	return got
}

func TestEngineAgainstTheRealOne(t *testing.T) {
	program := filepath.Join(t.TempDir(), "engine")
	if said, err := exec.Command("go", "build", "-o", program, "../../cmd/engine").CombinedOutput(); err != nil {
		t.Fatalf("building the engine: %v: %s", err, said)
	}
	// One after the other, every count is the same.
	second := func(same int) (all []*asked) {
		all = append(small(1, 20, 4), small(1, 20, 4)...)
		for i := same; i < 20; i++ {
			all[1].send[i] = (all[1].send[i] + 1) % 64
		}
		return all
	}
	for name, all := range map[string][2][]*asked{
		"alone":     {small(6, 40, 24), small(6, 40, 24)},
		"the same":  {second(16), second(16)},
		"one short": {second(15), second(15)},
	} {
		real, ours := realEngine(t, program, 64), serveEngine(t, EngineOptions{Blocks: 64})
		want, got := sendAll(t, real, all[0], false), sendAll(t, ours.Client, all[1], false)
		if *got.Counted != *want.Counted || got.Calls != want.Calls || got.Read != want.Read ||
			got.Written != want.Written || got.Pushed != want.Pushed {
			t.Errorf("%s: %+v %+v, the real one %+v %+v", name, got, *got.Counted, want, *want.Counted)
		}
	}
	// At once, the steps depend on when each arrives. What was asked does not,
	// and the sum holds in both. engine_plan_test.go holds the steps.
	for name, blocks := range map[string]int{"together": 64, "little memory": 12} {
		real, ours := realEngine(t, program, blocks), serveEngine(t, EngineOptions{Blocks: blocks})
		for which, c := range []own.Client{real, ours.Client} {
			got := sendAll(t, c, small(8, 40, 24), true)
			again := -missing(got, 8)
			if got.Counted.Asked != 8 || got.Read != 320 || got.Written != 192 || got.Written < 2*got.Calls ||
				(blocks == 64) != (got.Pushed == 0) || (blocks == 64) != (again == 0) || again < 0 {
				t.Errorf("%s, engine %d: %+v %+v, rows again %d", name, which, got, *got.Counted, again)
			}
		}
	}
	// The same words and status for a question that is not taken.
	real, ours := realEngine(t, program, 2), serveEngine(t, EngineOptions{Blocks: 2})
	for _, q := range []struct {
		send   []int
		length int
	}{{[]int{}, 8}, {[]int{1}, 0}, {[]int{-1}, 1}, {[]int{1}, 40}} {
		_, want := real.Ask(patience(t), q.send, q.length)
		_, got := ours.Ask(patience(t), q.send, q.length)
		// The tiny model knows fewer tokens than the one the fake speaks for.
		if want == nil || got == nil ||
			got.Error() != strings.Replace(want.Error(), "knows 64 tokens", "knows 49152 tokens", 1) {
			t.Errorf("%v and %d: %v, the real one %v", q.send, q.length, got, want)
		}
	}
	// And the same shape of a state, but for what tells the two apart.
	a, _, err := real.Settings(patience(t), nil)
	b, _, err2 := ours.Settings(patience(t), nil)
	if err != nil || err2 != nil || len(a.Info) == 0 || a.Broken != b.Broken || len(b.Build) == 0 {
		t.Errorf("%+v %v, %+v %v", a, err, b, err2)
	}
}
