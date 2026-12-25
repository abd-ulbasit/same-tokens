package main

// The gate alone, against an engine that the test plays.

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// played is an engine that sends status and header, waits to be let go, and then
// sends the lines.
type played struct {
	lines []string
	go_   chan struct{}
}

func (p played) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if r.URL.Path == "/state" {
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, r.Method+" the state")
		return
	}
	w.Header().Set("Engine-Conditions", "asked "+string(body))
	w.WriteHeader(http.StatusOK)
	http.NewResponseController(w).Flush()
	<-p.go_
	for _, line := range p.lines {
		io.WriteString(w, line)
		http.NewResponseController(w).Flush()
	}
}

// line is as long as a real one: more than the 40 bytes a part can have.
func line(i int) string { return strings.Repeat(string(rune('a'+i%26)), 90) + "\n" }

func gated(t *testing.T, lines int) (*holdback, string, played) {
	t.Helper()
	p := played{go_: make(chan struct{})}
	for i := range lines {
		p.lines = append(p.lines, line(i))
	}
	engine := httptest.NewServer(p)
	g := newHoldback()
	g.aim(engine.Listener.Addr().String())
	front := httptest.NewServer(g)
	t.Cleanup(func() { front.Close(); engine.Close() })
	return g, front.URL, p
}

func postTo(t *testing.T, url, body string) *http.Response {
	t.Helper()
	client := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	response, err := client.Post(url+"/answer", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func waitFor(t *testing.T, reached <-chan struct{}) {
	t.Helper()
	select {
	case <-reached:
	case <-time.After(20 * time.Second):
		t.Fatal("the gate never said that an answer reached the cut")
	}
}

func TestHoldsAtTheCut(t *testing.T) {
	const length = 100
	for _, cut := range []int{1, 2, 39, 40, 41, 79, length - 1} {
		g, url, p := gated(t, length)
		close(p.go_)
		reached := g.hold(cut)
		response := postTo(t, url, "q")
		waitFor(t, reached)
		g.release()
		// A slow reader, too: all that passed is there before the end is.
		var got strings.Builder
		in := bufio.NewReaderSize(response.Body, 16)
		var err error
		for err == nil {
			var b byte
			if b, err = in.ReadByte(); err == nil {
				got.WriteByte(b)
			}
		}
		want := strings.Join(p.lines[:cut], "") + p.lines[cut][:cut%40]
		if got.String() != want {
			t.Errorf("cut %d: %d bytes passed, want %d lines and %d of the next, %d bytes",
				cut, got.Len(), cut, cut%40, len(want))
		}
		// A program that dies ends no answer in order.
		if err != io.ErrUnexpectedEOF {
			t.Errorf("cut %d: the answer ended with %v, want it cut off", cut, err)
		}
	}
}

// Two answers at once, and neither ends before the release.
func TestHoldsTwoAnswers(t *testing.T) {
	g, url, p := gated(t, 10)
	reached := g.hold(3)
	one, other := postTo(t, url, "one"), postTo(t, url, "other")
	// Status and header pass at once: the engine has not been let go yet.
	for i, response := range []*http.Response{one, other} {
		if got, want := response.Header.Get("Engine-Conditions"), []string{"asked one", "asked other"}[i]; got != want {
			t.Errorf("header %q, want %q", got, want)
		}
	}
	close(p.go_)
	waitFor(t, reached)
	waitFor(t, reached)
	ended := make(chan string, 2)
	for _, response := range []*http.Response{one, other} {
		go func() {
			text, _ := io.ReadAll(response.Body)
			ended <- string(text)
		}()
	}
	select {
	case <-ended:
		t.Fatal("an answer ended before the release")
	case <-time.After(100 * time.Millisecond):
	}
	g.release()
	want := strings.Join(p.lines[:3], "") + p.lines[3][:3]
	for range 2 {
		if got := <-ended; got != want {
			t.Errorf("got %q", got)
		}
	}
}

// Without hold, and after release, all passes unchanged and ends in order.
func TestPassesUnchanged(t *testing.T) {
	g, url, p := gated(t, 10)
	close(p.go_)
	for _, when := range []string{"without hold", "after release"} {
		response := postTo(t, url, "q")
		text, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 || string(text) != strings.Join(p.lines, "") {
			t.Errorf("%s: status %d, %d bytes, %v", when, response.StatusCode, len(text), err)
		}
		g.hold(1)
		g.release()
	}
	g.hold(1)
	response, err := http.Get(url + "/state")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	text, err := io.ReadAll(response.Body)
	if string(text) != "GET the state" || err != nil || response.Header.Get("Content-Type") != "text/plain" {
		t.Errorf("the state is %q, %v, %v", text, err, response.Header)
	}
}
