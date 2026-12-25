package serve

// What the tests share: the tiny model, "alone", and readers over HTTP.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/answer"
	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/listen"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/schedule"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

const (
	mark       = "MARKOFTHISSTART0"
	conditions = "model=0123 program=4567 system=any/any"
)

// patient is the longest a test waits for what must happen. It only matters when
// something is wrong, and is below the 60 s that scripts/plant.sh gives.
const patient = 40 * time.Second

func tiny(t testing.TB) *engine.Model {
	t.Helper()
	m, err := engine.Load("../../reference/tiny/model.safetensors", engine.Tiny)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func pool(blocks int) *memory.Pool {
	s := engine.Tiny
	return memory.NewPool(s.Layers, s.Keys*s.HeadWidth, 16, blocks)
}

func newServer(t testing.TB, blocks int) *Server {
	t.Helper()
	m := tiny(t)
	line := schedule.New(m, pool(blocks), schedule.Settings{Together: 8, Threads: 1})
	return New(m, line, wire.State{Engine: mark, Conditions: conditions, Broken: "rule 4"})
}

// question gives n token numbers of the tiny model, other ones for another start.
func question(start, n, length int) wire.Question {
	q := wire.Question{Length: length, Tokens: make([]int, n)}
	for i := range q.Tokens {
		q.Tokens[i] = (start + 7*i) % engine.Tiny.Vocabulary
	}
	return q
}

// alone answers one question by engine.Step, one row at a time, in one block
// that holds all of it: no line, no sharing, nothing pushed out, no server.
func alone(t testing.TB, m *engine.Model, q wire.Question) (lines []wire.Token) {
	t.Helper()
	known := slices.Clone(q.Tokens)
	s, held := engine.Tiny, &memory.Holder{}
	p := memory.NewPool(s.Layers, s.Keys*s.HeadWidth, len(q.Tokens)+q.Length, 1)
	p.Take(held, p.Next(), nil)
	for position := 0; position < len(q.Tokens)+q.Length-1; position++ {
		scores, err := m.Step([]engine.Row{{Token: known[position], Position: position,
			Blocks: held.Blocks, WantScores: position == len(known)-1}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if scores[0] != nil {
			token := answer.Choose(scores[0], q.Temperature, q.Seed, len(known))
			lines = append(lines, wire.Token{Position: len(known), Token: token,
				Fingerprint: answer.Fingerprint(scores[0]), Engine: mark})
			known = append(known, token)
		}
	}
	return lines
}

// serve starts s behind a real port. ended gets one for each handler that ended.
func serve(t testing.TB, s *Server) (url string, ended chan struct{}) {
	ended = make(chan struct{}, 1000)
	h := s.Handler()
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { ended <- struct{}{} }()
		h.ServeHTTP(w, r)
	}))
	// Not web.Close: it waits for the handlers, and with a mistake that leaves one
	// stuck the test would end without saying which test failed.
	t.Cleanup(func() { web.Config.Close() })
	return web.URL, ended
}

var client = &http.Client{Timeout: patient}

func text(t testing.TB, q wire.Question) []byte {
	t.Helper()
	data, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type reply struct {
	response *http.Response
	err      error
}

// ask sends a question and gives the reply when the status is there.
func ask(ctx context.Context, url string, body []byte) chan reply {
	out := make(chan reply, 1)
	go func() {
		request, err := http.NewRequestWithContext(ctx, "POST", url+"/answer", bytes.NewReader(body))
		if err != nil {
			out <- reply{err: err}
			return
		}
		response, err := client.Do(request)
		out <- reply{response, err}
	}()
	return out
}

// await gives what comes on c. It fails the test when nothing does.
func await[T any](t testing.TB, c <-chan T, what string) (v T) {
	t.Helper()
	select {
	case v = <-c:
	case <-time.After(patient):
		t.Fatalf("waited %v for %s", patient, what)
	}
	return v
}

// hand runs one note, as Run would: the test is then the goroutine of the line.
func hand(t testing.TB, s *Server) {
	t.Helper()
	await(t, s.notes, "a note")()
}

// look asks /state while the test is the goroutine of the line.
func look(t testing.TB, s *Server, url string) wire.State {
	t.Helper()
	asked := make(chan wire.State, 1)
	go func() { asked <- stateOf(t, url) }()
	hand(t, s)
	return await(t, asked, "the state")
}

// status takes a reply whose status must be want.
func status(t testing.TB, c chan reply, want int) *http.Response {
	t.Helper()
	r := await(t, c, "a status")
	if r.err != nil {
		t.Fatal(r.err)
	}
	t.Cleanup(func() { r.response.Body.Close() })
	if r.response.StatusCode != want {
		body, _ := io.ReadAll(r.response.Body)
		t.Fatalf("status %d with %q, want %d", r.response.StatusCode, body, want)
	}
	return r.response
}

// lines reads an answer to its end. The error says that it did not end in order.
func lines(body io.Reader) (out []wire.Token, err error) {
	for in := bufio.NewReader(body); ; {
		line, err := in.ReadBytes('\n')
		if err != nil {
			if errors.Is(err, io.EOF) && len(line) == 0 {
				err = nil
			}
			return out, err
		}
		token, err := listen.ReadToken(line)
		if err != nil {
			return out, err
		}
		out = append(out, token)
	}
}

// answered asks and reads all. It reports with Error, so many may run at once.
func answered(t testing.TB, url string, q wire.Question, want []wire.Token) {
	t.Helper()
	r := <-ask(context.Background(), url, text(t, q))
	if r.err != nil {
		t.Errorf("seed %d: %v", q.Seed, r.err)
		return
	}
	defer r.response.Body.Close()
	got, err := lines(r.response.Body)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("status %d, seed %d, %d tokens: %v, %v; alone %v",
			r.response.StatusCode, q.Seed, len(q.Tokens), got, err, want)
	}
}

// stateOf asks /state, as the router and the kills do.
func stateOf(t testing.TB, url string) wire.State {
	t.Helper()
	response, err := client.Get(url + "/state")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	state, err := listen.ReadState(response.Body)
	if err != nil {
		t.Fatalf("status %d: %v", response.StatusCode, err)
	}
	return state
}

// finished waits until nobody is left in the line, by the engine's own word.
func finished(t testing.TB, url string) wire.State {
	t.Helper()
	for end := time.Now().Add(patient); ; time.Sleep(time.Millisecond) {
		state := stateOf(t, url)
		if state.Waiting == 0 {
			return state
		}
		if time.Now().After(end) {
			t.Fatalf("still %d waiting after %v", state.Waiting, patient)
		}
	}
}

// pipes is a listener without any buffer: a reader that takes nothing stops the
// writer at once, which with a socket takes megabytes.
type pipes struct {
	conns  chan net.Conn
	closed chan struct{}
}

func (p *pipes) Accept() (net.Conn, error) {
	select {
	case c := <-p.conns:
		return c, nil
	case <-p.closed:
		return nil, net.ErrClosed
	}
}
func (p *pipes) Close() error   { close(p.closed); return nil }
func (p *pipes) Addr() net.Addr { return &net.UnixAddr{Name: "pipes"} }

func (p *pipes) dial() net.Conn {
	ours, theirs := net.Pipe()
	p.conns <- theirs
	return ours
}
