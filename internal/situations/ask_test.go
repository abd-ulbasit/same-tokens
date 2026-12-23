package situations

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/llama"
)

// stub is a running server that is only an HTTP handler. It answers a question
// [n] with the token n and a cached count of 100+n, after held has returned for
// n. GET /metrics goes to metrics.
func stub(t *testing.T, held func(n int, gone <-chan struct{}),
	metrics ...http.HandlerFunc) (*running, chan struct{}) {
	t.Helper()
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" && len(metrics) > 0 {
			metrics[0](w, r)
			return
		}
		var q struct {
			Prompt []int `json:"prompt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
			return
		}
		held(q.Prompt[0], r.Context().Done())
		fmt.Fprintf(w, `{"tokens":[%d],"tokens_predicted":1,"stop":true,"timings":{"cache_n":%d}}`,
			q.Prompt[0], 100+q.Prompt[0])
	}))
	t.Cleanup(web.Close)
	_, port, _ := net.SplitHostPort(web.Listener.Addr().String())
	number, _ := strconv.Atoi(port)
	done := make(chan struct{})
	return &running{client: llama.Client{Port: number}, done: done}, done
}

func questions(n int) []question {
	var asks []question
	for i := range n {
		asks = append(asks, question{number: i + 1, send: []int{i + 1}, length: 1})
	}
	return asks
}

// patience is how long a test waits for something that must happen.
const patience = 30 * time.Second

func TestAsManyAreInProgressAsAskedFor(t *testing.T) {
	arrived := make(chan int, 10)
	release := make([]chan struct{}, 8)
	for i := range release {
		release[i] = make(chan struct{})
	}
	r, _ := stub(t, func(n int, gone <-chan struct{}) {
		arrived <- n
		select {
		case <-release[n]:
		case <-gone:
		}
	})
	asked := make(chan int)
	go func() {
		answers, _ := r.askAll(context.Background(), questions(7), 3, patience)
		asked <- len(answers)
	}()
	var inProgress []int
	next := func() {
		select {
		case n := <-arrived:
			inProgress = append(inProgress, n)
		case <-time.After(patience):
			t.Fatalf("no new question while %v are in progress", inProgress)
		}
	}
	for range 3 {
		next()
	}
	// One answer ends: the next question must start while two are unanswered.
	for range 4 {
		close(release[inProgress[len(inProgress)-1]])
		inProgress = inProgress[:len(inProgress)-1]
		next()
		if len(arrived) != 0 {
			t.Fatal("more than 3 in progress")
		}
	}
	for _, n := range inProgress {
		close(release[n])
	}
	if got := <-asked; got != 7 {
		t.Errorf("%d answers", got)
	}
}

func TestAnswersAreKeptInQuestionOrder(t *testing.T) {
	others := make(chan struct{}, 3)
	r, _ := stub(t, func(n int, gone <-chan struct{}) {
		if n != 1 {
			others <- struct{}{}
			return
		}
		// Question 1 is answered last: after the others have started to be.
		for range 3 {
			select {
			case <-others:
			case <-gone:
				return
			}
		}
		time.Sleep(20 * time.Millisecond) // nothing to observe: lets the others arrive
	})
	answers, err := r.askAll(context.Background(), questions(4), 4, patience)
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range answers {
		if a.Question != i+1 || a.Tokens[0] != i+1 || a.Sent[0] != i+1 || a.Cached != 101+i {
			t.Errorf("answer %d is %+v", i, a)
		}
	}
}

func TestAnAnswerHasALimit(t *testing.T) {
	r, _ := stub(t, func(n int, gone <-chan struct{}) { <-gone })
	answers, err := r.askAll(context.Background(), questions(3), 1, 50*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "question 1: not done within 50ms") || len(answers) != 0 {
		t.Errorf("%d answers, %v", len(answers), err)
	}
}

func TestAServerThatEndsIsNoticedDuringAnAnswer(t *testing.T) {
	arrived := make(chan struct{}, 1)
	r, done := stub(t, func(n int, gone <-chan struct{}) {
		arrived <- struct{}{}
		<-gone
	})
	go func() {
		<-arrived
		close(done)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	_, err := r.askAll(ctx, questions(1), 1, time.Hour)
	if ctx.Err() != nil {
		t.Fatalf("still asking %v after the server ended: %v", patience, err)
	}
	if err == nil || !strings.Contains(err.Error(), "the server ended") {
		t.Errorf("%v", err)
	}
}
