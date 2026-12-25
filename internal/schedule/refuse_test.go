package schedule

// What Add refuses, and what a line does after a step that failed.

import (
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

func TestAddRefuses(t *testing.T) {
	m := tiny(t)
	good := Settings{Together: 8, Threads: 1}
	cases := map[string]struct {
		settings Settings
		request  Request
		says     string
	}{
		"one block too many": {good, Request{ID: 2, Question: []int{1, 2, 3}, Length: 5}, "it needs 4 blocks of 2 positions, there are 3"},
		"no tokens":          {good, Request{ID: 2, Length: 4}, "a question of 0 tokens"},
		"no length":          {good, Request{ID: 2, Question: []int{1}}, "length 0"},
		"length below 0":     {good, Request{ID: 2, Question: []int{1}, Length: -1}, "length -1"},
		"too long":           {good, Request{ID: 2, Question: []int{1}, Length: 256}, "the model has 256 positions"},
		"far too long":       {good, Request{ID: 2, Question: []int{1}, Length: int(^uint(0) >> 1)}, "the model has 256 positions"},
		"ID again":           {good, Request{ID: 1, Question: []int{1}, Length: 1}, "request 1 of 1 tokens and length 1: a request with this ID"},
		"nobody at once":     {Settings{Threads: 1}, Request{ID: 2, Question: []int{1}, Length: 1}, "0 requests at once"},
		"no threads":         {Settings{Together: 1}, Request{ID: 2, Question: []int{1}, Length: 1}, "0 threads"},
		"a token too high":   {good, Request{ID: 2, Question: []int{1, 2, 64}, Length: 1}, "token 64 at position 2: the model knows 64 tokens"},
		"a token below 0":    {good, Request{ID: 2, Question: []int{-1}, Length: 1}, "token -1 at position 0: the model knows 64 tokens"},
		"rows below 0":       {Settings{Together: 1, Rows: -1, Threads: 1}, Request{ID: 2, Question: []int{1}, Length: 1}, "-1 rows a step"},
	}
	for what, c := range cases {
		l := New(m, pool(2, 3), c.settings)
		before := 0
		if c.settings == good {
			// It needs every block, and is taken.
			if err := l.Add(Request{ID: 1, Question: []int{1, 2, 3}, Length: 4}); err != nil {
				t.Fatalf("%s: %v", what, err)
			}
			before = 1
		}
		if err := l.Add(c.request); err == nil || !strings.Contains(err.Error(), c.says) || l.Len() != before {
			t.Errorf("%s: %v with %d in line, want an error with %q", what, err, l.Len(), c.says)
		}
	}
}

// The longest answer that fits, and one token more.
func TestFits(t *testing.T) {
	if err := Fits([]int{0, 63}, 254, 256, 64); err != nil {
		t.Errorf("the longest answer: %v", err)
	}
	err := Fits([]int{0, 63}, 255, 256, 64)
	if err == nil || !strings.Contains(err.Error(), "2 tokens and 255 of the answer, the model has 256 positions") {
		t.Errorf("one token more: %v", err)
	}
}

// A refused request leaves the line, and the answers of those in it, as they
// were.
func TestRefusedLeavesTheOthers(t *testing.T) {
	m := tiny(t)
	l := New(m, pool(2, 8), Settings{Together: 8, Threads: 1})
	if err := l.Add(Request{ID: 1, Question: []int{1, 2, 3}, Length: 2}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Step(); err != nil {
		t.Fatal(err)
	}
	if err := l.Add(Request{ID: 2, Question: []int{5, 99}, Length: 2}); err == nil || l.Len() != 1 {
		t.Fatalf("%v with %d in line", err, l.Len())
	}
	var got []int
	for l.Len() > 0 {
		out, _, err := l.Step()
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range out {
			got = append(got, token.Token)
		}
	}
	if want := alone(t, m, []int{1, 2, 3}, 2).tokens; !slices.Equal(got, want) {
		t.Errorf("tokens %v, want %v", got, want)
	}
}

// After a step that failed, every call says so.
func failsForGood(t *testing.T, l *Line, says string) {
	t.Helper()
	out, parts, err := l.Step()
	if err == nil || !strings.Contains(err.Error(), says) || out != nil || parts != nil {
		t.Fatalf("Step gave %v, %v, %v; want only an error with %q", out, parts, err, says)
	}
	_, _, again := l.Step()
	added := l.Add(Request{ID: 9, Question: []int{1}, Length: 1})
	for _, err := range []error{again, added} {
		if err == nil || !strings.Contains(err.Error(), "failed") || !strings.Contains(err.Error(), says) {
			t.Errorf("after the error: %v, want one that says a step failed with %q", err, says)
		}
	}
}

func TestErrors(t *testing.T) {
	m := tiny(t)
	failsForGood(t, New(m, pool(2, 3), Settings{Together: 8, Threads: 1}), "empty line")

	// A pool made for another model: engine.Step refuses its blocks.
	narrow := New(m, memory.NewPool(engine.Tiny.Layers, 1, 2, 3), Settings{Together: 8, Threads: 1})
	if err := narrow.Add(Request{ID: 1, Question: []int{1}, Length: 1}); err != nil {
		t.Fatal(err)
	}
	failsForGood(t, narrow, "keys of 1 numbers")

	// A block that is held by somebody the line does not know: the books are
	// checked after every step.
	p := pool(2, 3)
	p.Take(&memory.Holder{}, p.Next(), nil)
	books := New(m, p, Settings{Together: 8, Threads: 1})
	if err := books.Add(Request{ID: 1, Question: []int{1}, Length: 2}); err != nil {
		t.Fatal(err)
	}
	failsForGood(t, books, "memory: block")
}
