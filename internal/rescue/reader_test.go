package rescue

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// A reader that goes away, at each place where the router can be waiting.
func TestAReaderThatGoesAway(t *testing.T) {
	for what, first := range map[string]step{
		"between two tokens": func(w http.ResponseWriter, request *http.Request, q wire.Question) {
			gives(1)(w, request, q)
		},
		"before the status": nil,
		"nobody takes it":   says(503, "full"),
	} {
		t.Run(what, func(t *testing.T) { readerLeaves(t, first, what == "between two tokens") })
	}
}

// readerLeaves lets the reader go while the router waits at an engine that did
// first and then waits for the router. With afterALine it goes only when it has
// a line, so that the router is then reading from the engine.
func readerLeaves(t *testing.T, first step, afterALine bool) {
	arrived, over := make(chan struct{}, 1), make(chan struct{})
	a := engine(t, func(w http.ResponseWriter, request *http.Request, q wire.Question) {
		select {
		case <-over:
			// The test has failed: end the router's answer, so that nothing hangs.
			says(400, "the test is over")(w, request, q)
			return
		default:
		}
		if first != nil {
			first(w, request, q)
		}
		select {
		case arrived <- struct{}{}:
		default:
		}
		select { // an engine that has ended its answer is left at once
		case <-request.Context().Done():
		case <-over:
		}
	})
	r, _ := router(a.address)
	back := make(chan struct{})
	front := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		defer close(back)
		r.ServeHTTP(w, request)
	}))
	front.Config.ErrorLog = log.New(io.Discard, "", 0)
	front.Start()
	defer front.Close()
	defer close(over)
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	read, heard := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(read)
		data, _ := json.Marshal(question)
		request, _ := http.NewRequestWithContext(ctx, http.MethodPost, front.URL+"/answer", bytes.NewReader(data))
		response, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(request)
		if err == nil {
			body := bufio.NewReader(response.Body)
			if _, err := body.ReadString('\n'); err == nil {
				close(heard)
			}
			_, _ = io.Copy(io.Discard, body) // ends when the reader leaves
			response.Body.Close()
		}
	}()
	wait(t, "the engine is asked", arrived)
	if afterALine {
		wait(t, "the reader has a line", heard)
	}
	leave()
	wait(t, "the router lets go of the answer", back)
	wait(t, "the reader is done", read)
	a.waitClosed(t)
}

func wait(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(hang):
		t.Fatalf("never: %s", what)
	}
}

// The status goes out when an engine has taken the question, and each line when
// it has come: the engine of the test goes on only after the reader has it.
func TestStatusAndLinesGoAtOnce(t *testing.T) {
	statusRead, lineRead := make(chan struct{}), make(chan struct{})
	a := engine(t, func(w http.ResponseWriter, _ *http.Request, _ wire.Question) {
		take(w, "same")
		<-statusRead
		send(w, line(3))
		<-lineRead
		send(w, lines(4, 7))
	})
	r, _ := router(a.address)
	front := httptest.NewServer(r)
	defer front.Close()
	// When nothing goes out, the context ends the wait and both channels are closed.
	ctx, cancel := context.WithTimeout(context.Background(), hang)
	defer cancel()
	data, _ := json.Marshal(question)
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, front.URL+"/answer", bytes.NewReader(data))
	response, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(request)
	close(statusRead)
	if err != nil {
		close(lineRead)
		t.Fatalf("no status: %v", err)
	}
	defer response.Body.Close()
	body := bufio.NewReader(response.Body)
	first, err := body.ReadString('\n')
	close(lineRead)
	rest, restErr := io.ReadAll(body)
	if err != nil || restErr != nil || first+string(rest) != lines(3, 7) {
		t.Errorf("%q then %q, %v %v", first, rest, err, restErr)
	}
}

// broken is a reader whose connection fails at the first line.
type broken struct{ *httptest.ResponseRecorder }

func (broken) Write([]byte) (int, error) { return 0, errors.New("the reader is gone") }

func TestAReaderThatCannotBeWrittenTo(t *testing.T) {
	a := engine(t, all)
	r, said := router(a.address)
	data, _ := json.Marshal(question)
	request := httptest.NewRequest(http.MethodPost, "/answer", bytes.NewReader(data))
	func() {
		defer func() {
			if p := recover(); p != http.ErrAbortHandler {
				t.Errorf("want the connection cut, got %v", p)
			}
		}()
		r.ServeHTTP(broken{httptest.NewRecorder()}, request)
	}()
	wantAsked(t, a, 0)
	if !strings.Contains(said.String(), "the reader is gone") {
		t.Errorf("the log says %q", said)
	}
}

func TestWhatTheRouterRefusesItself(t *testing.T) {
	a := engine(t, all)
	r, _ := router(a.address)
	for _, c := range []struct {
		method, path, body string
		status             int
		says               string
	}{
		{"POST", "/answer", `{"tokens":[1]}`, 400, "reading the question"},
		{"GET", "/answer", "", 405, "POST"},
		{"GET", "/state", "", 404, "POST /answer"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(c.method, c.path, strings.NewReader(c.body)))
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.says) {
			t.Errorf("%s %s: status %d, %q", c.method, c.path, w.Code, w.Body)
		}
	}
	wantAsked(t, a)
}

// Each answer begins one further in the list, counted for the whole router.
func TestEnginesTakeTurns(t *testing.T) {
	a, b, c := engine(t, all), engine(t, all), engine(t, all)
	r, _ := router(a.address, b.address, c.address)
	for _, p := range []*played{a, b, c, a} {
		before := len(p.questions())
		wantAnswer(t, ask(t, r), whole())
		if len(p.questions()) != before+1 {
			t.Errorf("the turn was not this engine's")
		}
	}
	var at sync.WaitGroup
	for range 29 {
		at.Go(func() { wantAnswer(t, ask(t, r), whole()) })
	}
	at.Wait()
	// 33 answers over 3 engines.
	if x, y, z := len(a.questions()), len(b.questions()), len(c.questions()); x != 11 || y != 11 || z != 11 {
		t.Errorf("the engines got %d, %d and %d answers, want 11 each", x, y, z)
	}
}
