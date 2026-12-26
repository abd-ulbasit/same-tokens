package fake

// The fake against the engine program with the tiny model, both asked over HTTP
// through package own.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/own"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	starting "github.com/abd-ulbasit/same-tokens/internal/server"
)

// realEngine starts cmd/engine with room for eight at once and waits for it. It
// gives the process number too: the shell writes it down and becomes the engine.
// With one processor the engine has a whole answer of the tiny model made before
// it reads the next question, so it gets eight, whatever the test has.
func realEngine(t *testing.T, program string, blocks int) (own.Client, int) {
	t.Helper()
	ctx := patience(t)
	noted := filepath.Join(t.TempDir(), "pid")
	command := []string{"sh", "-c", `echo $$ >"$0"; export GOMAXPROCS=8; exec "$@"`, noted, program, "-serve", "127.0.0.1:{port}", "-model", "../../reference/tiny/model.safetensors",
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
	text, err := os.ReadFile(noted)
	pid, err2 := strconv.Atoi(strings.TrimSpace(string(text)))
	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	return c, pid
}

// heldBack is a port in front of the real engine. It takes n questions, stops the
// engine, writes them all to it and lets it go on. So the engine finds them all
// when it goes on, however late each was asked. The stop holds when this test is
// slow between two writes: with 10 ms put there it failed 5 of 5 times without
// the stop and 0 of 5 with it. No test fails without it on a quiet machine. All
// else needs the engine itself.
func heldBack(t *testing.T, engine own.Client, pid, n int) own.Client {
	t.Helper()
	front, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { front.Close() })
	go func() {
		var from []net.Conn
		var asked []*http.Request
		for {
			c, err := front.Accept()
			if err != nil {
				return // closed at the end of the test
			}
			r, err := http.ReadRequest(bufio.NewReader(c))
			if err != nil {
				t.Error(err)
				return
			}
			from, asked = append(from, c), append(asked, r)
			if len(from) == n {
				if err := pass(engine.Port, pid, from, asked); err != nil {
					t.Error(err)
				}
				from, asked = nil, nil
			}
		}
	}()
	return own.Client{Port: front.Addr().(*net.TCPAddr).Port}
}

// pass writes the requests to the stopped engine, lets it go on and hands each
// answer back.
func pass(port, pid int, from []net.Conn, asked []*http.Request) (err error) {
	// Also when no answer can be handed back: who asked must not wait for it.
	defer func() {
		for _, c := range from {
			c.Close()
		}
	}()
	to := make([]net.Conn, len(from))
	for i := range to {
		if to[i], err = net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err != nil {
			return err
		}
		defer to[i].Close()
	}
	err = syscall.Kill(pid, syscall.SIGSTOP)
	for i, r := range asked {
		err = errors.Join(err, r.Write(to[i]))
	}
	err = errors.Join(err, syscall.Kill(pid, syscall.SIGCONT))
	for i, c := range to {
		_, copied := io.Copy(from[i], c)
		err = errors.Join(err, copied, from[i].Close())
	}
	return err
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

// sendAll asks all of to, one after the other or at once, and gives what the
// engine has counted then.
func sendAll(t *testing.T, to, engine own.Client, all []*asked, atOnce bool) record.Counters {
	t.Helper()
	ctx := patience(t)
	var done sync.WaitGroup
	for _, a := range all {
		ask := func() { a.got, a.err = to.Ask(ctx, a.send, a.length) }
		if atOnce {
			done.Go(ask)
		} else {
			ask()
		}
	}
	done.Wait()
	return answered(t, engine, all)
}

// answered checks the answers, which have their lengths, fingerprints and marks,
// or own refuses them, and reads the counters of the engine.
func answered(t *testing.T, engine own.Client, all []*asked) record.Counters {
	t.Helper()
	for i, a := range all {
		if a.err != nil || len(a.got.Tokens) != a.length || len(a.got.Scores) != a.length || a.got.Start == "" {
			t.Errorf("question %d: %v, %+v", i+1, a.err, a.got)
		}
	}
	got := countedBy(t, engine)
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
		real, _ := realEngine(t, program, 64)
		ours := serveEngine(t, EngineOptions{Blocks: 64})
		want, got := sendAll(t, real, real, all[0], false), sendAll(t, ours.Client, ours.Client, all[1], false)
		if *got.Counted != *want.Counted || got.Calls != want.Calls || got.Read != want.Read ||
			got.Written != want.Written || got.Pushed != want.Pushed {
			t.Errorf("%s: %+v %+v, the real one %+v %+v", name, got, *got.Counted, want, *want.Counted)
		}
	}
	// At once, the steps depend on when each arrives, so both engines are held
	// until all eight are there. engine_plan_test.go checks the steps.
	for name, blocks := range map[string]int{"together": 64, "little memory": 12} {
		real, pid := realEngine(t, program, blocks)
		ours := serveEngine(t, EngineOptions{Blocks: blocks})
		one, two := small(8, 40, 24), small(8, 40, 24)
		ours.together(t, two)
		for which, got := range []record.Counters{
			sendAll(t, heldBack(t, real, pid, 8), real, one, true), answered(t, ours.Client, two),
		} {
			again := -missing(got, 8)
			if got.Counted.Asked != 8 || got.Read != 320 || got.Written != 192 || got.Written < 2*got.Calls ||
				(blocks == 64) != (got.Pushed == 0) || (blocks == 64) != (again == 0) || again < 0 {
				t.Errorf("%s, engine %d: %+v %+v, rows again %d", name, which, got, *got.Counted, again)
			}
		}
	}
	// The same words and status for a question that is not taken.
	real, _ := realEngine(t, program, 2)
	ours := serveEngine(t, EngineOptions{Blocks: 2})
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
