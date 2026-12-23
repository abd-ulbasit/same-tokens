package fake

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// pieces hands every write on, so a test sees when and in how many parts the
// log was written.
type pieces chan piece

type piece struct {
	text string
	at   time.Time // when it was written, not when the test got to see it
}

func (p pieces) Write(b []byte) (int, error) {
	p <- piece{string(b), time.Now()}
	return len(b), nil
}

// late-log is ready before its log says the settings, as llama.cpp can be: its
// log is written by a thread of its own.
func TestLateLogIsReadyBeforeItsSettingsAreLogged(t *testing.T) {
	t.Parallel()
	var honest bytes.Buffer
	options := Options{Slots: 8, Memory: 4096, Limit: 512, State: t.TempDir(), Log: &honest}
	if _, err := New(options); err != nil {
		t.Fatal(err)
	}
	written := make(pieces, 100)
	options.Lie, options.Log = "late-log", written
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	if len(written) != 0 {
		t.Fatalf("%d writes before anybody asked whether it is ready", len(written))
	}
	asked := time.Now() // before the first ready answer
	for range 2 {       // asked twice, logged once
		response, err := http.Get(web.URL + "/health")
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatal(response, err)
		}
		response.Body.Close()
	}
	next := func() piece {
		select {
		case part := <-written:
			return part
		case <-time.After(30 * time.Second):
			t.Fatal("the log was not written")
			return piece{}
		}
	}
	first, second := next(), next()
	// Only lower bounds, so a busy machine cannot break this. A part that comes
	// sooner could be in the log before a tool looks, and then late-log would
	// test nothing.
	const wait = 300 * time.Millisecond
	if a, b := first.at.Sub(asked), second.at.Sub(asked); a < wait || b < 2*wait {
		t.Errorf("the parts were written %v and %v after asking, want %v and %v at least", a, b, wait, 2*wait)
	}
	if strings.Contains(first.text, "model loaded") {
		t.Errorf("the line that ends the settings is in the first part:\n%s", first.text)
	}
	if all := first.text + second.text; all != honest.String() || !strings.HasSuffix(all, "server_run_i: model loaded\n") {
		t.Errorf("the two parts:\n%s\nan honest server:\n%s", all, honest.String())
	}
	if len(written) != 0 {
		t.Error("more than two parts")
	}
}
