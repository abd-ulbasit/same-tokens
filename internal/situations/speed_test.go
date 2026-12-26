package situations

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
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The recorder is the fake server with a journal: what it was started with and
// what it was asked, in the order it saw it. So the order of the rounds and the
// warm-up are checked from the server's side, not from our own record. It is
// this test binary started again, before any test runs.
func init() {
	if journal := os.Getenv("SPEED_JOURNAL"); journal != "" {
		fmt.Fprintln(os.Stderr, serveRecorder(journal))
		os.Exit(1)
	}
}

// serveRecorder takes from the environment one question of one start that is
// never answered (SPEED_BLOCK) or refused (SPEED_FAIL), as "start:number". Each
// read of the counters is noted with the time it arrived.
func serveRecorder(journal string) error {
	o := fake.Options{Log: os.Stderr}
	flags := flag.NewFlagSet("recorder", flag.ContinueOnError)
	port := flags.Int("port", 0, "")
	flags.IntVar(&o.Slots, "np", 0, "")
	flags.IntVar(&o.Memory, "c", 0, "")
	flags.IntVar(&o.Limit, "ub", 0, "")
	flags.StringVar(&o.State, "state", "", "")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	handler, err := fake.New(o)
	if err != nil {
		return err
	}
	before, _ := os.ReadFile(journal) // not there before the first start
	start := strings.Count(string(before), "start ") + 1
	file, err := os.OpenFile(journal, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	fmt.Fprintf(file, "start limit=%d memory=%d\n", o.Limit, o.Memory)
	var mu sync.Mutex
	asked := 0
	return http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", *port), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/metrics":
			fmt.Fprintln(file, "counters", time.Now().UnixNano())
		case "/completion":
			body, _ := io.ReadAll(r.Body)
			var q struct{ Prompt []int }
			json.Unmarshal(body, &q)
			r.Body = io.NopCloser(bytes.NewReader(body))
			mu.Lock()
			asked++
			n := asked
			fmt.Fprintln(file, "ask", q.Prompt[0])
			mu.Unlock()
			switch fmt.Sprintf("%d:%d", start, n) {
			case os.Getenv("SPEED_FAIL"):
				http.Error(w, "no", http.StatusInternalServerError)
				return
			case os.Getenv("SPEED_BLOCK"):
				fmt.Fprintln(file, "blocked")
				<-r.Context().Done()
				return
			}
		}
		handler.ServeHTTP(w, r)
	}))
}

// recorded is a plan for the recorder, one question at a time.
func recorded(t *testing.T, env string) (p Plan, journal, pids string) {
	t.Helper()
	p, _ = fakePlan(t)
	journal = t.TempDir() + "/journal"
	body := fmt.Sprintf("SPEED_JOURNAL='%s' %s exec '%s' \"$@\"", journal, env, os.Args[0])
	p.Command, pids = script(t, body, p.Command[3:]...)
	p.AtOnce, p.Length = 1, 8
	return p, journal, pids
}

var limits = []int{512, 1, 1, 512, 512, 1, 1, 512}

func TestSpeedRunsEightRoundsInOrderEachWarmedUp(t *testing.T) {
	t.Parallel()
	p, journal, pids := recorded(t, "")
	got, err := Speed(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)

	// 6 questions: the warm-up of 8 starts again from the first.
	var want []string
	for _, limit := range limits {
		want = append(want, fmt.Sprintf("start limit=%d memory=1024", limit), "counters",
			"ask 11", "ask 21", "ask 31", "ask 41", "ask 51", "ask 61", "ask 11", "ask 21", "counters",
			"ask 11", "ask 21", "ask 31", "ask 41", "ask 51", "ask 61", "counters")
	}
	text, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	var reads []int64 // when each read of the counters arrived, three for each server
	for _, line := range strings.Split(strings.TrimSpace(string(text)), "\n") {
		if stamp, ok := strings.CutPrefix(line, "counters "); ok {
			at, err := strconv.ParseInt(stamp, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			line, reads = "counters", append(reads, at)
		}
		said = append(said, line)
	}
	if !slices.Equal(said, want) {
		t.Errorf("the server saw:\n%s", text)
	}

	head, err := newHead(p)
	if err != nil {
		t.Fatal(err)
	}
	head.Servers = got.Servers
	if !reflect.DeepEqual(got.Head, head) || len(got.Servers) != 8 || len(got.Rounds) != 8 {
		t.Fatalf("head %+v, want %+v; %d rounds", got.Head, head, len(got.Rounds))
	}
	for i, round := range got.Rounds {
		server, run := got.Servers[i], round.Run
		if round.Limit != limits[i] || server.Limit != limits[i] || server.LargestStep != limits[i] || server.Memory != p.Memory {
			t.Errorf("round %d: limit %d, server %+v", i+1, round.Limit, server)
		}
		_, written := total(run.Answers)
		if run.Situation != record.Together || run.Cut != 0 || run.Problem != "" || len(run.Answers) != 6 ||
			run.Before.Start != server.Start || run.Before.Written != int64(warmUp*p.Length) ||
			run.After.Written-run.Before.Written != written {
			t.Errorf("round %d: %+v", i+1, run)
		}
		// The clock ran between the counters before and after, as the server
		// saw them. The warm-up is ahead of both.
		if len(reads) != 3*8 {
			continue // the journal is wrong, and that was said above
		}
		if gap := float64(reads[3*i+2]-reads[3*i+1]) / 1e9; run.Seconds <= 0 || run.Seconds > gap {
			t.Errorf("round %d: %.3f s, but its counters were read %.3f s apart", i+1, run.Seconds, gap)
		}
	}
	var file bytes.Buffer
	if err := record.WriteSpeed(&file, got); err != nil {
		t.Fatal(err)
	}
}

// speedOf runs the comparison against the fake told to tell this lie, on a
// state folder of its own.
func speedOf(t *testing.T, lie string, length int) record.Speed {
	t.Helper()
	p, pids := fakePlan(t)
	p.Command = append(p.Command, "-lie", lie)
	p.Length = length
	got, err := Speed(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	for i, round := range got.Rounds {
		if round.Run.Problem != "" {
			t.Fatalf("round %d: %s", i+1, round.Run.Problem)
		}
	}
	return got
}

// priceByCalls judges the record with times that no load can change: 2 ms, the
// fake's pause, for each call the server counted, times what slow gives.
func priceByCalls(s record.Speed, slow func(round int) int) judge.Price {
	s.Rounds = slices.Clone(s.Rounds)
	for i := range s.Rounds {
		run := &s.Rounds[i].Run
		run.Seconds = float64(int64(slow(i))*(run.After.Calls-run.Before.Calls)) * 0.002
	}
	return judge.Speed(s)
}

// atLeast says that the measured time holds the pauses of a slowed server. A
// sleep is never short, so load cannot make this fail.
func atLeast(t *testing.T, s record.Speed, round, times int) {
	t.Helper()
	run := s.Rounds[round].Run
	if least := float64(times) * 0.002 * float64(run.After.Calls-run.Before.Calls-1); run.Seconds < least {
		t.Errorf("round %d took %v seconds, a server %d times slower takes %v or more", round+1, run.Seconds, times, least)
	}
}

func TestSpeedOfTheHonestFakeHasAPrice(t *testing.T) {
	t.Parallel()
	got := speedOf(t, "none", 32)
	// The warm-up is asked AtOnce at a time too. One at a time would take a
	// call for every token it wrote.
	for i, round := range got.Rounds {
		if before := round.Run.Before; 2*before.Calls > before.Written {
			t.Errorf("round %d: the warm-up wrote %d tokens in %d calls", i+1, before.Written, before.Calls)
		}
	}
	if price := priceByCalls(got, func(int) int { return 1 }); price.Code != judge.Counts || price.Ratio < 0.7 || price.Ratio > 1.4 {
		t.Errorf("%+v", price)
	}
}

func TestSpeedSeesAHalfSpeedServer(t *testing.T) {
	t.Parallel()
	// Short answers: each call of this server takes 20 or 40 ms.
	got := speedOf(t, "half-speed", 8)
	for i, round := range got.Rounds {
		atLeast(t, got, i, 10*(1+min(1, 512-round.Limit)))
	}
	price := priceByCalls(got, func(i int) int { return 1 + min(1, 512-got.Rounds[i].Limit) })
	if price.Code != judge.Counts || price.Ratio < 1.5 || price.Ratio > 2.7 {
		t.Errorf("%+v", price)
	}
}

func TestSpeedSeesAnUnevenServer(t *testing.T) {
	t.Parallel()
	got := speedOf(t, "uneven-speed", 32)
	atLeast(t, got, 2, 3) // the third start is the third round
	price := priceByCalls(got, func(i int) int {
		if i == 2 {
			return 3
		}
		return 1
	})
	if price.Code != judge.TooNoisy {
		t.Errorf("%+v", price)
	}
}

func TestSpeedIsRefusedWhenNothingIsCombined(t *testing.T) {
	t.Parallel()
	for _, lie := range []string{"never-combines", "claims-busy"} {
		if price := judge.Speed(speedOf(t, lie, 4)); price.Code != judge.NotTogether {
			t.Errorf("%s: %+v", lie, price)
		}
	}
}

// stopped checks a comparison that could not go on in round at: the rounds
// before are kept, no further server is started, and the judge names the round.
func stopped(t *testing.T, got record.Speed, at int, problem string) {
	t.Helper()
	if len(got.Rounds) != 8 {
		t.Fatalf("%d rounds", len(got.Rounds))
	}
	for i, round := range got.Rounds {
		run := round.Run
		switch {
		case i < at-1 && (run.Problem != "" || len(run.Answers) != 6):
			t.Errorf("round %d was not kept: %+v", i+1, run)
		case i == at-1 && !strings.Contains(run.Problem, problem):
			t.Errorf("round %d: %q, want %q", i+1, run.Problem, problem)
		case i > at-1 && (!strings.Contains(run.Problem, fmt.Sprintf("not run: round %d", at)) || run.Before.Start != ""):
			t.Errorf("round %d: %+v", i+1, run)
		}
	}
	price := judge.Speed(got)
	if price.Code != judge.Stopped || !strings.HasPrefix(price.Refused, fmt.Sprintf("round %d:", at)) || len(got.Servers) != at {
		t.Errorf("%d servers, %+v", len(got.Servers), price)
	}
}

func TestSpeedWritesDownAFailedWarmUp(t *testing.T) {
	p, journal, pids := recorded(t, "SPEED_FAIL=2:3")
	p.AtOnce, p.Length = 4, 32 // the judge wants the round before it served together
	got, err := Speed(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	stopped(t, got, 2, "warming up: question ")
	// Nothing was timed on that server: its counters were read once, at its start.
	text, _ := os.ReadFile(journal)
	if _, second, _ := strings.Cut(string(text[1:]), "start "); strings.Count(second, "counters") != 1 {
		t.Errorf("the server saw:\n%s", text)
	}
}

func TestSpeedStopsAtALaterServerThatEnds(t *testing.T) {
	p, _ := fakePlan(t)
	marks := t.TempDir() + "/starts"
	body := fmt.Sprintf("echo >>'%s'\n[ $(wc -l <'%s') -eq 3 ] && exit 3\nexec '%s' \"$@\"", marks, marks, fakeserver)
	command, pids := script(t, body, p.Command[3:]...)
	p.Command = command
	got, err := Speed(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	stopped(t, got, 3, "the server ended")
}

func TestACancelledSpeedRunLeavesNoServer(t *testing.T) {
	for name, block := range map[string]string{"in the warm-up": "1:2", "in a round": "2:10"} {
		p, journal, pids := recorded(t, "SPEED_BLOCK="+block)
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		go func() {
			for ctx.Err() == nil {
				if text, _ := os.ReadFile(journal); strings.Contains(string(text), "blocked") {
					cancel()
				}
				time.Sleep(time.Millisecond) // between two looks
			}
		}()
		if _, err := Speed(ctx, p); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v", name, err)
		}
		noneLeft(t, pids)
	}
}

func TestASpeedPlanThatCannotBeRunIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*Plan)
		says   string
	}{
		"a limit of 1":         {func(p *Plan) { p.Limit = 1 }, "limit 1 "},
		"a limit of 0":         {func(p *Plan) { p.Limit = 0 }, "limit 0 "},
		"no questions":         {func(p *Plan) { p.Questions = nil }, "questions"},
		"an empty question":    {func(p *Plan) { p.Questions = [][]int{{}} }, "questions"},
		"no length":            {func(p *Plan) { p.Length = 0 }, "length 0"},
		"nobody at once":       {func(p *Plan) { p.AtOnce = 0 }, "0 at once"},
		"no time to start":     {func(p *Plan) { p.StartLimit = 0 }, "limits"},
		"no time to answer":    {func(p *Plan) { p.AnswerLimit = 0 }, "limits"},
		"no program":           {func(p *Plan) { p.Command = []string{"no-such-program", "{port}"} }, "no-such-program"},
		"a log folder in file": {func(p *Plan) { p.Logs = p.Command[0] + "/logs" }, "logs"},
		"a server that ends":   {func(p *Plan) { p.Command = []string{"false", "{port}"} }, "the first server"},
	} {
		p, _ := fakePlan(t)
		p.Cuts = nil // the price has no cuts
		c.change(&p)
		if _, err := Speed(context.Background(), p); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
