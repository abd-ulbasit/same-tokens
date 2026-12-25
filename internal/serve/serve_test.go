package serve

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// Sixteen at once, in so few blocks that requests are pushed out: each answer is
// that of alone, bit for bit. All join before the first step, or a late one could
// find the line nearly empty and nothing would be pushed out.
func TestManyReadersAtOnce(t *testing.T) {
	m := tiny(t)
	s := newServer(t, 6)
	url, _ := serve(t, s)
	var replies []chan reply
	var wants [][]wire.Token
	for i := range 16 {
		q := question(3*(i%5), 9+i%8, 12)
		q.Temperature, q.Seed = []float64{0, 0.8, 1.5}[i%3], uint64(100+i)
		wants = append(wants, alone(t, m, q))
		replies = append(replies, ask(context.Background(), url, text(t, q)))
		hand(t, s)
	}
	go s.Run()
	var all sync.WaitGroup
	for i, asked := range replies {
		response := status(t, asked, 200)
		all.Add(1)
		go func() {
			defer all.Done()
			if got, err := lines(response.Body); err != nil || !slices.Equal(got, wants[i]) {
				t.Errorf("answer %d: %v, %v; alone %v", i+1, got, err, wants[i])
			}
		}()
	}
	all.Wait()
	state := finished(t, url)
	// Without push-outs the few blocks tested nothing.
	if state.Questions != 16 || state.Written != 16*12 || state.Pushed == 0 {
		t.Errorf("%+v, want 16 questions, %d written and some pushed out", state, 16*12)
	}
}

func TestStateCountsWhatWasAsked(t *testing.T) {
	m := tiny(t)
	s := newServer(t, 6)
	url, _ := serve(t, s)
	go s.Run()
	before := wire.State{Engine: mark, Conditions: conditions}
	if got := stateOf(t, url); got != before {
		t.Errorf("at the start %+v, want %+v", got, before)
	}
	q := question(5, 8, 5)
	whole := alone(t, m, q)
	answered(t, url, q, whole)
	// 8 tokens in one step, then 4 steps of one. The last token is never read.
	want := before
	want.Questions, want.Read, want.Written, want.Steps, want.Rows = 1, 8, 5, 5, 12
	if got := finished(t, url); got != want {
		t.Errorf("after one answer %+v, want %+v", got, want)
	}
	// Carried on: an ordinary question with two tokens of the answer in it.
	rest := wire.Question{Tokens: append(slices.Clone(q.Tokens), whole[0].Token, whole[1].Token), Length: 3}
	answered(t, url, rest, whole[2:])
	want.Questions, want.Read, want.Written, want.Steps, want.Rows = 2, 8+10, 5+3, 5+3, 12+12
	if got := finished(t, url); got != want {
		t.Errorf("after it was carried on %+v, want %+v", got, want)
	}
}

// The test is the goroutine of the line: it looks at the state between any two
// steps. A push-out is then certain: two requests of 2 blocks each, and 3 blocks.
func TestStateBetweenSteps(t *testing.T) {
	m := tiny(t)
	s := newServer(t, 3)
	url, _ := serve(t, s)
	var replies []chan reply
	for _, q := range []wire.Question{question(1, 10, 12), question(2, 10, 12)} {
		replies = append(replies, ask(context.Background(), url, text(t, q)))
		hand(t, s)
	}
	for step := 0; s.line.Len() > 0; step++ {
		if err := s.step(); err != nil {
			t.Fatal(err)
		}
		// A second reader of the state, in the middle of the answers.
		asked := make(chan wire.State, 1)
		if step == 3 {
			go func() { asked <- stateOf(t, url) }()
			hand(t, s)
			if got := await(t, asked, "the state"); got.Waiting != 2 || got.Written != 8 || got != s.state() {
				t.Errorf("after 4 steps %+v, want 2 waiting and 8 written", got)
			}
		}
	}
	if got := s.state(); got.Pushed != 1 || got.Waiting != 0 || got.Read != 20 || got.Written != 24 {
		t.Errorf("at the end %+v, want 1 pushed out, 20 read and 24 written", got)
	}
	for i, q := range []wire.Question{question(1, 10, 12), question(2, 10, 12)} {
		got, err := lines(status(t, replies[i], 200).Body)
		if want := alone(t, m, q); err != nil || !slices.Equal(got, want) {
			t.Errorf("answer %d: %v, %v; alone %v", i+1, got, err, want)
		}
	}
}

func TestBrokenIsSaidByTheConditions(t *testing.T) {
	for end, want := range map[string]string{"": "", " broken=1": "rule 1", " broken=4": "rule 4"} {
		m := tiny(t)
		s := New(m, nil, mark, conditions+end)
		if s.said.Broken != want {
			t.Errorf("conditions ending in %q: broken is %q, want %q", end, s.said.Broken, want)
		}
	}
}
