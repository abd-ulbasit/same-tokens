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
type pieces chan string

func (p pieces) Write(b []byte) (int, error) {
	p <- string(b)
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
	for range 2 { // asked twice, logged once
		response, err := http.Get(web.URL + "/health")
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatal(response, err)
		}
		response.Body.Close()
	}
	next := func() string {
		select {
		case text := <-written:
			return text
		case <-time.After(30 * time.Second):
			t.Fatal("the log was not written")
			return ""
		}
	}
	first := next()
	if strings.Contains(first, "model loaded") {
		t.Errorf("the line that ends the settings is in the first part:\n%s", first)
	}
	if all := first + next(); all != honest.String() || !strings.HasSuffix(all, "server_run_i: model loaded\n") {
		t.Errorf("the two parts:\n%s\nan honest server:\n%s", all, honest.String())
	}
	if len(written) != 0 {
		t.Error("more than two parts")
	}
}
