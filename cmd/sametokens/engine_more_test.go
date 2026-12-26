package main

// The lines of the table that are not a lie with fixed numbers: the fast path
// under the name of the safe one, a file of questions that makes a kept block
// possible, and the codes of the judge that the tool never reaches because
// package own stops the answer before it.

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/own"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The table counts and shows changed scores. That the gate then fails is for the
// gate's own tests. Which scores differ depends on how many requests shared a
// step, so only that some do is asked of the rows asked together.
func TestEngineThatSaysSafe(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	got := b.runEngine(six, nil, append([]string{"-lie", "says-safe"}, held(engineAnswer)...))
	want(t, got, 0, "\nPath: safe: ", "")
	for _, row := range judge.Table(readRecord(t, b, "out.json")) {
		together := row.Name == record.Together
		if row.Code != judge.Counts || row.Changed != 0 || row.Name == record.AloneAgain && row.OtherScores != 0 ||
			together && row.OtherScores == 0 {
			t.Errorf("row %q: %+v", rowName(row), row)
		}
		printedEngine(t, got.stdout, row)
	}
}

// answerOf is what the honest fake answers to a question.
func answerOf(t *testing.T, question []int, length int) []int {
	t.Helper()
	engine, err := fake.NewEngine(fake.EngineOptions{Together: 1, Blocks: 8, State: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(engine)
	defer web.Close()
	got, err := own.Kind.New(web.Listener.Addr().(*net.TCPAddr).Port).Ask(t.Context(), question, length)
	if err != nil {
		t.Fatal(err)
	}
	return got.Tokens
}

// No server lies here: the second question is what the first continues. So the
// engine that is killed while it answers the second had answered a request that
// begins with the same 16 tokens. "too little memory" must then be refused too:
// the two answers begin alike, and there a request may find blocks again.
// The questions are so short that no run can really share a block: at most 16
// tokens are known when a continued request of the second looks for one.
func TestEngineQuestionsWithTheSameBeginning(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	second := []int{11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22}
	first := slices.Concat(second, answerOf(t, second, 2))
	questions, err := json.Marshal(map[string]any{"model": "fake", "commit": "0", "questions": []map[string]any{
		{"number": 1, "text": "a", "tokens": first}, {"number": 2, "text": "b", "tokens": second},
		// A third one, so that requests which start some milliseconds apart still
		// write 2 tokens a step or more.
		{"number": 3, "text": "c", "tokens": []int{31, 32, 33}}}})
	if err != nil {
		t.Fatal(err)
	}
	const cut = 4 // with the 12 tokens of the second question: one block
	got := b.runEngine(string(questions), []string{"-cuts", "4"}, held(engineAnswer))
	if got.stdout == "" {
		t.Fatalf("no table, code %d\n%s", got.code, got.stderr)
	}
	expect := engineEntry{each: map[string]engineRow{
		"too little memory": engineRefused(judge.Cached, "questions 1 and 2, with their answers, begin"),
		"killed":            engineRefused(judge.Cached, "had answered a request that begins")}}.expected(3)
	for i := range expect {
		if expect[i].Cut != 0 {
			expect[i].Cut = cut
		}
	}
	holdRows(t, got, judge.Table(readRecord(t, b, "out.json")), expect)
}

// The run of an honest engine, changed by hand as each lie of the table would
// have changed it, and judged by "show". One row is refused and the others count.
func TestEngineFileChangedByHand(t *testing.T) {
	t.Parallel()
	b, got := runEngineLie(t, "none", engineEntry{})
	want(t, got, 0, "3 questions", "")
	honest := b.read("out.json")
	for name, c := range map[string]struct {
		code   judge.Code
		says   string
		change func(a *record.Answer)
	}{
		"no-scores":   {judge.NoScores, "not one fingerprint", func(a *record.Answer) { a.Scores[3] = "" }},
		"short-score": {judge.NoScores, "not one fingerprint", func(a *record.Answer) { a.Scores[3] = a.Scores[3][:15] }},
		"other-mark":  {judge.OtherEngine, "carries the start mark", func(a *record.Answer) { a.Start = "FAKEOTHERMARK000" }},
		"short": {judge.WrongLength, "95 new tokens, want 96", func(a *record.Answer) {
			a.Tokens, a.Scores = a.Tokens[:engineAnswer-1], a.Scores[:engineAnswer-1]
		}},
		"long": {judge.WrongLength, "97 new tokens, want 96", func(a *record.Answer) {
			a.Tokens, a.Scores = append(a.Tokens, 1), append(a.Scores, a.Scores[0])
		}},
		"loses-stream-token": {judge.WrongLength, "95 new tokens, want 96", func(a *record.Answer) {
			a.Tokens, a.Scores = slices.Delete(a.Tokens, 1, 2), slices.Delete(a.Scores, 1, 2)
		}},
	} {
		r, err := record.Read(bytes.NewReader(honest))
		if err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(r.Runs, func(run record.Run) bool { return run.Situation == record.Together })
		c.change(&r.Runs[at].Answers[1])
		var changed bytes.Buffer
		if err := record.Write(&changed, r); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b.write(name+".json", changed.String())
		shown := b.call("show", b.path(name+".json"))
		expect := engineEntry{each: map[string]engineRow{"together, run 1": engineRefused(c.code, c.says)}}.expected(3)
		t.Run(name, func(t *testing.T) { holdRows(t, shown, judge.Table(r), expect) })
	}
}

// Through the tool a server that lacks a counter is one that never gets ready,
// and the tool does not say why. So the reason is asked of package own, which
// stops it.
func TestEngineWithoutACounter(t *testing.T) {
	t.Parallel()
	engine, err := fake.NewEngine(fake.EngineOptions{Lie: "no-counter", Together: 1, Blocks: 8, State: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(engine)
	defer web.Close()
	_, err = own.Kind.New(web.Listener.Addr().(*net.TCPAddr).Port).Counters(t.Context())
	if err == nil || !strings.Contains(err.Error(), "pushed") {
		t.Errorf("want the missing counter named, got %v", err)
	}
}
