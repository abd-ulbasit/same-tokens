package main

// price, through main's own way in, run in this process so that the load can be
// given.

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/gate"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/table"
)

// priceArgs is a command line of price for the fake of the engine.
func priceArgs(t *testing.T, b bench, more ...string) []string {
	t.Helper()
	b.write("three.json", three)
	b.engineScript("")
	args := []string{"price", "-server", "engine", "-o", b.path("price.json"), "-questions", b.path("three.json"),
		"-logs", b.path("logs"), "-length", "32", "-at-once", "4", "-memory", "64", "-switch=-break-rule-1"}
	// After the warm-up of 8 questions the three of a round must be served
	// together, all sixteen times.
	meeting := fake.Meeting{First: 1, Last: 16, After: 8, Size: 3, Late: 60 * time.Millisecond}
	return append(append(args, more...), "--", b.path("engine.sh"), "-meet", meeting.String(), "-threads", "1",
		"-state", b.folder, "-together", "8", "-blocks", "{memory}", "--port", "{port}")
}

// priced runs a command line with a load that is always the same.
func priced(args []string, load float64) result {
	var stdout, stderr bytes.Buffer
	code := sametokens(args, &stdout, &stderr, func() (float64, error) { return load, nil })
	return result{code, stdout.String(), stderr.String()}
}

func TestPriceWritesItsFileAndPrintsWhatTheJudgeMakesOfIt(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	got := priced(priceArgs(t, b), 0.5)
	kept, err := record.ReadPrice(bytes.NewReader(b.read("price.json")))
	if err != nil {
		t.Fatalf("%v\n%s", err, got.stderr)
	}
	paths := judge.PathPrice(kept)
	// The fake's times are not those of an engine, so the noise rule may refuse.
	if paths.Code != judge.Counts && paths.Code != judge.TooNoisy {
		t.Errorf("refused: %s, %s", paths.Code, paths.Refused)
	}
	// The tool looks for -threads before the run, the judge after it. They must
	// take the same commands.
	for _, command := range []string{"-threads 1", "-threads 16", "", "-threads", "-threads x", "-threads 0",
		"-threads 010", "-threads +1", "-threads=1", "--threads 1", "-threads 1 -threads 1", "-threads 1 --threads=2"} {
		changed := kept
		changed.Command = append([]string{"engine"}, strings.Fields(command)...)
		refusedByJudge := judge.PathPrice(changed).Code == judge.NoSettings
		if err := checkThreads(changed.Command); (err != nil) != refusedByJudge {
			t.Errorf("%q: the judge refuses it %v, the tool says %v", command, refusedByJudge, err)
		}
	}
	var words bytes.Buffer
	if err := table.Price(&words, kept, paths); err != nil {
		t.Fatal(err)
	}
	code := 0
	if paths.Code != judge.Counts {
		code = 1
	}
	if got.code != code || got.stdout != words.String() {
		t.Errorf("code %d, printed %q\nwant %d and %q", got.code, got.stdout, code, words.String())
	}
	if kept.QuestionsSHA256 != sum(b.read("three.json")) || !strings.Contains(got.stderr, "starts 16 engines") {
		t.Errorf("sum %q, said:\n%s", kept.QuestionsSHA256, got.stderr)
	}
	shownAsPrinted(t, b, got)
	// A price stands under no table.
	want(t, priced([]string{"show", "-speed", b.path("price.json"), b.path("price.json")}, 0),
		exitFailed, "", "-speed goes under a table")
}

// shownAsPrinted wants "show" of the price file to give what "price" gave: the
// same bytes and the same code.
func shownAsPrinted(t *testing.T, b bench, printed result) {
	t.Helper()
	shown := priced([]string{"show", b.path("price.json")}, 0)
	if shown.code != printed.code || shown.stdout != printed.stdout || shown.stderr != "" {
		t.Errorf("show: code %d, %q, said %q\nprice: code %d, %q",
			shown.code, shown.stdout, shown.stderr, printed.code, printed.stdout)
	}
	gateTakes(t, b.read("price.json"), shown.stdout)
}

// gateTakes wants the gate to make of the price file the very bytes that "show"
// prints: a price.txt that somebody saved from it must pass.
func gateTakes(t *testing.T, price []byte, shown string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "engine-runner")
	err := errors.Join(os.Mkdir(dir, 0o700), os.WriteFile(filepath.Join(dir, "price.json"), price, 0o600),
		os.WriteFile(filepath.Join(dir, "price.txt"), []byte(shown), 0o600))
	if err == nil {
		err = gate.Tables(dir)
	}
	if err != nil {
		t.Errorf("the gate and \"show\" differ: %v", err)
	}
}

// A machine that is busy gets no engine and no file, and the tool ends with 2.
func TestPriceOnABusyMachine(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	got := priced(priceArgs(t, b), 7)
	want(t, got, exitFailed, "", "the load is 7.00")
	if left := append(b.filesLike("price.json"), b.filesLike("pids")...); len(left) != 0 || got.stdout != "" {
		t.Errorf("files %v, printed %q", left, got.stdout)
	}
}

func TestPriceSaysWhyItsRoundsStopped(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	args := priceArgs(t, b)
	// The second engine ends at once.
	b.engineScript("[ $(wc -l <pids) -eq 2 ] && exit 3")
	got := priced(args, 0)
	want(t, got, exitRefused, "REFUSED", "round 2: ")
	// Under the refused price, in the same output: the judge's words alone name
	// the number of engines.
	at := strings.Index(got.stdout, "REFUSED")
	if at < 0 || !strings.Contains(got.stdout[at:], "\nsametokens: round 2: ") || !strings.Contains(got.stdout[at:], "the server ended") {
		t.Errorf("printed:\n%s", got.stdout)
	}
	if n := len(strings.Fields(string(b.read("pids")))); n != 2 {
		t.Errorf("%d engines started", n)
	}
	shownAsPrinted(t, b, got)
}

// A file of neither kind gets both reasons, and nothing on standard output.
func TestShowOfAnUnknownFile(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.write("junk.json", "{\"Format\":1}\n")
	got := priced([]string{"show", b.path("junk.json")}, 0)
	want(t, got, exitFailed, "", "reading the results file")
	if !strings.Contains(got.stderr, "reading the price file") || got.stdout != "" {
		t.Errorf("said %q, printed %q", got.stderr, got.stdout)
	}
	want(t, priced([]string{"show", b.path("not-there.json")}, 0), exitFailed, "", "not-there.json")
}

// What the judge would refuse after sixteen engines is said before the first.
func TestPriceThatIsSureToBeRefusedStartsNothing(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	good := priceArgs(t, b)
	at := slices.Index(good, "-threads")
	without := slices.Concat(good[:at], good[at+2:])
	for name, c := range map[string]struct {
		says string
		args []string
	}{
		"no -threads":        {"-threads", without},
		"-threads 0":         {"-threads", slices.Concat(good[:at+1], []string{"0"}, good[at+2:])},
		"-threads twice":     {"-threads", slices.Concat(good, []string{"-threads", "1"})},
		"-threads=1":         {"-threads", slices.Concat(without, []string{"-threads=1"})},
		"another switch":     {`"-fast", it must be "-break-rule-1"`, slices.Concat(good[:1], []string{"-switch=-fast"}, good[1:at])},
		"the switch in both": {`the command holds "--break-rule-1"`, slices.Concat(good, []string{"--break-rule-1"})},
	} {
		args := c.args
		if name == "another switch" { // before --, and the command as it was
			args = slices.Clone(good)
			args[slices.Index(args, "-switch=-break-rule-1")] = "-switch=-fast"
		}
		got := priced(args, 0)
		if got.code != exitFailed || !strings.Contains(got.stderr, c.says) {
			t.Errorf("%s: code %d, want %q in:\n%s", name, got.code, c.says, got.stderr)
		}
		if left := append(b.filesLike("price.json"), b.filesLike("pids")...); len(left) != 0 {
			t.Fatalf("%s: %v", name, left)
		}
	}
}

// Two questions that begin with the same block would refuse every row. The
// questions of the other servers have such; those made for our engine do not.
func TestQuestionsThatShareABlockStartNothing(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.engineScript("")
	run := func(questions string) result {
		return priced([]string{"run", "-server", "engine", "-o", b.path("out.json"), "-questions", questions,
			"-logs", b.path("logs"), "-memory", "256", "-low-memory", "80",
			"--", b.path("engine.sh"), "--port", "{port}", "-blocks", "{memory}"}, 0)
	}
	got := run("../../questions/48.json")
	want(t, got, exitFailed, "", "questions 9 and 25 begin with the same 16 tokens")
	if left := append(b.filesLike("out.json"), b.filesLike("pids")...); len(left) != 0 {
		t.Errorf("files %v", left)
	}
	for n, shared := range map[int]bool{15: false, 16: true} {
		asked := [][]int{append(slices.Repeat([]int{5}, n), 1), append(slices.Repeat([]int{5}, n), 2)}
		if err := checkBeginnings(asked); (err != nil) != shared {
			t.Errorf("%d tokens shared: %v", n, err)
		}
	}
	// A question of one whole block has one to be found.
	whole := slices.Repeat([]int{5}, 16)
	if err := checkBeginnings([][]int{whole, whole}); err == nil {
		t.Error("two questions of 16 tokens that are alike are let through")
	}
	apart, err := readQuestions("../../questions/48-apart.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkBeginnings(apart.tokens); err != nil {
		t.Error(err)
	}
}

func TestPriceFlags(t *testing.T) {
	base := []string{"-server", "engine", "-o", "p", "-memory", "256", "-switch=-break-rule-1"}
	with := func(more ...string) []string { return append(slices.Concat(base, more), "--", "x") }
	o, err := parseOptions("price", with())
	if err != nil || o.plan.Length != 64 || o.plan.AtOnce != 8 || o.fastSwitch != "-break-rule-1" || !o.plan.Kind.Fresh {
		t.Errorf("%+v, %v", o, err)
	}
	for says, args := range map[string][]string{
		"-server engine is needed": {"-o", "p", "-memory", "256", "-switch=x", "--", "x"},
		"-switch=ARGUMENT":         with("-switch="),
		"-memory is needed":        with("-memory", "0"),
		"not defined: -limit":      with("-limit", "1"),
		"not defined: -cuts":       with("-cuts", "8"),
		"not defined: -low-memory": with("-low-memory", "8"),
	} {
		if _, err := parseOptions("price", args); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("want %q: %v", says, err)
		}
	}
}
