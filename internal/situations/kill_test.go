package situations

import (
	"context"
	"errors"
	"flag"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

var seed = flag.Uint64("seed", 0, "seed of the random cuts and questions, 0 for a new one")

// Tests that mostly wait run side by side: every server has a port of its own,
// claimed until it is killed. Those that change killServer or askReady, or that
// give a server little time, do not.

func killRows(r record.Record) []judge.Row {
	return slices.DeleteFunc(judge.Table(r), func(row judge.Row) bool { return row.Name != record.Killed })
}

func TestKillsOfTheHonestFakeCount(t *testing.T) {
	t.Parallel()
	s := *seed
	if s == 0 {
		s = rand.Uint64()
	}
	t.Logf("seed %d: repeat with -run %s -seed %d", s, t.Name(), s)
	random := rand.New(rand.NewPCG(s, 1))
	for round := range 2 {
		p, pids := fakePlan(t)
		p.Length = 40
		p.Questions = make([][]int, 2+random.IntN(2))
		for i := range p.Questions {
			for range 1 + random.IntN(6) {
				p.Questions[i] = append(p.Questions[i], random.IntN(1000))
			}
		}
		p.Cuts = nil
		for _, i := range random.Perm(p.Length - 1)[:1+random.IntN(3)] {
			p.Cuts = append(p.Cuts, i+1)
		}
		if round == 0 {
			p.Cuts = append(p.Cuts, 1, p.Length-1) // the two ends
		}
		slices.Sort(p.Cuts)
		p.Cuts = slices.Compact(p.Cuts)
		got, err := Run(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		noneLeft(t, pids)
		kills := len(p.Cuts) * len(p.Questions)
		// The four of the other situations, one per kill and one for the last rest.
		if len(got.Kills) != kills || len(got.Servers) != 4+kills+1 {
			t.Fatalf("%d kills and %d servers, want %d and %d", len(got.Kills), len(got.Servers), kills, 4+kills+1)
		}
		for i, k := range got.Kills {
			cut, question := p.Cuts[i/len(p.Questions)], i%len(p.Questions)+1
			if k.Cut != cut || k.Question != question || len(k.Received) < cut || k.Problem != "" {
				t.Errorf("kill %d: question %d at cut %d, %d arrived, %q", i, k.Question, k.Cut, len(k.Received), k.Problem)
			}
		}
		rows := killRows(got)
		if len(rows) != len(p.Cuts) {
			t.Fatalf("%d rows for the cuts %v", len(rows), p.Cuts)
		}
		for _, row := range rows {
			if row.Code != judge.Counts || row.Changed != 0 || row.Asked != len(p.Questions) {
				t.Errorf("cut %d: code %q (%s), %d of %d changed", row.Cut, row.Code, row.Refused, row.Changed, row.Asked)
			}
		}
		if err := record.Write(io.Discard, got); err != nil {
			t.Error(err)
		}
	}
}

// onlyKills asks "alone" and "alone, again" of an honest fake and then has the
// kills made with a lie. Both use one state folder, so no start mark comes twice.
// p.AnswerLimit is for the kills alone, so it can be short.
func onlyKills(t *testing.T, p Plan, lie string) record.Record {
	t.Helper()
	limit := p.AnswerLimit
	p.AnswerLimit = time.Minute
	s := &session{plan: p, record: record.Record{
		Head: record.Head{Format: 1, Questions: len(p.Questions), Length: p.Length},
		Cuts: p.Cuts,
	}}
	if err := os.MkdirAll(p.Logs, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, situation := range []string{record.Alone, record.AloneAgain} {
		err := s.onServer(t.Context(), p.Memory, p.Limit, func(r *running) *string {
			s.measure(t.Context(), r, record.Run{Situation: situation}, p.alone(), 1)
			return s.lastProblem()
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { endGhosts(p.Logs) })
	s.plan.AnswerLimit = limit
	s.plan.Command = append(slices.Clone(p.Command), "-lie", lie)
	if err := s.kills(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s.record
}

// endGhosts ends the processes that the lie survives leaves on a port.
func endGhosts(logs string) {
	files, _ := filepath.Glob(filepath.Join(logs, "*.log"))
	for _, file := range files {
		text, _ := os.ReadFile(file)
		if _, rest, found := strings.Cut(string(text), "outside the group holds the port, pid "); found {
			id, _, _ := strings.Cut(rest, "\n")
			if pid, err := strconv.Atoi(id); err == nil && pid > 1 {
				syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	}
}

func TestLiesAboutKills(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		lie            string
		code           judge.Code
		changed, first int // first 0: one after the cut
		check          func(*testing.T, Plan, record.Record)
	}{
		{lie: "none"},
		{lie: "all-at-once", code: judge.KilledTooLate, check: sentUpToTheCut},
		{lie: "survives", code: judge.StillAnswers, check: stillThere},
		{lie: "dies-early", code: judge.NotKilled, check: endedByItself},
		{lie: "same-start-mark", code: judge.SameStart},
		{lie: "loses-stream-token", code: judge.LostToken},
		{lie: "beside-continued", code: judge.NotAlone},
		{lie: "wrong-after-restart", changed: 2},
		{lie: "wrong-in-stream", changed: 2, first: 8},
		{lie: "hangs-in-answer", code: judge.Stopped, check: gaveUpAtOnce},
	} {
		t.Run(c.lie, func(t *testing.T) {
			// Side by side: each has its own servers and state.
			t.Parallel()
			p, pids := fakePlan(t)
			p.Questions, p.Cuts = [][]int{{11}, {21, 22}}, []int{8, 16}
			// Each of their kills waits: for the port, or for the fake's late end.
			if c.lie == "survives" || c.lie == "all-at-once" {
				p.Questions, p.Cuts = p.Questions[:1], p.Cuts[:1]
			}
			if c.lie == "hangs-in-answer" {
				p.AnswerLimit = time.Second
			}
			got := onlyKills(t, p, c.lie)
			noneLeft(t, pids)
			rows := killRows(got)
			if len(rows) != len(p.Cuts) {
				t.Fatalf("rows: %+v", rows)
			}
			for _, row := range rows {
				first := c.first
				if c.changed > 0 && first == 0 {
					first = row.Cut + 1
				}
				if row.Code != c.code || row.Changed != c.changed || row.First != first {
					t.Errorf("cut %d: code %q, %d changed, first at %d (%s)", row.Cut, row.Code, row.Changed, row.First, row.Refused)
				}
			}
			if c.check != nil {
				c.check(t, p, got)
			}
		})
	}
}

// All tokens arrive at once, far more than the cut: all are kept, and the second
// half sends those up to the cut.
func sentUpToTheCut(t *testing.T, p Plan, r record.Record) {
	for _, k := range r.Kills {
		if len(k.Received) != p.Length {
			t.Fatalf("question %d: %d tokens kept, %d arrived", k.Question, len(k.Received), p.Length)
		}
		want := slices.Concat(p.Questions[k.Question-1], k.Received[:k.Cut])
		if !slices.Equal(k.Rest.Sent, want) || len(k.Rest.Tokens) != p.Length-k.Cut {
			t.Errorf("question %d at cut %d: sent %v, got %d tokens", k.Question, k.Cut, k.Rest.Sent, len(k.Rest.Tokens))
		}
	}
}

func stillThere(t *testing.T, _ Plan, r record.Record) {
	for _, k := range r.Kills {
		if k.PortClosed || k.Signal != 9 || !strings.Contains(k.Problem, "still answers") {
			t.Errorf("signal %d, port closed %v, %q", k.Signal, k.PortClosed, k.Problem)
		}
	}
}

// A server that ends by itself costs no time limit, so every kill is still tried.
func endedByItself(t *testing.T, p Plan, r record.Record) {
	for _, k := range r.Kills {
		if k.Signal == 9 || len(k.Received) != 2 || k.Rest.Sent != nil ||
			!strings.Contains(k.Problem, "2 tokens, before the cut") || !strings.Contains(k.Problem, "before the kill") {
			t.Errorf("signal %d, %d arrived, rest %v, %q", k.Signal, len(k.Received), k.Rest.Sent, k.Problem)
		}
	}
	// Alone twice, then one per kill: no server waits for a second half.
	if len(r.Servers) != 2+len(r.Kills) {
		t.Errorf("%d servers", len(r.Servers))
	}
}

func gaveUpAtOnce(t *testing.T, _ Plan, r record.Record) {
	if len(r.Servers) != 3 || !strings.Contains(r.Kills[0].Problem, "not done within 1s") {
		t.Errorf("%d servers, %q", len(r.Servers), r.Kills[0].Problem)
	}
	for _, k := range r.Kills[1:] {
		if !strings.Contains(k.Problem, "not tried") || k.Start != "" || k.Signal != 0 {
			t.Errorf("%+v", k)
		}
	}
}

func TestANewServerThatDoesNotComeUpEndsTheKills(t *testing.T) {
	for name, then := range map[string]string{"ends": "exit 3", "never ready": "exec sleep 60"} {
		t.Run(name, func(t *testing.T) {
			p, _ := fakePlan(t)
			p.Questions, p.StartLimit = p.Questions[:3], 5*time.Second
			// Alone twice and two servers of the kills start, the next does not.
			marks := filepath.Join(t.TempDir(), "starts")
			body := "echo >>'" + marks + "'\n[ $(wc -l <'" + marks + "') -gt 4 ] && " + then +
				"\nexec '" + fakeserver + `' "$@"`
			command, pids := script(t, body, p.Command[3:]...)
			p.Command = command
			got := onlyKills(t, p, "none")
			noneLeft(t, pids)
			if len(got.Servers) != 5 || len(got.Kills) != 6 {
				t.Fatalf("%d servers, %d kills", len(got.Servers), len(got.Kills))
			}
			second := got.Kills[1]
			if got.Kills[0].Problem != "" || second.Signal != 9 || second.Rest.Sent != nil || second.Problem == "" {
				t.Errorf("the two kills that were made: %+v", got.Kills[:2])
			}
			for _, k := range got.Kills[2:] {
				if !strings.Contains(k.Problem, "not tried: after question 2 at cut 8") {
					t.Errorf("question %d at cut %d: %q", k.Question, k.Cut, k.Problem)
				}
			}
		})
	}
}

func TestACancelDuringTheKillsLeavesNoServer(t *testing.T) {
	t.Parallel()
	p, pids := fakePlan(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	starts := filepath.Join(p.Command[4], "starts")
	go func() {
		again := time.NewTicker(time.Millisecond)
		defer again.Stop()
		for ctx.Err() == nil {
			// The sixth start is the second server of the kills.
			text, _ := os.ReadFile(starts)
			if n, err := strconv.Atoi(string(text)); err == nil && n >= 6 {
				cancel()
			}
			<-again.C
		}
	}()
	if _, err := Run(ctx, p); !errors.Is(err, context.Canceled) {
		t.Errorf("error: %v", err)
	}
	noneLeft(t, pids)
}

func TestEveryEventIsKept(t *testing.T) {
	var k record.Kill
	heard(&k, client.Event{Tokens: []int{5}, Count: 1})
	heard(&k, client.Event{Tokens: []int{6, 7}, Count: 3, Cached: 2})
	if k.Final || !slices.Equal(k.Received, []int{5, 6, 7}) || !slices.Equal(k.Counts, []int{1, 3}) || k.Cached != 2 {
		t.Errorf("%+v", k)
	}
	heard(&k, client.Event{Tokens: []int{}, Count: 3, Final: true})
	if !k.Final || len(k.Received) != 3 || len(k.Counts) != 2 || k.Cached != 2 {
		t.Errorf("after the final event: %+v", k)
	}
}
