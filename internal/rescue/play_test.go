// The engine and the reader that the tests of the router play.
package rescue

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// hang is the longest a test waits for something that must happen. It is
// reached only when the router is wrong, so it does not make a test depend on time.
const hang = 20 * time.Second

// TestMain fails the run when a goroutine of the router or of its client stays
// behind after all tests.
func TestMain(m *testing.M) {
	code := m.Run()
	if left := stillThere(); code == 0 && left != "" {
		os.Stderr.WriteString("goroutines stayed behind:\n" + left + "\n")
		code = 1
	}
	os.Exit(code)
}

func stillThere() string {
	theirs := []string{"net/http.(*persistConn)", "net/http.(*conn).serve", "internal/rescue.(*"}
	for deadline := time.Now().Add(hang); ; runtime.Gosched() {
		stacks := make([]byte, 1<<20)
		all := string(stacks[:runtime.Stack(stacks, true)])
		found := slices.ContainsFunc(theirs, func(s string) bool { return strings.Contains(all, s) })
		if !found {
			return ""
		}
		if time.Now().After(deadline) {
			return all
		}
		time.Sleep(time.Millisecond)
	}
}

// step is what an engine of the test does with one request.
type step func(w http.ResponseWriter, request *http.Request, q wire.Question)

// played is one engine. Its steps are used one for each request, the last one
// for all that follow.
type played struct {
	address string
	mu      sync.Mutex
	steps   []step
	asked   []wire.Question
	open    int    // connections
	states  []step // for GET /state, used like steps
	looked  int
}

func engine(t *testing.T, steps ...step) *played {
	t.Helper()
	p := &played{steps: steps, states: []step{isIn("same")}}
	server := httptest.NewUnstartedServer(http.HandlerFunc(p.serve))
	server.Config.ConnState = p.count
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.Start()
	t.Cleanup(func() {
		p.waitClosed(t)
		server.Close()
	})
	p.address = server.Listener.Addr().String()
	return p
}

func (p *played) serve(w http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodGet && request.URL.Path == "/state" {
		p.mu.Lock()
		next := p.states[min(p.looked, len(p.states)-1)]
		p.looked++
		p.mu.Unlock()
		next(w, request, wire.Question{})
		return
	}
	q, err := wire.ReadQuestion(request.Body)
	if err != nil || request.Method != http.MethodPost || request.URL.Path != "/answer" {
		http.Error(w, "the test's engine cannot read this", http.StatusTeapot)
		return
	}
	p.mu.Lock()
	next := p.steps[min(len(p.asked), len(p.steps)-1)]
	p.asked = append(p.asked, q)
	p.mu.Unlock()
	next(w, request, q)
}

func (p *played) count(_ net.Conn, state http.ConnState) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch state {
	case http.StateNew:
		p.open++
	case http.StateClosed, http.StateHijacked:
		p.open--
	}
}

// waitClosed fails when the router leaves a connection to this engine open.
func (p *played) waitClosed(t *testing.T) {
	t.Helper()
	until(t, "the router closes every connection", func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.open == 0
	})
}

func (p *played) questions() []wire.Question {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.asked)
}

func until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(hang); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Errorf("never: %s", what)
			return
		}
	}
}

// line is the line of the token at position, as an engine writes it. The
// token is the position plus 100, so that a wrong one shows.
func line(position int) string {
	data, err := json.Marshal(wire.Token{Position: position, Token: position + 100, Fingerprint: "0123456789abcdef", Engine: "MARK"})
	if err != nil {
		panic(err)
	}
	return string(data) + "\n"
}

func lines(from, to int) string {
	var all strings.Builder
	for position := from; position < to; position++ {
		all.WriteString(line(position))
	}
	return all.String()
}

func take(w http.ResponseWriter, conditions string) {
	w.Header().Set(wire.Conditions, conditions)
	w.WriteHeader(http.StatusOK)
	send(w, "")
}

func send(w http.ResponseWriter, text string) {
	_, _ = io.WriteString(w, text) // a router that left is no fault of the engine
	_ = http.NewResponseController(w).Flush()
}

// gives takes the question, writes the next n tokens of it and ends in order.
func gives(n int) step { return writes("same", n, "") }

// cuts does the same, then writes tail, and then cuts the connection.
func cuts(n int, tail string) step {
	whole := writes("same", n, tail)
	return func(w http.ResponseWriter, request *http.Request, q wire.Question) {
		whole(w, request, q)
		panic(http.ErrAbortHandler)
	}
}

func writes(conditions string, n int, tail string) step {
	return func(w http.ResponseWriter, _ *http.Request, q wire.Question) {
		take(w, conditions)
		send(w, lines(len(q.Tokens), len(q.Tokens)+n)+tail)
	}
}

// all writes every token that is wanted.
func all(w http.ResponseWriter, request *http.Request, q wire.Question) {
	gives(q.Length)(w, request, q)
}

func says(status int, text string) step {
	return func(w http.ResponseWriter, _ *http.Request, _ wire.Question) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(status)
		send(w, text)
	}
}

// silent holds the request until the router closes the connection.
func silent(w http.ResponseWriter, request *http.Request, _ wire.Question) {
	<-request.Context().Done()
}

// nobody is an address where no one listens.
func nobody(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	return l.Addr().String()
}

type record struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (r *record) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.text.Write(p)
}

func (r *record) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.text.String()
}

func router(engines ...string) (*Router, *record) {
	said := &record{}
	return &Router{Engines: engines, Patience: time.Hour, Log: log.New(said, "", 0)}, said
}

var question = wire.Question{Tokens: []int{1, 2, 3}, Length: 4, Temperature: 0.8, Seed: 7}

// got is what the reader of the test got.
type got struct {
	status     int
	body       string
	conditions string
	cut        bool // the connection ended and the answer was not ended in order
}

// ask puts the question to the router over HTTP, as a reader does.
func ask(t *testing.T, r *Router) got {
	t.Helper()
	front := httptest.NewUnstartedServer(r)
	front.Config.ErrorLog = log.New(io.Discard, "", 0)
	front.Start()
	defer front.Close()
	data, err := json.Marshal(question)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), hang)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, front.URL+"/answer", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("asking the router: %v", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if ctx.Err() != nil {
		t.Errorf("the router had not ended the answer after %v", hang)
	}
	return got{response.StatusCode, string(body), response.Header.Get(wire.Conditions), err != nil}
}

// whole is the answer to question when nothing is lost.
func whole() got { return got{status: 200, body: lines(3, 7), conditions: "same"} }

func wantAnswer(t *testing.T, answer, want got) {
	t.Helper()
	if answer != want {
		t.Errorf("the reader got %+v\nwant %+v", answer, want)
	}
}

// wantAsked checks what an engine was asked: each time the question and so many
// tokens more.
func wantAsked(t *testing.T, p *played, passed ...int) {
	t.Helper()
	var want []wire.Question
	for _, n := range passed {
		q := question
		q.Tokens = slices.Clone(question.Tokens)
		for i := range n {
			q.Tokens = append(q.Tokens, 103+i)
		}
		q.Length -= n
		want = append(want, q)
	}
	asked := p.questions()
	same := slices.EqualFunc(asked, want, func(a, b wire.Question) bool {
		return slices.Equal(a.Tokens, b.Tokens) && a.Length == b.Length && a.Temperature == b.Temperature && a.Seed == b.Seed
	})
	if !same {
		t.Errorf("the engine was asked %+v\nwant %+v", asked, want)
	}
}
