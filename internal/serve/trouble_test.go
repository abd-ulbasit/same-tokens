package serve

// Readers who leave or take nothing, questions that are refused, a full line and
// a step that fails.

import (
	"context"
	"io"
	"math"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/schedule"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// The status and the header are there while the line stands still.
func TestStatusBeforeTheFirstToken(t *testing.T) {
	m := tiny(t)
	s := newServer(t, 6)
	url, _ := serve(t, s)
	q := question(1, 4, 3)
	asked := ask(context.Background(), url, text(t, q))
	hand(t, s)
	response := status(t, asked, 200)
	if got := response.Header.Get(wire.Conditions); got != conditions {
		t.Errorf("the header %s is %q, want %q", wire.Conditions, got, conditions)
	}
	if got := look(t, s, url); got.Written != 0 || got.Steps != 0 || got.Waiting != 1 {
		t.Fatalf("%+v: a token was chosen before anybody asked for a step", got)
	}
	go s.Run()
	got, err := lines(response.Body)
	if want := alone(t, m, q); err != nil || !slices.Equal(got, want) {
		t.Errorf("%v, %v; alone %v", got, err, want)
	}
}

// The handler of a reader who left ends. The request is finished all the same,
// and keeps its place and its count until then.
func TestAbandonedRequestIsFinished(t *testing.T) {
	s := newServer(t, 6)
	url, ended := serve(t, s)
	ctx, leave := context.WithCancel(context.Background())
	asked := ask(ctx, url, text(t, question(1, 4, 6)))
	hand(t, s)
	status(t, asked, 200)
	leave()
	await(t, ended, "the handler of who left")
	for written := 1; written <= 6; written++ {
		if err := s.step(); err != nil {
			t.Fatal(err)
		}
		want := 1
		if written == 6 {
			want = 0
		}
		if got := look(t, s, url); got.Waiting != want || got.Written != written {
			t.Fatalf("%+v, want %d waiting and %d written", got, want, written)
		}
	}
}

// One takes nothing at all, and some leave after a few tokens. All others get
// their answers of alone while that one is still there.
func TestOthersDoNotWait(t *testing.T) {
	m := tiny(t)
	s := newServer(t, 6)
	url, ended := serve(t, s)
	behind := &pipes{make(chan net.Conn), make(chan struct{})}
	web := &http.Server{Handler: s.Handler()}
	go web.Serve(behind)
	defer web.Close()
	go s.Run()

	stuck := behind.dial()
	defer stuck.Close()
	request, err := http.NewRequest("POST", "http://pipes/answer", strings.NewReader(string(text(t, question(9, 8, 12)))))
	if err != nil {
		t.Fatal(err)
	}
	if err := request.Write(stuck); err != nil {
		t.Fatal(err)
	}
	for stateOf(t, url).Questions == 0 {
		time.Sleep(time.Millisecond)
	}
	for i := range 3 {
		ctx, leave := context.WithCancel(context.Background())
		response := status(t, ask(ctx, url, text(t, question(20+i, 10, 30))), 200)
		if _, err := io.ReadFull(response.Body, make([]byte, 200)); err != nil {
			t.Fatal(err)
		}
		leave()
		await(t, ended, "the handler of who left")
	}
	for i := range 4 {
		q := question(40+i, 9, 12)
		answered(t, url, q, alone(t, m, q))
	}
	if got := finished(t, url); got.Questions != 8 || got.Written != 12+3*30+4*12 {
		t.Errorf("%+v, want 8 questions and every answer finished", got)
	}
}

func TestReaderThatTakesNothingIsCutOff(t *testing.T) {
	s := newServer(t, 6)
	if s.patience != 30*time.Second {
		t.Fatalf("a reader is waited for %v, want 30s", s.patience)
	}
	s.patience = 200 * time.Millisecond
	ended := make(chan struct{})
	behind := &pipes{make(chan net.Conn), make(chan struct{})}
	h := s.Handler()
	web := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(ended)
		h.ServeHTTP(w, r)
	})}
	go web.Serve(behind)
	defer web.Close()
	go s.Run()
	stuck := behind.dial()
	defer stuck.Close()
	request, err := http.NewRequest("POST", "http://pipes/answer", strings.NewReader(string(text(t, question(9, 8, 12)))))
	if err != nil {
		t.Fatal(err)
	}
	if err := request.Write(stuck); err != nil {
		t.Fatal(err)
	}
	await(t, ended, "the reader who takes nothing to be cut off")
	// Nothing, or a piece: never a whole answer.
	if rest, _ := io.ReadAll(stuck); strings.Contains(string(rest), "\r\n0\r\n") {
		t.Errorf("the answer ended in order: %q", rest)
	}
}

func TestWrongQuestions(t *testing.T) {
	s := newServer(t, 2)
	url, _ := serve(t, s)
	go s.Run()
	good := string(text(t, question(1, 4, 3)))
	start := stateOf(t, url)
	for name, c := range map[string]struct{ body, says string }{
		"not JSON":       {"hello", "not the JSON wanted"},
		"a field less":   {`{"tokens":[1],"length":1,"temperature":0}`, "json.Marshal writes"},
		"a field more":   {strings.TrimSuffix(good, "}") + `,"end":1}`, "json.Marshal writes"},
		"too long":       {good + strings.Repeat(" ", wire.Limit), "above 131072 bytes"},
		"no tokens":      {string(text(t, wire.Question{Tokens: []int{}, Length: 1})), "a question of 0 tokens"},
		"length 0":       {string(text(t, question(1, 4, 0))), "length 0"},
		"past the model": {string(text(t, question(1, 4, 253))), "256 positions"},
		"a huge length":  {string(text(t, question(1, 4, math.MaxInt))), "256 positions"},
		"unknown token":  {string(text(t, wire.Question{Tokens: []int{64}, Length: 1})), "token 64"},
		"temperature":    {strings.Replace(good, `"temperature":0`, `"temperature":-1`, 1), "temperature -1"},
		"blocks":         {string(text(t, question(1, 30, 30))), "blocks"},
	} {
		response := status(t, ask(context.Background(), url, []byte(c.body)), 400)
		words, err := io.ReadAll(response.Body)
		if err != nil || !strings.Contains(string(words), c.says) {
			t.Errorf("%s: %q, %v, want words with %q", name, words, err, c.says)
		}
	}
	if got := stateOf(t, url); got != start {
		t.Errorf("after refused questions %+v, before them %+v", got, start)
	}
}

// 64 in the line: the next one is turned away, and taken again when one finished.
func TestLineOf64(t *testing.T) {
	s := newServer(t, 6)
	url, _ := serve(t, s)
	join := func(length, want int) string {
		asked := ask(context.Background(), url, text(t, question(1, 4, length)))
		hand(t, s)
		response := status(t, asked, want)
		if want == 200 {
			return ""
		}
		words, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(words)
	}
	join(1, 200)
	for range 63 {
		join(2, 200)
	}
	if words := join(1, 503); !strings.Contains(words, "64 requests are in the line") {
		t.Errorf("503 says %q", words)
	}
	if got := look(t, s, url); got.Waiting != 64 || got.Questions != 64 || got.Read != 64*4 || got.Steps != 0 {
		t.Errorf("after one was turned away %+v", got)
	}
	if err := s.step(); err != nil {
		t.Fatal(err)
	}
	join(1, 200)
	join(1, 503)
}

// A step fails: Run says why, and no answer that lacks tokens ends. The program
// then ends, which cuts those connections: package serve leaves them waiting.
func TestStepThatFails(t *testing.T) {
	s := newServer(t, 16)
	url, ended := serve(t, s)
	var replies []chan reply
	for _, length := range []int{1, 40, 40} {
		replies = append(replies, ask(context.Background(), url, text(t, question(1, 4, length))))
		hand(t, s)
	}
	// A request of the test's own, whose first scores, in the third step, are not
	// numbers. It takes a long question for others to get tokens first.
	long := question(2, 40, 1)
	err := s.line.Add(schedule.Request{Question: long.Tokens, Length: 1,
		Watch: func(int) func(string, int, []float32) {
			return func(part string, _ int, numbers []float32) {
				if part == "scores" {
					numbers[0] = float32(math.NaN())
				}
			}
		}})
	if err != nil {
		t.Fatal(err)
	}
	ran := make(chan error, 1)
	go func() { ran <- s.Run() }()
	if err := await(t, ran, "Run to end"); err == nil || !strings.Contains(err.Error(), "score of token 0 is NaN") {
		t.Errorf("Run gave %v, want the score that is not a number", err)
	}
	if got, err := lines(status(t, replies[0], 200).Body); err != nil || len(got) != 1 {
		t.Errorf("the answer that was complete: %d tokens, %v", len(got), err)
	}
	status(t, replies[1], 200)
	status(t, replies[2], 200)
	await(t, ended, "the handler of the complete answer")
	// That something does not happen can only be waited for. A loaded machine
	// cannot make this fail, only make a mistake harder to see.
	select {
	case <-ended:
		t.Error("an answer that lacks tokens was ended")
	case <-time.After(time.Second):
	}
}
