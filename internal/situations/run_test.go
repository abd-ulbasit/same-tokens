package situations

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/llama"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/server"
)

// script writes a shell script and returns a command that runs it as a server.
// Every process writes its id to the returned file before anything else, so a
// test can see whether one was left.
func script(t *testing.T, body string, args ...string) (command []string, pids string) {
	t.Helper()
	folder := t.TempDir()
	pids = filepath.Join(folder, "pids")
	path := filepath.Join(folder, "server.sh")
	text := fmt.Sprintf("#!/bin/sh\necho $$ >>'%s'\n%s\n", pids, body)
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	return append([]string{path, "--port", "{port}"}, args...), pids
}

// noneLeft fails when a server that was started is still there.
func noneLeft(t *testing.T, pids string) {
	t.Helper()
	text, err := os.ReadFile(pids)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range strings.Fields(string(text)) {
		pid, err := strconv.Atoi(field)
		if err != nil || pid <= 1 {
			t.Fatalf("not a process id: %q", field)
		}
		if !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			syscall.Kill(pid, syscall.SIGKILL)
			t.Errorf("server %d was left running", pid)
		}
	}
}

// fakePlan is a plan for the honest fake: 6 short questions, little memory.
func fakePlan(t *testing.T) (p Plan, pids string) {
	t.Helper()
	command, pids := script(t, "exec '"+fakeserver+`' "$@"`,
		"-state", t.TempDir(), "-np", "8", "-ub", "{limit}", "-c", "{memory}")
	questions := [][]int{{11}, {21, 22}, {31, 32, 33}, {41, 42, 43, 44}, {51, 52}, {61, 62, 63}}
	return Plan{
		Kind:    llama.Kind,
		Command: command, Questions: questions, Length: 32, AtOnce: 4, Cuts: []int{8, 16},
		Memory: 1024, LowMemory: 64, Limit: 512,
		StartLimit: time.Minute, AnswerLimit: time.Minute, Logs: filepath.Join(t.TempDir(), "logs"),
	}, pids
}

func total(answers []record.Answer) (sent, written int64) {
	for _, a := range answers {
		sent += int64(len(a.Sent))
		written += int64(len(a.Tokens))
	}
	return sent, written
}

// expected is the record of the honest fake, given the answers of "alone".
func expected(p Plan, alone []record.Answer) record.Record {
	var want record.Record
	want.Format, want.Questions, want.Length, want.Cuts = 1, 6, 32, []int{8, 16}
	want.Command = []string{"server.sh", "--port", "{port}", "-state", "?", "-np", "8", "-ub", "{limit}", "-c", "{memory}"}
	for i, memory := range []int{1024, 1024, 64, 1024} {
		want.Servers = append(want.Servers, record.Server{
			Start: strconv.Itoa(i + 1), Memory: memory, Limit: 512,
			Build:       fmt.Sprintf("build 1 (fake) with %s for %s %s", runtime.Version(), runtime.GOOS, runtime.GOARCH),
			Info:        fmt.Sprintf("system_info: n_threads = 1 (n_threads_batch = 1) / %d | CPU : FAKE = 1 |", runtime.NumCPU()),
			LargestStep: 512, SharedMemory: true, Streams: 1,
		})
	}
	all := func(situation string, cut int) record.Run {
		run := record.Run{Situation: situation, Cut: cut}
		for i, q := range p.Questions {
			a := record.Answer{Question: i + 1, Sent: q, Tokens: alone[i].Tokens}
			if cut > 0 {
				a.Sent = append(slices.Clone(q), alone[i].Tokens[:cut]...)
				a.Tokens = alone[i].Tokens[cut:]
			}
			run.Answers = append(run.Answers, a)
		}
		return run
	}
	want.Runs = []record.Run{all(record.Alone, 0), all(record.AloneAgain, 0), all(record.Together, 0),
		all(record.Together, 0), all(record.LowMemory, 0), all(record.Finished, 8), all(record.Finished, 16)}
	return want
}

// sameCounters checks the counters against the answers of each run, and that
// the fake saw what the situation is meant to do.
func sameCounters(t *testing.T, got record.Record) {
	t.Helper()
	start := []string{"1", "2", "2", "2", "3", "4", "4"}
	for i, run := range got.Runs {
		before, after := run.Before, run.After
		sent, written := total(run.Answers)
		calls, pushed := after.Calls-before.Calls, after.Pushed-before.Pushed
		if before.Start != start[i] || after.Start != start[i] {
			t.Errorf("run %d: start marks %q and %q, want %q", i, before.Start, after.Start, start[i])
		}
		if after.Written-before.Written != written || after.Read-before.Read != sent {
			t.Errorf("run %d: the server counts %d read and %d written, the answers hold %d and %d",
				i, after.Read-before.Read, after.Written-before.Written, sent, written)
		}
		switch run.Situation {
		case record.Together:
			if written < 2*calls || pushed != 0 {
				t.Errorf("run %d was not together: %d written in %d calls, %d pushed out", i, written, calls, pushed)
			}
		case record.LowMemory:
			if pushed == 0 || after.Lost == before.Lost {
				t.Errorf("run %d: nobody was pushed out", i)
			}
		default:
			if calls < written || pushed != 0 {
				t.Errorf("run %d was not alone: %d written in %d calls, %d pushed out", i, written, calls, pushed)
			}
		}
	}
}

func TestTheHonestFakeGivesTheExpectedRecord(t *testing.T) {
	t.Parallel()
	p, pids := fakePlan(t)
	began := time.Now()
	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	took := time.Since(began).Seconds()
	noneLeft(t, pids)
	if len(got.Runs) != 7 || len(got.Runs[0].Answers) != 6 {
		t.Fatalf("got %d runs: %+v", len(got.Runs), got.Runs)
	}
	alone := got.Runs[0].Answers
	if len(alone[0].Tokens) != 32 || slices.Equal(alone[0].Tokens, alone[1].Tokens) ||
		len(slices.Compact(slices.Sorted(slices.Values(alone[0].Tokens)))) < 2 {
		t.Fatalf("the alone answers cannot tell anything apart: %v", alone)
	}
	sameCounters(t, got)
	if err := record.Write(io.Discard, got); err != nil {
		t.Error(err)
	}
	// The kills have their own tests. Here only that they were made, each with a
	// server of its own, and one more for the last second half.
	if len(got.Kills) != 12 || len(got.Servers) != 4+13 {
		t.Fatalf("%d kills, %d servers", len(got.Kills), len(got.Servers))
	}
	got.Kills, got.Servers = nil, got.Servers[:4]

	want := expected(p, alone)
	// What no test can know in advance. Load and time only have to be there.
	if got.System != runtime.GOOS+" "+runtime.GOARCH || got.Processor == "" {
		t.Errorf("system %q, processor %q", got.System, got.Processor)
	}
	want.System, want.Processor = got.System, got.Processor
	files, err := server.Files(p.Command)
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	want.Files = files
	if len(got.Command) == len(want.Command) {
		want.Command[4] = filepath.Base(p.Command[4])
	}
	for i := range want.Runs {
		if i < len(got.Runs) {
			run := got.Runs[i]
			// The runs came one after the other inside Run, so together they
			// cannot have taken longer than it did.
			if took -= run.Seconds; run.Seconds <= 0 || took < 0 {
				t.Errorf("run %d: %v seconds, more than is left of the test's own time", i, run.Seconds)
			}
			// The fake sleeps 2 ms in every call. The last one may answer first.
			if least := 0.002 * float64(run.After.Calls-run.Before.Calls-1); run.Seconds < least {
				t.Errorf("run %d: %v seconds, the calls alone took %v", i, run.Seconds, least)
			}
			if now, err := load(); run.Load < 0 || (run.Load == 0 && (err != nil || now != 0)) {
				t.Errorf("run %d: load %v, the machine says %v, %v", i, run.Load, now, err)
			}
			want.Runs[i].Load, want.Runs[i].Seconds = run.Load, run.Seconds
			want.Runs[i].Before, want.Runs[i].After = run.Before, run.After // see sameCounters
		}
	}
	gotAll, wantAll := reflect.ValueOf(got), reflect.ValueOf(want)
	for i := range gotAll.NumField() {
		if !reflect.DeepEqual(gotAll.Field(i).Interface(), wantAll.Field(i).Interface()) {
			t.Errorf("%s:\n got %+v\nwant %+v", gotAll.Type().Field(i).Name, gotAll.Field(i), wantAll.Field(i))
		}
	}
	for i := 1; i <= 4; i++ {
		if _, err := os.Stat(filepath.Join(p.Logs, fmt.Sprintf("server-%d.log", i))); err != nil {
			t.Error(err)
		}
	}
}

func TestRefusedRequestsAreWrittenDown(t *testing.T) {
	t.Parallel()
	p, pids := fakePlan(t)
	p.LowMemory = 20 // no question fits with its answer
	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	low := got.Runs[4]
	if !strings.Contains(low.Problem, "400") || !strings.Contains(low.Problem, "question ") || len(low.Answers) != 0 {
		t.Errorf("problem %q, %d answers", low.Problem, len(low.Answers))
	}
	if len(got.Runs) != 7 || got.Runs[5].Problem != "" || len(got.Runs[5].Answers) != 6 {
		t.Errorf("the run did not go on: %+v", got.Runs)
	}
}

func TestFinishedWithoutAnAloneAnswerSaysSo(t *testing.T) {
	t.Parallel()
	p, pids := fakePlan(t)
	p.Memory = 36 // alone, question 4 has 4 tokens: 4 + 32 fits; finished by a new request too
	p.Questions[3] = []int{41, 42, 43, 44, 45}
	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	finished := got.Runs[5]
	if !strings.Contains(got.Runs[0].Problem, "question 4") {
		t.Errorf("alone: %q", got.Runs[0].Problem)
	}
	// Alone stopped at question 4, so questions 4 to 6 cannot be finished.
	if len(finished.Answers) != 3 || !strings.Contains(finished.Problem, "no answer of at least 8 tokens") {
		t.Errorf("finished: %d answers, %q", len(finished.Answers), finished.Problem)
	}
}

func TestACancelledRunLeavesNoServer(t *testing.T) {
	p, pids := fakePlan(t)
	p.Length = 900 // long enough to be cancelled in the middle
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	state := p.Command[4]
	go func() {
		// The fake keeps this file while an answer is in progress.
		for ctx.Err() == nil {
			if _, err := os.Stat(filepath.Join(state, "answering")); err == nil {
				cancel()
			}
			time.Sleep(time.Millisecond) // between two looks
		}
	}()
	_, err := Run(ctx, p)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error: %v", err)
	}
	noneLeft(t, pids)
}

func TestAServerThatEndsBeforeItIsReadyStopsTheRunAtOnce(t *testing.T) {
	p, pids := fakePlan(t)
	p.Command, pids = script(t, "exit 3")
	p.StartLimit = time.Hour
	_, err := Run(context.Background(), p)
	if err == nil || !strings.Contains(err.Error(), "the server ended") {
		t.Errorf("error: %v", err)
	}
	noneLeft(t, pids)
}

func TestAServerThatIsNeverReadyIsWrittenDownWithTheLimit(t *testing.T) {
	p, pids := fakePlan(t)
	p.Command, pids = script(t, "exec sleep 60")
	// Time enough for each script to write its id, on a busy machine too.
	p.StartLimit, p.Cuts = time.Second, []int{8}
	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	// The first server of the kills is not ready either, so no other is started.
	if len(got.Servers) != 5 || len(got.Runs) != 6 || len(got.Kills) != 6 {
		t.Fatalf("%d servers, %d runs", len(got.Servers), len(got.Runs))
	}
	for _, run := range got.Runs {
		if !strings.Contains(run.Problem, "not done within 1s") || len(run.Answers) != 0 {
			t.Errorf("%s: %q", run.Situation, run.Problem)
		}
	}
}

func TestAHomePathInTheHeadStopsTheRunBeforeItStarts(t *testing.T) {
	p, pids := fakePlan(t)
	// The script's own log lines stand for anything a server may print.
	command, pids := script(t, "echo 'system_info: in /ho"+"me/somebody/' >&2\necho 'model loaded' >&2\n"+
		"exec '"+fakeserver+`' "$@" 2>/dev/null`,
		p.Command[3:]...)
	p.Command = command
	_, err := Run(context.Background(), p)
	if err == nil || !strings.Contains(err.Error(), "home path") {
		t.Errorf("error: %v", err)
	}
	noneLeft(t, pids)
}

func TestAPlanThatCannotBeRunIsRefused(t *testing.T) {
	for name, change := range map[string]func(*Plan){
		"no questions":         func(p *Plan) { p.Questions = nil },
		"an empty question":    func(p *Plan) { p.Questions = [][]int{{}} },
		"no length":            func(p *Plan) { p.Length = 0 },
		"nobody at once":       func(p *Plan) { p.AtOnce = 0 },
		"a cut at the end":     func(p *Plan) { p.Cuts = []int{p.Length} },
		"a cut of 0":           func(p *Plan) { p.Cuts = []int{0} },
		"no cuts":              func(p *Plan) { p.Cuts = nil },
		"the same cut twice":   func(p *Plan) { p.Cuts = []int{8, 8} },
		"cuts that fall":       func(p *Plan) { p.Cuts = []int{16, 8} },
		"no time to start":     func(p *Plan) { p.StartLimit = 0 },
		"no time to answer":    func(p *Plan) { p.AnswerLimit = 0 },
		"no program":           func(p *Plan) { p.Command = []string{"no-such-program", "{port}"} },
		"no {port}":            func(p *Plan) { p.Command = p.Command[:1] },
		"a log folder in file": func(p *Plan) { p.Logs = filepath.Join(p.Command[0], "logs") },
	} {
		p, _ := fakePlan(t)
		change(&p)
		if _, err := Run(context.Background(), p); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestALaterServerThatEndsIsWrittenDownAndTheRunGoesOn(t *testing.T) {
	t.Parallel()
	p, _ := fakePlan(t)
	// The third start, the one with little memory, ends at once.
	marks := filepath.Join(t.TempDir(), "starts")
	body := fmt.Sprintf("echo >>'%s'\n[ $(wc -l <'%s') -eq 3 ] && exit 3\nexec '%s' \"$@\"", marks, marks, fakeserver)
	command, pids := script(t, body, p.Command[3:]...)
	p.Command = command
	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	if len(got.Servers) != 4+13 || len(got.Runs) != 7 || got.Servers[2].Start != "" {
		t.Fatalf("servers: %+v, %d runs", got.Servers, len(got.Runs))
	}
	for i, run := range got.Runs {
		want := run.Situation == record.LowMemory
		if strings.Contains(run.Problem, "the server ended") != want || (len(run.Answers) == 0) != want {
			t.Errorf("run %d, %s: %d answers, %q", i, run.Situation, len(run.Answers), run.Problem)
		}
	}
}

func TestSettingsThatCannotBeTrustedAreSaidInEveryRun(t *testing.T) {
	t.Parallel()
	p, _ := fakePlan(t)
	body := "echo 'llama_context: n_ubatch = 9' >&2\nexec '" + fakeserver + `' "$@"`
	command, pids := script(t, body, p.Command[3:]...)
	p.Command, p.Cuts = command, []int{8}
	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	if len(got.Runs) != 6 {
		t.Fatalf("%d runs", len(got.Runs))
	}
	for _, run := range got.Runs {
		if !strings.Contains(run.Problem, "n_ubatch is there twice") {
			t.Errorf("%s: %q", run.Situation, run.Problem)
		}
	}
}
