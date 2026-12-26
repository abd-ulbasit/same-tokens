package fake

// The fake of our engine, asked through package own as the tool asks it.

import (
	"context"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/own"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

type engineFixture struct {
	own.Client
	s *engineServer
}

// serveEngine starts a fake engine that does not wait before last tokens.
func serveEngine(t *testing.T, o EngineOptions) engineFixture {
	t.Helper()
	if o.Together == 0 {
		o.Together = 8
	}
	if o.Blocks == 0 {
		o.Blocks = 256
	}
	if o.State == "" {
		o.State = t.TempDir()
	}
	s, err := newEngineServer(o)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(s.handler())
	t.Cleanup(web.Close)
	return engineFixture{own.Client{Port: web.Listener.Addr().(*net.TCPAddr).Port}, s}
}

// patience only matters when something is wrong.
func patience(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// asked is one question and what came back for it.
type asked struct {
	send   []int
	length int
	got    client.Event
	err    error
}

func (f engineFixture) oneByOne(t *testing.T, all []*asked) {
	t.Helper()
	ctx := patience(t)
	for _, a := range all {
		a.got, a.err = f.Ask(ctx, a.send, a.length)
		f.idle(t)
	}
}

// together holds the first step until all have joined, and lets them join in
// their order, so that every run of them is planned the same way.
func (f engineFixture) together(t *testing.T, all []*asked) {
	t.Helper()
	ctx, s := patience(t), f.s
	s.mu.Lock()
	s.working = true // as if steps were being made already
	s.mu.Unlock()
	done := make(chan struct{})
	for i, a := range all {
		go func() {
			a.got, a.err = f.Ask(ctx, a.send, a.length)
			done <- struct{}{}
		}()
		for joined := false; !joined; time.Sleep(time.Millisecond) {
			s.mu.Lock()
			joined = s.line.said.Questions > i
			s.mu.Unlock()
			if ctx.Err() != nil {
				t.Fatalf("question %d never joined", i+1)
			}
		}
	}
	go s.work()
	for range all {
		<-done
	}
	f.idle(t)
}

// askedQuestions gives n questions of so many tokens each, all beginning apart.
func askedQuestions(n, tokens, length int) (all []*asked) {
	for i := range n {
		a := &asked{length: length}
		for j := range tokens {
			a.send = append(a.send, 1000*(i+1)+j)
		}
		all = append(all, a)
	}
	return all
}

func countedBy(t *testing.T, c own.Client) record.Counters {
	t.Helper()
	got, err := c.Counters(patience(t))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// missing is what the judge works out: rows = read + written - answers.
func missing(c record.Counters, answers int) int64 {
	return c.Read + c.Written - int64(answers) - c.Counted.Rows
}

func TestEngineCountsAddUp(t *testing.T) {
	f := serveEngine(t, EngineOptions{})
	all := askedQuestions(8, 40, 24)
	f.together(t, all)
	c := countedBy(t, f.Client)
	if missing(c, 8) != 0 || c.Read != 320 || c.Written != 192 || c.Counted.Asked != 8 || c.Pushed != 0 {
		t.Errorf("together: %+v %+v", c, *c.Counted)
	}
	// Three steps to read 40 tokens, a block in each, then one token each.
	if c.Calls != 26 || c.Start != "FAKE000000000001" {
		t.Errorf("%d steps, mark %q", c.Calls, c.Start)
	}
	for _, a := range all {
		if a.err != nil || len(a.got.Tokens) != 24 || len(a.got.Scores[0]) != 16 || a.got.Start != c.Start {
			t.Fatalf("%+v: %v", a.got, a.err)
		}
	}
}

func TestEngineKeepsBlocks(t *testing.T) {
	for same, kept := range map[int]int64{16: 16, 15: 0} {
		f := serveEngine(t, EngineOptions{})
		all := askedQuestions(1, 20, 4)
		all = append(all, askedQuestions(1, 20, 4)...)
		for i := same; i < 20; i++ {
			all[1].send[i] += 500
		}
		f.oneByOne(t, all)
		if c := countedBy(t, f.Client); missing(c, 2) != kept {
			t.Errorf("%d the same: %d rows missing, want %d", same, missing(c, 2), kept)
		}
	}
}

// With 12 blocks, four questions of 40 tokens fit, but not with their answers.
func TestEnginePushesOutAndFindsItsOwnBlocks(t *testing.T) {
	f := serveEngine(t, EngineOptions{Blocks: 12})
	plenty := serveEngine(t, EngineOptions{})
	little, much := askedQuestions(4, 40, 24), askedQuestions(4, 40, 24)
	f.together(t, little)
	plenty.together(t, much)
	for i, a := range little {
		if a.err != nil || answerText(a) != answerText(much[i]) {
			t.Errorf("question %d: %v, %s", i+1, a.err, answerText(a))
		}
	}
	c := countedBy(t, f.Client)
	again := -missing(c, 4)
	// The judge wants more than a question of rows calculated again for each.
	if c.Pushed == 0 || again <= 40*c.Pushed || c.Written != 96 {
		t.Errorf("pushed %d, rows again %d: %+v", c.Pushed, again, c)
	}
}

// answerText is the tokens of an answer, for comparing.
func answerText(a *asked) string {
	var b strings.Builder
	for i, token := range a.got.Tokens {
		b.WriteString(strings.Join([]string{a.got.Scores[i], " "}, ""))
		b.WriteRune(rune(token))
	}
	return b.String()
}

// The honest fast path: other fingerprints with company, the same tokens.
func TestEngineFastPath(t *testing.T) {
	f := serveEngine(t, EngineOptions{BreakRule1: true})
	alone := askedQuestions(6, 20, 8)
	again, together := askedQuestions(6, 20, 8), askedQuestions(6, 20, 8)
	f.oneByOne(t, alone)
	f.oneByOne(t, again)
	f.together(t, together)
	for i := range alone {
		if answerText(alone[i]) != answerText(again[i]) {
			t.Errorf("question %d: alone twice differs", i+1)
		}
		same := strings.Join(alone[i].got.Scores, " ") == strings.Join(together[i].got.Scores, " ")
		if same || strings.Join(alone[i].got.Scores, "") == "" || !equalTokens(alone[i], together[i]) {
			t.Errorf("question %d: %v and %v", i+1, alone[i].got, together[i].got)
		}
	}
	server, _, err := f.Settings(patience(t), nil)
	if err != nil || server.Broken != "rule 1" || !strings.HasSuffix(server.Info, " broken=1") {
		t.Errorf("%+v, %v", server, err)
	}
}

func equalTokens(a, b *asked) bool {
	x, y := a.got.Tokens, b.got.Tokens
	for i := range x {
		if len(y) != len(x) || x[i] != y[i] {
			return false
		}
	}
	return len(x) == len(y)
}

// The first two questions of a start wait before their last token, so that the
// tool's kill comes in time. Later ones do not.
func TestEngineWaitsBeforeTheLastToken(t *testing.T) {
	s, err := newEngineServer(EngineOptions{Together: 1, Blocks: 8, State: t.TempDir(), Pause: EnginePause})
	if err != nil {
		t.Fatal(err)
	}
	for id := 1; id <= 3; id++ {
		r := &engineRequest{known: []int{1}, question: 1, want: 3, out: make(chan wire.Token, 2)}
		s.working = true
		s.submit(r)
		wait, _ := s.call() // the question: one token is left
		if long := wait >= lastTokenPause; long != (id <= 2) {
			t.Errorf("request %d waits %v", id, wait)
		}
		if _, more := s.call(); more {
			t.Fatal("not finished")
		}
	}
}

func TestEngineRefusesAtTheStart(t *testing.T) {
	for _, o := range []EngineOptions{
		{Lie: "nonsense"}, {Lie: "drafts"}, {Lie: "traffic-in-first-half"}, {Together: -1}, {Blocks: -1},
	} {
		o.State = t.TempDir()
		o.Together, o.Blocks = o.Together+1, o.Blocks+1
		if _, err := NewEngine(o); err == nil {
			t.Errorf("%+v is taken", o)
		}
	}
	if _, err := New(Options{Lie: "other-score", Slots: 1, Memory: 1, Limit: 1, State: t.TempDir(), Log: &strings.Builder{}}); err == nil {
		t.Error("the fake of llama.cpp takes a lie of the engine")
	}
}

// idle waits until the engine has nothing in its line: a request whose reader
// has left is still calculated.
func (f engineFixture) idle(t *testing.T) {
	t.Helper()
	ctx := patience(t)
	for busy := true; busy; time.Sleep(time.Millisecond) {
		f.s.mu.Lock()
		busy = len(f.s.line.line) > 0
		f.s.mu.Unlock()
		if ctx.Err() != nil {
			t.Fatal("the engine never finished")
		}
	}
}

// Inside a test nobody is killed, so nothing is waited for unless asked.
func TestEnginePausesOnlyWhenTold(t *testing.T) {
	for _, pause := range []time.Duration{0, time.Hour} {
		s, err := newEngineServer(EngineOptions{Together: 1, Blocks: 8, State: t.TempDir(), Pause: pause})
		if err != nil || s.pause != pause {
			t.Errorf("told %v: %v, %v", pause, s.pause, err)
		}
	}
}
