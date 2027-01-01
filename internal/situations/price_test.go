package situations

// The rounds of the price, seen from the fake engine's side: what it was started
// with, what it was asked and in which order.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// started counts the servers a script has started so far.
func started(pids string) int {
	text, err := os.ReadFile(pids)
	if err != nil {
		return 0
	}
	return len(strings.Fields(string(text)))
}

// pricePlan has 10 questions, so that the warm-up's 8 differ from all of them.
// The first token of each tells it apart.
func pricePlan(t *testing.T, more ...string) (p Plan, pids string) {
	t.Helper()
	p, pids = quickPlan(t, append([]string{"-threads", "1"}, more...)...)
	// Short answers: the order of the questions is what these tests are about.
	p.Length, p.Questions = 8, nil
	for i := range 10 {
		p.Questions = append(p.Questions, []int{100 + i, 7})
	}
	return p, pids
}

// askedIn are the questions in a server's log, by their first token, in groups
// that a reading of the state ends. A group is sorted: requests sent together
// arrive in any order.
func askedIn(t *testing.T, log string) (groups [][]int) {
	t.Helper()
	text, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	var group []int
	for line := range strings.Lines(string(text)) {
		word, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch word {
		case "asked":
			first, err := strconv.Atoi(rest)
			if err != nil {
				t.Fatal(err)
			}
			group = append(group, first)
		case "state":
			if len(group) > 0 {
				slices.Sort(group)
				groups, group = append(groups, group), nil
			}
		}
	}
	if len(group) > 0 {
		t.Errorf("%s: questions %v with no reading after them", log, group)
	}
	return groups
}

// timedPart is how long the engine saw between the reading of its counters
// before the timed questions and the one after them.
func timedPart(t *testing.T, log string) time.Duration {
	t.Helper()
	text, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	var last, before int64
	groups, asking := 0, false
	for line := range strings.Lines(string(text)) {
		word, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch word {
		case "asked":
			if !asking {
				groups, asking, before = groups+1, true, last
			}
		case "state":
			if last, err = strconv.ParseInt(rest, 10, 64); err != nil {
				t.Fatal(err)
			}
			if asking && groups == 2 {
				return time.Duration(last - before)
			}
			asking = false
		}
	}
	t.Fatalf("%s: no timed part", log)
	return 0
}

func TestThePriceTimesSixteenRoundsEachOnANewEngine(t *testing.T) {
	t.Parallel()
	// The first warm-up of the first engine takes a second.
	// Of the 10 questions after the 8 of a warm-up, 4 are asked at once: they meet
	// twice. Then the last 2 may be served alone, and the judge still counts it.
	p, pids := pricePlan(t, "-slow-first", "1s",
		"-meet", fake.Meeting{First: 1, Last: 16, After: 8, Size: 4, Again: 1}.String())
	var sawAtLoad []int
	load := func() (float64, error) {
		sawAtLoad = append(sawAtLoad, started(pids))
		return 1.99 - float64(len(sawAtLoad))/100, nil
	}
	got, err := Price(context.Background(), p, "-break-rule-1", load)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	const S, F = false, true
	order := []bool{S, F, F, S, S, F, F, S, S, F, F, S, S, F, F, S}
	if len(got.Rounds) != 16 || len(got.Servers) != 16 || started(pids) != 16 {
		t.Fatalf("%d rounds, %d servers, %d started", len(got.Rounds), len(got.Servers), started(pids))
	}
	// Before round i starts its engine, i engines had been started.
	for i, saw := range sawAtLoad {
		if saw != i {
			t.Errorf("load %d was read after %d starts", i+1, saw)
		}
	}
	if len(sawAtLoad) != 16 {
		t.Errorf("the load was read %d times", len(sawAtLoad))
	}
	warm := []int{100, 101, 102, 103, 104, 105, 106, 107}
	all := append(slices.Clone(warm), 108, 109)
	for i, round := range got.Rounds {
		log := filepath.Join(p.Logs, fmt.Sprintf("server-%d.log", i+1))
		if groups := askedIn(t, log); len(groups) != 2 || !slices.Equal(groups[0], warm) || !slices.Equal(groups[1], all) {
			t.Errorf("round %d was asked %v", i+1, groups)
		}
		text, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		times := 0
		if order[i] {
			times = 1
		}
		if n := strings.Count(string(text), `"-break-rule-1"`); n != times {
			t.Errorf("round %d was started with the switch %d times, want %d", i+1, n, times)
		}
		if round.Fast != order[i] || round.Run.Load != 1.99-float64(i+1)/100 || round.Run.Problem != "" ||
			round.Run.Before.Start != got.Servers[i].Start {
			t.Errorf("round %d: fast %v, load %v, problem %q", i+1, round.Fast, round.Run.Load, round.Run.Problem)
		}
	}
	// The clock covers the timed questions alone: with the warm-up in it, round 1
	// would hold that second and be longer than what lies around the questions.
	around := timedPart(t, filepath.Join(p.Logs, "server-1.log"))
	if took := got.Rounds[0].Run.Seconds; took <= 0 || took > around.Seconds() {
		t.Errorf("round 1 took %v s, the engine saw %v around its questions", took, around)
	}
	if got.Switch != "-break-rule-1" || slices.Contains(got.Command, got.Switch) || got.Speaks != "engine" {
		t.Errorf("switch %q, command %q, speaks %q", got.Switch, got.Command, got.Speaks)
	}
	// The fake's times are not those of an engine, so the noise rule may refuse;
	// every rule before it must pass.
	if paths := judge.PathPrice(got); paths.Code != judge.Counts && paths.Code != judge.TooNoisy {
		t.Errorf("the judge refuses: %s, %s", paths.Code, paths.Refused)
	}
	if err := record.WritePrice(io.Discard, got); err != nil {
		t.Error(err)
	}
}

// The file says the switch that the fast rounds were given, whatever it is.
func TestTheSwitchIsTheOneGiven(t *testing.T) {
	t.Parallel()
	const given = "-break-rule-1=true"
	p, pids := pricePlan(t)
	got, err := Price(context.Background(), p, given, func() (float64, error) {
		if started(pids) == 2 {
			return 0, errors.New("enough")
		}
		return 0.5, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	for round, with := range []bool{false, true} {
		text, err := os.ReadFile(filepath.Join(p.Logs, fmt.Sprintf("server-%d.log", round+1)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(text), `"`+given+`"`) != with {
			t.Errorf("round %d: given the switch %v, want %v", round+1, !with, with)
		}
	}
	if got.Switch != given {
		t.Errorf("switch %q, want %q", got.Switch, given)
	}
}

func TestABusyMachineStartsNothing(t *testing.T) {
	t.Parallel()
	unreadable := errors.New("no load here")
	for name, c := range map[string]struct {
		load float64
		err  error
		says string
	}{
		"a load of 2":  {load: 2, says: "the load is 2.00"},
		"not a number": {load: math.NaN(), says: "the load is NaN"},
		"not readable": {err: unreadable, says: "no load here"},
	} {
		p, pids := pricePlan(t)
		_, err := Price(context.Background(), p, "-break-rule-1", func() (float64, error) { return c.load, c.err })
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
		if _, statErr := os.Stat(p.Logs); statErr == nil || started(pids) != 0 {
			t.Errorf("%s: %d servers were started", name, started(pids))
		}
	}
}

// failedAt wants the rounds before the failed one whole, its problem, no engine
// after it and none left.
func failedAt(t *testing.T, got record.Price, pids string, failed int, problem string) {
	t.Helper()
	noneLeft(t, pids)
	if len(got.Rounds) != 16 || started(pids) != failed {
		t.Fatalf("%d rounds, %d engines started", len(got.Rounds), started(pids))
	}
	for i, round := range got.Rounds {
		want := ""
		switch {
		case i+1 == failed:
			want = problem
		case i+1 > failed:
			want = fmt.Sprintf("not run: round %d could not be measured", failed)
		}
		if said := round.Run.Problem; (want == "") != (said == "") || !strings.Contains(said, want) {
			t.Errorf("round %d: %q, want %q", i+1, said, want)
		}
	}
	if paths := judge.PathPrice(got); paths.Code == judge.Counts {
		t.Error("the judge counts it")
	}
}

func TestARoundThatFailsEndsThePrice(t *testing.T) {
	t.Parallel()
	quiet := func() (float64, error) { return 0.5, nil }
	for name, c := range map[string]struct{ third, problem string }{
		"the engine ends at once": {"exit 3", "the server ended"},
		// Its engine is running when the round fails, and is stopped. One block
		// holds no question with its answer of 32 tokens.
		"a question is refused": {`set -- "$@" -blocks 1`, "there are 1"},
	} {
		p, pids := pricePlan(t)
		marks := filepath.Join(t.TempDir(), "starts")
		body := fmt.Sprintf("echo >>'%s'\n[ $(wc -l <'%s') -eq 3 ] && %s\n%s=%s exec '%s' \"$@\"",
			marks, marks, c.third, asServer, quickEngine, os.Args[0])
		p.Command, pids = script(t, body, p.Command[3:]...)
		p.Length = 32
		got, err := Price(context.Background(), p, "-break-rule-1", quiet)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		failedAt(t, got, pids, 3, c.problem)
	}
}

// A load that cannot be read later, and a cancel, end it too.
func TestAPriceEndsWithItsLoadOrItsContext(t *testing.T) {
	t.Parallel()
	p, pids := pricePlan(t)
	got, err := Price(context.Background(), p, "-break-rule-1", func() (float64, error) {
		if started(pids) == 2 {
			return 0, errors.New("no load here")
		}
		return 0.5, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	if started(pids) != 2 || got.Rounds[2].Run.Problem != "no load here" ||
		!strings.Contains(got.Rounds[3].Run.Problem, "round 3 could not") {
		t.Errorf("%d engines, round 3 %q, round 4 %q", started(pids), got.Rounds[2].Run.Problem, got.Rounds[3].Run.Problem)
	}
	p, pids = pricePlan(t)
	ctx, cancel := context.WithCancel(context.Background())
	_, err = Price(ctx, p, "-break-rule-1", func() (float64, error) {
		if started(pids) == 1 {
			cancel()
		}
		return 0.5, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	noneLeft(t, pids)
}

func TestAPriceThatCannotBeMeasuredIsRefused(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*Plan){
		"no questions":              func(p *Plan) { p.Questions = nil },
		"no length":                 func(p *Plan) { p.Length = 0 },
		"no time to start":          func(p *Plan) { p.StartLimit = 0 },
		"no program":                func(p *Plan) { p.Command = []string{"no-such-program", "{port}"} },
		"a log folder file":         func(p *Plan) { p.Logs = filepath.Join(p.Command[0], "logs") },
		"a server that never comes": func(p *Plan) { p.Command = []string{"false", "{port}"} },
	} {
		p, _ := pricePlan(t)
		change(&p)
		if _, err := Price(context.Background(), p, "-break-rule-1", func() (float64, error) { return 0, nil }); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
