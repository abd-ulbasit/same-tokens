package schedule

// What the tests of the line share: the tiny model, "alone", and a run of a line
// that holds every answer against it.

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/answer"
	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

func tiny(t testing.TB) *engine.Model {
	t.Helper()
	m, err := engine.Load("../../reference/tiny/model.safetensors", engine.Tiny)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func pool(positions, blocks int) *memory.Pool {
	s := engine.Tiny
	return memory.NewPool(s.Layers, s.Keys*s.HeadWidth, positions, blocks)
}

func readJSON(t testing.TB, path string, into any) {
	t.Helper()
	text, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(text, into)
	}
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
}

type question struct{ Prompt, Answer []int }

// tinyQuestions gives the six committed questions of the tiny model with their 24
// answer tokens, from the library.
func tinyQuestions(t testing.TB) []question {
	t.Helper()
	var file struct{ Questions []question }
	readJSON(t, "../../reference/tiny/tokens.json", &file)
	if len(file.Questions) != 6 {
		t.Fatalf("%d tiny questions, want 6", len(file.Questions))
	}
	return file.Questions
}

// tokens gives n token numbers of the tiny model, other ones for another start.
func tokens(start, n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = (start + 7*i) % engine.Tiny.Vocabulary
	}
	return out
}

// alone is aloneAs at temperature 0.
func alone(t testing.TB, m *engine.Model, question []int, length int) answered {
	t.Helper()
	return aloneAs(t, m, Request{Question: question, Length: length})
}

// aloneAs answers one request by engine.Step, one row at a time, in one block
// that holds all of it: no line, no sharing, nothing pushed out.
func aloneAs(t testing.TB, m *engine.Model, r Request) (out answered) {
	t.Helper()
	question, length := r.Question, r.Length
	known := slices.Clone(question)
	p, held := pool(len(question)+length, 1), &memory.Holder{}
	p.Take(held, p.Next(), nil)
	for position := 0; position < len(question)+length-1; position++ {
		scores, err := m.Step([]engine.Row{{Token: known[position], Position: position,
			Blocks: held.Blocks, WantScores: position == len(known)-1}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if scores[0] != nil {
			known = append(known, answer.Choose(scores[0], r.Temperature, r.Seed, len(known)))
			out.tokens = append(out.tokens, known[len(known)-1])
			out.fingerprints = append(out.fingerprints, answer.Fingerprint(scores[0]))
		}
	}
	return out
}

type answered struct {
	tokens       []int
	fingerprints []string
}

// seen is what a run of a line gave.
type seen struct {
	steps   [][]Part
	answers map[int]*answered
	// Worked out from the parts alone: blocks jumped over that the request had
	// not calculated, and times it went back, of those after its first token.
	shared, pushed, pushedInAnswer int
	lost                           int // Line.Pushed at the end
}

// run adds all requests at once, steps until the line is empty, and holds every
// answer against alone. All blocks must be free at the end.
func run(t testing.TB, m *engine.Model, p *memory.Pool, s Settings, requests []Request) seen {
	t.Helper()
	l := New(m, p, s)
	// Before the line sees the questions: it must not be able to change them.
	wants := map[int]answered{}
	for _, r := range requests {
		wants[r.ID] = aloneAs(t, m, r)
	}
	for _, r := range requests {
		if err := l.Add(r); err != nil {
			t.Fatal(err)
		}
	}
	got := seen{answers: map[int]*answered{}}
	read, ended := map[int]int{}, map[int]bool{}
	for l.Len() > 0 {
		if len(got.steps) > 10000 {
			t.Fatalf("%d steps and %d requests are still in the line", len(got.steps), l.Len())
		}
		out, parts, err := l.Step()
		if err != nil {
			t.Fatalf("step %d: %v", len(got.steps)+1, err)
		}
		got.steps = append(got.steps, parts)
		for _, part := range parts {
			got.count(p.Positions(), part, read)
		}
		for _, token := range out {
			a := got.answers[token.ID]
			if a == nil {
				a = &answered{}
				got.answers[token.ID] = a
			}
			a.tokens = append(a.tokens, token.Token)
			a.fingerprints = append(a.fingerprints, token.Fingerprint)
			ended[token.ID] = token.Last
		}
	}
	got.lost = l.Pushed
	for _, r := range requests {
		want := wants[r.ID]
		if a := got.answers[r.ID]; a == nil || !reflect.DeepEqual(*a, want) || !ended[r.ID] {
			t.Errorf("request %d: %+v, last %v; alone %+v", r.ID, a, ended[r.ID], want)
		}
	}
	if p.Free() != p.Blocks() || p.Check(nil) != nil {
		t.Errorf("%d of %d blocks free at the end, %v", p.Free(), p.Blocks(), p.Check(nil))
	}
	return got
}

func (s *seen) count(size int, part Part, read map[int]int) {
	switch before := read[part.ID]; {
	case part.Position > before:
		s.shared += (part.Position - before) / size
	case part.Position < before:
		s.pushed++
		if s.answers[part.ID] != nil {
			s.pushedInAnswer++
		}
	}
	read[part.ID] = part.Position + part.Rows
}

func requests(length int, questions ...[]int) []Request {
	var out []Request
	for i, q := range questions {
		out = append(out, Request{ID: i + 1, Question: q, Length: length})
	}
	return out
}

func sameSteps(t *testing.T, got, want [][]Part) {
	t.Helper()
	for i := range max(len(got), len(want)) {
		if i >= len(got) || i >= len(want) || !slices.Equal(got[i], want[i]) {
			t.Fatalf("step %d of %d, want %d steps:\ngot  %v\nwant %v", i+1, len(got), len(want), got, want)
		}
	}
}
