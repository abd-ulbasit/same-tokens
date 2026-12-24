// This file holds what Model.BreakRule1 changes and what it leaves alone, seen
// from outside: tokens and fingerprints. If it were wrong, the switch could do
// nothing, or be on when nobody asked for it, and the check of the fingerprints
// would be trusted without ever having had something to catch.
package engine_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/answer"
	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

type tinyQuestion struct {
	Prompt []int `json:"prompt"`
	Answer []int `json:"answer"`
}

func read(t *testing.T, path string, into any) {
	t.Helper()
	text, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(text, into)
	}
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
}

// tiny loads the model anew and gives its six questions with their answers.
func tiny(t *testing.T) (*engine.Model, []tinyQuestion) {
	t.Helper()
	file, err := os.ReadFile("../../reference/tiny/model.safetensors")
	if err != nil {
		t.Fatal(err)
	}
	m, err := engine.Load(file, engine.Tiny)
	if err != nil {
		t.Fatal(err)
	}
	var tokens struct {
		Questions []tinyQuestion `json:"questions"`
	}
	read(t, "../../reference/tiny/tokens.json", &tokens)
	if len(tokens.Questions) != 6 {
		t.Fatalf("%d tiny questions, want 6", len(tokens.Questions))
	}
	return m, tokens.Questions
}

// rowsOf gives one row for each token, all with the blocks of one request.
func rowsOf(tokens []int) []engine.Row {
	p, held := pool(16, (len(tokens)+15)/16), &memory.Holder{}
	rows := make([]engine.Row, len(tokens))
	for position, token := range tokens {
		rows[position] = engine.Row{Token: token, Position: position, WantScores: true}
	}
	for range p.Blocks() {
		block := engine.Take(p, held)
		for i := range rows {
			rows[i].Blocks = append(rows[i].Blocks, block)
		}
	}
	return rows
}

// prints runs one step and gives the fingerprint of each row's scores.
func prints(t *testing.T, m *engine.Model, rows []engine.Row, threads int) []string {
	t.Helper()
	scores, err := m.Step(rows, threads)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(scores))
	for r := range scores {
		out[r] = answer.Fingerprint(scores[r])
	}
	return out
}

// generate answers one question: the question in one step, then each chosen
// token by itself.
func generate(t *testing.T, m *engine.Model, q tinyQuestion) (tokens []int, fingerprints []string) {
	t.Helper()
	rows := rowsOf(append(slices.Clone(q.Prompt), q.Answer...))
	next := rows[:len(q.Prompt)]
	for n := range q.Answer {
		scores, err := m.Step(next, 1)
		if err != nil {
			t.Fatal(err)
		}
		last := scores[len(scores)-1]
		tokens = append(tokens, answer.Best(last))
		fingerprints = append(fingerprints, answer.Fingerprint(last))
		at := len(q.Prompt) + n
		rows[at].Token = tokens[n]
		next = rows[at : at+1]
	}
	return tokens, fingerprints
}

// TestBreakRule1IsOffUntilSet: a loaded model meets the committed fingerprints.
// With the switch set it keeps the library's tokens, and misses the fingerprints
// of every question of four tokens or more. A shorter one never has four rows in
// a step, so all of its fingerprints stay.
func TestBreakRule1IsOffUntilSet(t *testing.T) {
	m, questions := tiny(t)
	if m.BreakRule1 {
		t.Fatal("a loaded model has BreakRule1 set")
	}
	var committed struct {
		Questions [][]string `json:"questions"`
	}
	read(t, "../answer/testdata/fingerprints.json", &committed)
	if len(committed.Questions) != len(questions) {
		t.Fatalf("committed fingerprints of %d questions, want %d", len(committed.Questions), len(questions))
	}
	short, long := 0, 0
	for i, q := range questions {
		want := committed.Questions[i]
		tokens, got := generate(t, m, q)
		if !slices.Equal(tokens, q.Answer) || !slices.Equal(got, want) {
			t.Errorf("question %d, not set: tokens or fingerprints are not the committed ones", i+1)
		}
		m.BreakRule1 = true
		tokens, got = generate(t, m, q)
		m.BreakRule1 = false
		if !slices.Equal(tokens, q.Answer) {
			t.Errorf("question %d, set: tokens %v, the library's are %v", i+1, tokens, q.Answer)
		}
		if len(q.Prompt) < 4 {
			short++
			if !slices.Equal(got, want) {
				t.Errorf("question %d, set: other fingerprints with %d rows in a step", i+1, len(q.Prompt))
			}
			continue
		}
		long++
		if got[0] == want[0] {
			t.Errorf("question %d, set: the committed fingerprint with %d rows in a step", i+1, len(q.Prompt))
		}
	}
	if short == 0 || long == 0 {
		t.Fatalf("%d short and %d long questions: both are needed", short, long)
	}
}

// TestBreakRule1AloneIsTheSame: one row in a step goes the same way on both paths.
func TestBreakRule1AloneIsTheSame(t *testing.T) {
	m, questions := tiny(t)
	for i, q := range questions {
		tokens := append(slices.Clone(q.Prompt), q.Answer...)
		safe, fast := rowsOf(tokens), rowsOf(tokens)
		for p := range tokens {
			m.BreakRule1 = false
			want := prints(t, m, safe[p:p+1], 1)[0]
			m.BreakRule1 = true
			if got := prints(t, m, fast[p:p+1], 1)[0]; got != want {
				t.Fatalf("question %d, position %d: %s on the fast path, %s on the safe one", i+1, p, got, want)
			}
		}
	}
}

// TestBreakRule1RowsOfFourRequests: each request has read its question alone, and
// then their last rows go in one step. Four rows that stand together have other
// bits than alone. One to three rows, and rows left over behind a group of four,
// do not.
func TestBreakRule1RowsOfFourRequests(t *testing.T) {
	m, questions := tiny(t)
	m.BreakRule1 = true
	var last []engine.Row
	var alone []string
	for _, q := range questions {
		rows := rowsOf(q.Prompt)
		var scores string
		for p := range rows {
			scores = prints(t, m, rows[p:p+1], 1)[0]
		}
		last, alone = append(last, rows[len(rows)-1]), append(alone, scores)
	}
	for n := 1; n <= len(last); n++ {
		for r, got := range prints(t, m, last[:n], 1) {
			inFour := r < n/4*4
			if (got != alone[r]) != inFour {
				t.Errorf("%d rows: row %d: other bits than alone: %v, want %v", n, r, got != alone[r], inFour)
			}
		}
	}
}

// TestBreakRule1SameBitsWithAnyThreads: threads share out the output numbers and
// never the groups of four, so the fast path too gives the same bits with any
// number of them.
func TestBreakRule1SameBitsWithAnyThreads(t *testing.T) {
	m, questions := tiny(t)
	m.BreakRule1 = true
	all := func(threads int) []string {
		var rows []engine.Row
		for _, q := range questions {
			rows = append(rows, rowsOf(q.Prompt)...)
		}
		return prints(t, m, rows, threads)
	}
	want := all(1)
	for threads := 2; threads <= 8; threads++ {
		if got := all(threads); !slices.Equal(got, want) {
			t.Errorf("%d threads: other bits than 1 thread", threads)
		}
	}
}
