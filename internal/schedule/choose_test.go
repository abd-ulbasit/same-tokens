package schedule

// Choosing at a temperature in the line: an answer that is cut in two and carried
// on, others at once, and what is refused.

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/answer"
	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
)

// sampled gives the request for question number n of the tiny model at
// temperature 0.8, and the tokens that Python worked out from the library's
// scores with the same formula.
func sampled(t testing.TB, n int) (Request, []int) {
	t.Helper()
	var file struct {
		Temperature float64
		Questions   []struct {
			Prompt, Answer []int
			Seed           uint64
		}
	}
	readJSON(t, "../../reference/tiny/sampled.json", &file)
	if file.Temperature != 0.8 || len(file.Questions) != 6 {
		t.Fatalf("temperature %v and %d questions, want 0.8 and 6", file.Temperature, len(file.Questions))
	}
	q := file.Questions[n-1]
	return Request{ID: 1, Question: q.Prompt, Length: len(q.Answer), Temperature: file.Temperature, Seed: q.Seed}, q.Answer
}

// answerOf runs one request in a line of its own until it is finished.
func answerOf(t testing.TB, m *engine.Model, s Settings, r Request) (out answered) {
	t.Helper()
	l := New(m, pool(16, 16), s)
	if err := l.Add(r); err != nil {
		t.Fatal(err)
	}
	for l.Len() > 0 {
		tokens, _, err := l.Step()
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range tokens {
			out.tokens = append(out.tokens, token.Token)
			out.fingerprints = append(out.fingerprints, token.Fingerprint)
		}
	}
	return out
}

// A new request gets the question and the tokens so far, and gives the rest of
// the answer. With rule 4 broken it counts its positions from 0 again, which
// shows only where chance decides.
func TestCutInTwoAtEveryPlace(t *testing.T) {
	m := tiny(t)
	atPoint8, library8 := sampled(t, 1)
	at0 := atPoint8
	at0.Temperature = 0
	cases := map[string]struct {
		request Request
		broken  bool
		library []int // nil: with rule 4 broken the whole answer is another one
		differs bool  // some cut must give another token
	}{
		"0":                  {request: at0, library: tinyQuestions(t)[0].Answer},
		"0.8":                {request: atPoint8, library: library8},
		"0, rule 4 broken":   {request: at0, broken: true, library: tinyQuestions(t)[0].Answer},
		"0.8, rule 4 broken": {request: atPoint8, broken: true, differs: true},
	}
	for name, c := range cases {
		s := Settings{Together: 8, Threads: 1, BreakRule4: c.broken}
		whole := answerOf(t, m, s, c.request)
		if c.library != nil && !slices.Equal(whole.tokens, c.library) {
			t.Errorf("%s: the whole answer is %v, the library's %v", name, whole.tokens, c.library)
		}
		var others []int // the cuts after which some token is another one
		for cut := 1; cut < c.request.Length; cut++ {
			rest := c.request
			rest.Question = slices.Concat(c.request.Question, whole.tokens[:cut])
			rest.Length -= cut
			got := answerOf(t, m, s, rest)
			if !slices.Equal(got.tokens, whole.tokens[cut:]) {
				others = append(others, cut)
			}
			same := slices.Equal(got.tokens, whole.tokens[cut:]) && slices.Equal(got.fingerprints, whole.fingerprints[cut:])
			if !c.differs && !same {
				t.Errorf("%s: cut after %d: %+v, the whole answer %+v", name, cut, got, whole)
			}
		}
		if c.differs {
			t.Logf("%s: another token after the cuts %v", name, others)
			if len(others) == 0 {
				t.Errorf("%s: no cut gave another token", name)
			}
		}
	}
}

// With rule 4 broken the new tokens are chosen at positions 0, 1 and 2. Here
// they are worked out by hand, from the scores of one row at a time.
func TestBrokenRule4CountsFromZero(t *testing.T) {
	m := tiny(t)
	r, _ := sampled(t, 1)
	r.Length = 3
	known := slices.Clone(r.Question)
	p, held := pool(16, 1), &memory.Holder{}
	p.Take(held, p.Next(), nil)
	var want []int
	for at := 0; len(want) < 3; at++ {
		scores, err := m.Step([]engine.Row{{Token: known[at], Position: at,
			Blocks: held.Blocks, WantScores: at == len(known)-1}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if scores[0] != nil {
			want = append(want, answer.Choose(scores[0], r.Temperature, r.Seed, len(want)))
			known = append(known, want[len(want)-1])
		}
	}
	got := answerOf(t, m, Settings{Together: 8, Threads: 1, BreakRule4: true}, r)
	if !slices.Equal(got.tokens, want) {
		t.Errorf("tokens %v, by hand %v", got.tokens, want)
	}
}

// Requests with temperatures and seeds of their own, with so few blocks that
// somebody is pushed out in an answer. run holds each against alone.
func TestTemperaturesAndSeedsAtOnce(t *testing.T) {
	r := requests(20, tokens(1, 6), tokens(2, 9), tokens(1, 6), tokens(1, 6), tokens(3, 5))
	for i, temperature := range []float64{0.8, 0, 0.8, 2, 0.8} {
		r[i].Temperature, r[i].Seed = temperature, uint64(i+1)
	}
	r[4].Seed += 1 << 32 // all 64 bits of a seed count
	got := run(t, tiny(t), pool(4, 10), Settings{Together: 8, Threads: 1}, r)
	if got.pushedInAnswer == 0 || got.lost < got.pushed {
		t.Errorf("%d push-outs in an answer, Pushed %d for %d seen: %v", got.pushedInAnswer, got.lost, got.pushed, got.steps)
	}
	// Three ask the same question. With the same tokens the seeds showed nothing.
	if slices.Equal(got.answers[1].tokens, got.answers[3].tokens) || slices.Equal(got.answers[3].tokens, got.answers[4].tokens) {
		t.Errorf("one question gave the same answer twice: %v", got.answers)
	}
}

// The second line by hand, as in TestPushOutOfOneThatHoldsNothing. In step 2 the
// fourth is pushed out, which holds nothing and loses nothing, and then the third
// pushes itself out, which held a block. Nobody else is ever pushed out.
func TestPushedCountsThoseThatHeldBlocks(t *testing.T) {
	got := run(t, tiny(t), pool(2, 5), Settings{Together: 8, Threads: 1}, []Request{
		{ID: 1, Question: []int{20, 2, 3}, Length: 1},
		{ID: 2, Question: []int{1, 2, 3}, Length: 2},
		{ID: 3, Question: []int{22, 2}, Length: 3},
		{ID: 4, Question: []int{1, 2, 3}, Length: 1},
	})
	if got.lost != 1 {
		t.Errorf("Pushed %d, want 1: %v", got.lost, got.steps)
	}
}

// Such a temperature would be a panic of answer.Choose in the middle of a step.
func TestAddRefusesTemperature(t *testing.T) {
	m := tiny(t)
	for _, temperature := range []float64{-1, -1e-300, math.NaN(), math.Inf(1), math.Inf(-1)} {
		l := New(m, pool(2, 3), Settings{Together: 8, Threads: 1})
		err := l.Add(Request{ID: 1, Question: []int{1}, Length: 1, Temperature: temperature})
		if err == nil || !strings.Contains(err.Error(), "request 1 of 1 tokens and length 1: temperature") || l.Len() != 0 {
			t.Errorf("temperature %v: %v with %d in line, want it refused", temperature, err, l.Len())
		}
	}
}

// The six questions of reference/tiny/sampled.json through one line at once, so
// few blocks that somebody is pushed out in an answer: the tokens Python chose.
func TestSampledAtOnce(t *testing.T) {
	var all []Request
	var python [][]int
	for n := 1; n <= 6; n++ {
		r, answer := sampled(t, n)
		r.ID = n
		all, python = append(all, r), append(python, answer)
	}
	got := run(t, tiny(t), pool(8, 12), Settings{Together: 8, Threads: 1}, all)
	for i, want := range python {
		// run has already said so if there is no answer at all.
		if a := got.answers[i+1]; a != nil && !slices.Equal(a.tokens, want) {
			t.Errorf("question %d: tokens %v, Python chose %v", i+1, a.tokens, want)
		}
	}
	several := slices.ContainsFunc(got.steps, func(parts []Part) bool { return len(parts) > 1 })
	if !several || got.pushedInAnswer == 0 {
		t.Errorf("a step of several requests: %v; %d push-outs in an answer: %v", several, got.pushedInAnswer, got.steps)
	}
}
