package llama

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// saved is a file that the real server sent or wrote: see testdata/README.md.
func saved(t testing.TB, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// serve starts a server on this machine and returns a client for it.
func serve(t *testing.T, handler http.HandlerFunc) Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return Client{Port: server.Listener.Addr().(*net.TCPAddr).Port}
}

func reply(text string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, text) }
}

// completion answers with a saved reply, to exactly the request that got it.
func completion(t *testing.T, send string, length int, stream bool, name string) Client {
	want := `{"prompt":` + send + `,"n_predict":` + strconv.Itoa(length) + `,"temperature":0,"ignore_eos":true,` +
		`"return_tokens":true,"cache_prompt":false,"stream":` + strconv.FormatBool(stream) + `,"timings_per_token":true}`
	return serve(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.URL.Path != "/completion" || string(body) != want {
			t.Errorf("got %s %s %s, want POST /completion %s", r.Method, r.URL.Path, body, want)
		}
		io.WriteString(w, saved(t, name))
	})
}

var (
	question      = []int{504, 3575, 282, 4649, 314}
	emojiQuestion = []int{57, 2606, 649, 33777, 42, 15107, 231, 239, 10813, 231, 238, 10813, 231, 249, 10813, 230, 251, 10813, 231, 140}
	answered      = []int{260, 3575, 282, 260, 1798, 30, 198, 198, 504, 3575, 282, 4649, 314, 260, 3575, 282}
)

const asSent = "[504,3575,282,4649,314]"

func TestAskReadsTheSavedAnswer(t *testing.T) {
	answer, err := completion(t, asSent, 16, false, "answer.json").Ask(context.Background(), question, 16)
	tokens, cached := answer.Tokens, answer.Cached
	if err != nil || cached != 0 || !slices.Equal(tokens, answered) {
		t.Errorf("got %v, cached %d, %v; want %v, 0, nil", tokens, cached, err, answered)
	}
}

// Too short or too long is for judge to say, so both come back as they are.
func TestAskReturnsWhatCame(t *testing.T) {
	for _, tokens := range [][]int{{}, {0}, {7, 0, 9}} {
		text, _ := jsonEvent(tokens, len(tokens), 4, true)
		answer, err := serve(t, reply(text)).Ask(context.Background(), question, 2)
		got, cached := answer.Tokens, answer.Cached
		if err != nil || cached != 4 || !slices.Equal(got, tokens) {
			t.Errorf("%v: got %v, cached %d, %v", tokens, got, cached, err)
		}
	}
}

// streamed returns the events of a saved stream and all their tokens.
func streamed(t *testing.T, c Client, send []int, length int) (events []client.Event, tokens []int) {
	t.Helper()
	err := c.Stream(context.Background(), send, length, func(e client.Event) {
		events = append(events, e)
		tokens = append(tokens, e.Tokens...)
	})
	if err != nil {
		t.Fatal(err)
	}
	return events, tokens
}

func TestStreamReadsTheSavedStream(t *testing.T) {
	events, tokens := streamed(t, completion(t, asSent, 16, true, "stream.txt"), question, 16)
	if len(events) != 17 || !slices.Equal(tokens, answered) {
		t.Fatalf("%d events with %v; want 17 with %v", len(events), tokens, answered)
	}
	for i, e := range events {
		final := i == 16
		if e.Count != min(i+1, 16) || e.Cached != 0 || e.Final != final || (len(e.Tokens) == 0) != final {
			t.Errorf("event %d: %+v", i+1, e)
		}
	}
}

// Each emoji is several tokens and only the one that completes it arrives.
func TestStreamCountsTokensThatNeverArrive(t *testing.T) {
	sent := "[57,2606,649,33777,42,15107,231,239,10813,231,238,10813,231,249,10813,230,251,10813,231,140]"
	events, tokens := streamed(t, completion(t, sent, 12, true, "stream-emoji.txt"), emojiQuestion, 12)
	last := events[len(events)-1]
	if len(tokens) != 4 || last.Count != 12 || !last.Final {
		t.Errorf("%d tokens, last event %+v; want 4 tokens and a count of 12", len(tokens), last)
	}
}

func TestCountersReadsTheSavedMetrics(t *testing.T) {
	start := strings.TrimSpace(saved(t, "start-mark.txt"))
	for name, want := range map[string]record.Counters{
		"metrics-before.txt": {Start: start},
		"metrics-after.txt":  {Start: start, Calls: 32, Read: 10, Written: 32},
	} {
		client := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/metrics" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Process-Start-Time-Unix", start)
			io.WriteString(w, saved(t, name))
		})
		if got, err := client.Counters(context.Background()); err != nil || got != want {
			t.Errorf("%s: got %+v, %v; want %+v", name, got, err, want)
		}
	}
}

// Every counter has its own value here, so two that are swapped show.
func TestCountersPutsEachInItsPlace(t *testing.T) {
	got, err := parseCounters("s", "llamacpp:n_decode_total 1\nllamacpp:prompt_tokens_total 2\n"+
		"llamacpp:prompt_tokens_cached_total 3\nllamacpp:tokens_predicted_total 1234567890\n"+
		"llamacpp:kv_preemptions_total 5\nllamacpp:kv_preempted_tokens_total 6\nllamacpp:spec_decode_num_drafts_total 7\n")
	want := record.Counters{Start: "s", Calls: 1, Read: 2, Cached: 3, Written: 1234567890, Pushed: 5, Lost: 6, Drafts: 7}
	if err != nil || got != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestReady(t *testing.T) {
	for status, want := range map[int]bool{200: true, 503: false} {
		client := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/health" {
				t.Errorf("asked %s", r.URL.Path)
			}
			w.WriteHeader(status)
		})
		if got := client.Ready(context.Background()) == nil; got != want {
			t.Errorf("status %d: ready is %v", status, got)
		}
	}
	closed := httptest.NewServer(reply(""))
	closed.Close()
	port := closed.Listener.Addr().(*net.TCPAddr).Port
	if (Client{Port: port}).Ready(context.Background()) == nil {
		t.Error("ready, with nobody there")
	}
}
