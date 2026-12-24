package answer

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

type question struct {
	Prompt []int `json:"prompt"`
	Answer []int `json:"answer"`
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

// tiny gives the made-up model and its six questions with their 24 answer tokens.
func tiny(t testing.TB) (*engine.Model, []question) {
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
		Questions []question `json:"questions"`
	}
	readJSON(t, "../../reference/tiny/tokens.json", &tokens)
	if len(tokens.Questions) != 6 {
		t.Fatalf("%d tiny questions, want 6", len(tokens.Questions))
	}
	return m, tokens.Questions
}

func pool(positions, limit int) *memory.Pool {
	s := engine.Tiny
	return &memory.Pool{Layers: s.Layers, Width: s.Keys * s.HeadWidth, Positions: positions, Limit: limit}
}

// allBack fails if the pool cannot hand out every one of its blocks.
func allBack(t *testing.T, p *memory.Pool) {
	t.Helper()
	for i := range p.Limit {
		if p.Take() == nil {
			t.Fatalf("only %d of %d blocks were given back", i, p.Limit)
		}
	}
}

// ends are the positions the reference has layer values of: the end of the
// question and the last one read.
func ends(q question) []int { return []int{len(q.Prompt) - 1, len(q.Prompt) + len(q.Answer) - 2} }

func TestTokens(t *testing.T) {
	m, questions := tiny(t)
	for i, q := range questions {
		p := pool(16, 5)
		got, err := Run(m, p, q.Prompt, Settings{Length: len(q.Answer), Threads: 1})
		if err != nil {
			t.Fatalf("question %d: %v", i+1, err)
		}
		if !slices.Equal(got.Tokens, q.Answer) {
			t.Errorf("question %d: tokens %v, want %v", i+1, got.Tokens, q.Answer)
		}
		if len(got.Fingerprints) != len(got.Tokens) {
			t.Errorf("question %d: %d fingerprints", i+1, len(got.Fingerprints))
		}
		if got.LargestStep != len(q.Prompt) {
			t.Errorf("question %d: largest step %d, want the question's %d rows", i+1, got.LargestStep, len(q.Prompt))
		}
		if got.First <= 0 || got.Last < got.First {
			t.Errorf("question %d: first token after %g s, last after %g s", i+1, got.First, got.Last)
		}
		allBack(t, p)
	}
}

// TestLayerValues: the values of both positions are the reference's, line by line.
func TestLayerValues(t *testing.T) {
	var want struct {
		Tolerance float64         `json:"tolerance"`
		Values    []report.Values `json:"values"`
	}
	readJSON(t, "../../reference/tiny/values.json", &want)
	m, questions := tiny(t)
	var got []report.Values
	for i, q := range questions {
		result, err := Run(m, pool(16, 5), q.Prompt, Settings{Length: len(q.Answer), Threads: 1, Watch: ends(q)})
		if err != nil {
			t.Fatalf("question %d: %v", i+1, err)
		}
		for _, v := range result.Values {
			if v.Question != 0 {
				t.Fatalf("Run does not know its question's number, and says %d", v.Question)
			}
			v.Question = i + 1
			got = append(got, v)
		}
	}
	if want.Tolerance != 0.000005 || len(got) != len(want.Values) {
		t.Fatalf("%d lines at tolerance %g, the reference has %d", len(got), want.Tolerance, len(want.Values))
	}
	for i, w := range want.Values {
		compare(t, w, got[i], want.Tolerance)
	}
}

func compare(t *testing.T, want, got report.Values, tolerance float64) {
	t.Helper()
	g := got
	g.Numbers, g.Largest = want.Numbers, want.Largest
	if !reflect.DeepEqual(g, want) || len(got.Numbers) != len(want.Numbers) {
		t.Fatalf("line of question %d, position %d, layer %d, %s: got question %d, position %d, layer %d, %s, every %d",
			want.Question, want.Position, want.Layer, want.Part, got.Question, got.Position, got.Layer, got.Part, got.Every)
	}
	numbers := append(slices.Clone(got.Numbers), got.Largest)
	for i, w := range append(slices.Clone(want.Numbers), want.Largest) {
		if off := math.Abs(float64(numbers[i])-float64(w)) / float64(want.Largest); !(off <= tolerance) {
			t.Fatalf("question %d, position %d, layer %d, %s: number %d (the last is largest) is %g, want %g",
				want.Question, want.Position, want.Layer, want.Part, i, numbers[i], w)
		}
	}
}

// TestSameInAnyPieces: how the question is cut, how large the blocks are and how
// many threads work change no token, no fingerprint and no layer value.
func TestSameInAnyPieces(t *testing.T) {
	m, questions := tiny(t)
	type way struct{ piece, size, threads int }
	var ways []way
	for _, piece := range []int{1, 3, 7, 0} {
		for _, size := range []int{1, 3, 16} {
			ways = append(ways, way{piece, size, 1})
		}
	}
	for threads := 2; threads <= 8; threads++ {
		ways = append(ways, way{7, 3, threads})
	}
	for i, q := range questions {
		var first Result
		for n, w := range ways {
			p := pool(w.size, 256)
			got, err := Run(m, p, q.Prompt, Settings{
				Length: len(q.Answer), Threads: w.threads, Piece: w.piece, Watch: ends(q),
			})
			if err != nil {
				t.Fatalf("question %d, %+v: %v", i+1, w, err)
			}
			allBack(t, p)
			largest := len(q.Prompt)
			if w.piece > 0 {
				largest = min(w.piece, largest)
			}
			if got.LargestStep != largest {
				t.Errorf("question %d, %+v: largest step %d, want %d", i+1, w, got.LargestStep, largest)
			}
			if n == 0 {
				first = got
				continue
			}
			if !slices.Equal(got.Tokens, first.Tokens) || !slices.Equal(got.Fingerprints, first.Fingerprints) ||
				!reflect.DeepEqual(got.Values, first.Values) {
				t.Errorf("question %d, %+v: not the same as %+v", i+1, w, ways[0])
			}
		}
	}
}

// A watched position in the middle of the question has all its parts too, the
// scores among them.
func TestWatchInTheMiddleOfTheQuestion(t *testing.T) {
	m, questions := tiny(t)
	q := questions[3].Prompt // 12 tokens
	got, err := Run(m, pool(16, 5), q, Settings{Length: 2, Threads: 1, Watch: []int{4, 0, 4}})
	if err != nil {
		t.Fatal(err)
	}
	each := 1 + 8*engine.Tiny.Layers + 2
	if len(got.Values) != 2*each {
		t.Fatalf("%d lines, want %d for each of two positions", len(got.Values), each)
	}
	for i, v := range got.Values {
		if want := []int{0, 4}[i/each]; v.Position != want {
			t.Fatalf("line %d is of position %d, want %d", i, v.Position, want)
		}
	}
	if last := got.Values[each-1]; last.Part != "scores" || len(last.Numbers) != engine.Tiny.Vocabulary {
		t.Errorf("last line of a position: %s of %d numbers", last.Part, len(last.Numbers))
	}
}

func TestRunRefuses(t *testing.T) {
	m, _ := tiny(t)
	good := Settings{Length: 8, Threads: 1}
	with := func(change func(*Settings)) Settings {
		s := good
		change(&s)
		return s
	}
	five := []int{1, 2, 3, 4, 5}
	cases := map[string]struct {
		question []int
		settings Settings
		blocks   int // of 3 positions
		says     string
	}{
		"no question":      {nil, good, 9, "question of 0 tokens"},
		"length 0":         {five, with(func(s *Settings) { s.Length = 0 }), 9, "length 0"},
		"length below 0":   {five, with(func(s *Settings) { s.Length = -1 }), 9, "length -1"},
		"too long":         {five, with(func(s *Settings) { s.Length = 252 }), 100, "the model has 256 positions"},
		"far too long":     {five, with(func(s *Settings) { s.Length = math.MaxInt }), 100, "the model has 256 positions"},
		"negative piece":   {five, with(func(s *Settings) { s.Piece = -1 }), 9, "piece -1"},
		"watch below 0":    {five, with(func(s *Settings) { s.Watch = []int{-1} }), 9, "position -1 is never read"},
		"watch not read":   {five, with(func(s *Settings) { s.Watch = []int{12} }), 9, "position 12 is never read"},
		"no threads":       {five, with(func(s *Settings) { s.Threads = 0 }), 9, "0 threads"},
		"a wrong token":    {[]int{1, 99}, with(func(s *Settings) { s.Piece = 1 }), 9, "token 99"},
		"no blocks":        {five, good, 0, "the pool has 0 blocks of 3 positions"},
		"question too big": {five, good, 1, "the pool has 1 blocks of 3 positions"},
		"answer too big":   {five, good, 2, "the pool has 2 blocks of 3 positions"},
	}
	for what, c := range cases {
		p := pool(3, c.blocks)
		got, err := Run(m, p, c.question, c.settings)
		if err == nil || !strings.Contains(err.Error(), c.says) || !reflect.DeepEqual(got, Result{}) {
			t.Errorf("%s: Run gave %d tokens and %v, want an error with %q", what, len(got.Tokens), err, c.says)
		}
		t.Run(what+" gives its blocks back", func(t *testing.T) { allBack(t, p) })
	}
}

// The longest that fits: the last token needs no position of its own to be read,
// but it has one.
func TestRunUpToTheLastPosition(t *testing.T) {
	m, _ := tiny(t)
	got, err := Run(m, pool(16, 16), []int{1, 2, 3, 4, 5}, Settings{Length: 251, Threads: 1, Watch: []int{254}})
	if err != nil || len(got.Tokens) != 251 {
		t.Fatalf("%d tokens, %v", len(got.Tokens), err)
	}
}

func TestBest(t *testing.T) {
	cases := []struct {
		scores []float32
		want   int
	}{
		{[]float32{1, 3, 2}, 1},
		{[]float32{3, 1, 3}, 0},
		{[]float32{-2, -1, -1}, 1},
		{[]float32{float32(math.Copysign(0, -1)), 0}, 0},
	}
	for _, c := range cases {
		if got := Best(c.scores); got != c.want {
			t.Errorf("Best(%v) = %d, want %d", c.scores, got, c.want)
		}
	}
}

// The expected text was made by Python, from the same four numbers:
// hashlib.sha256(struct.pack("<4f", 1, -0.0, 2.5, -3)).hexdigest()[:16]
func TestFingerprint(t *testing.T) {
	scores := []float32{1, float32(math.Copysign(0, -1)), 2.5, -3}
	if got := Fingerprint(scores); got != "858aadf5f0978ed9" {
		t.Errorf("Fingerprint = %s, want 858aadf5f0978ed9", got)
	}
}

// One token's cost: the scores of SmolLM2.
func BenchmarkFingerprint(b *testing.B) {
	scores := make([]float32, engine.SmolLM2.Vocabulary)
	for i := range scores {
		scores[i] = float32(i)
	}
	b.ReportAllocs()
	for b.Loop() {
		Fingerprint(scores)
	}
}
