package vllm

// What the client makes of the replies a real server gave, byte for byte, see
// testdata/README.md.

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
)

// replay serves a recorded reply: its status and its body. sent takes the body
// of the request.
func replay(t *testing.T, name string, sent *[]byte) Client {
	t.Helper()
	recorded, err := http.ReadResponse(bufio.NewReader(strings.NewReader(readFile(t, name+".reply"))), nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(recorded.Body)
	if err != nil {
		t.Fatal(err)
	}
	return serve(t, func(w http.ResponseWriter, r *http.Request) {
		if sent != nil {
			*sent, _ = io.ReadAll(r.Body)
		}
		w.WriteHeader(recorded.StatusCode)
		w.Write(body)
	})
}

// The question and the answer of both recorded completions.
var (
	question = []int{1604, 3987, 46477, 24, 94, 727}
	answered = []int{472, 585, 304, 1758, 216, 32, 42, 448}
)

// sameQuestion wants what was sent to say what the recorded request said.
func sameQuestion(t *testing.T, sent []byte, name string) {
	t.Helper()
	var got, want map[string]any
	if err := json.Unmarshal(sent, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(readFile(t, name+".request.json")), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sent %v, the server was asked %v", got, want)
	}
}

func TestARealWholeAnswer(t *testing.T) {
	var sent []byte
	got, err := replay(t, "completion-whole", &sent).Ask(context.Background(), question, 8)
	want := client.Event{Tokens: answered, Count: 8, Final: true}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v", got, err)
	}
	sameQuestion(t, sent, "completion-whole")
}

func TestARealStream(t *testing.T) {
	var sent []byte
	var got []client.Event
	err := replay(t, "completion-stream", &sent).Stream(context.Background(), question, 8,
		func(e client.Event) { got = append(got, e) })
	var tokens []int
	for i, e := range got {
		tokens = append(tokens, e.Tokens...)
		if e.Count != i+1 || e.Final != (i == 7) || len(e.Tokens) != 1 {
			t.Errorf("event %d: %+v", i+1, e)
		}
	}
	if err != nil || !slices.Equal(tokens, answered) {
		t.Errorf("%v, %v", tokens, err)
	}
	sameQuestion(t, sent, "completion-stream")
}

// The server says 200 and "length" for an answer that the length of the model
// cut short: 4 tokens of 8. That is not the answer that was asked for.
func TestARealAnswerThatIsShort(t *testing.T) {
	send := slices.Repeat([]int{100}, 252)
	got, err := replay(t, "error-too-long-with-answer", nil).Ask(context.Background(), send, 8)
	if err == nil || !strings.Contains(err.Error(), "4 tokens, 8 were asked for") || !reflect.DeepEqual(got, client.Event{}) {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestRealErrors(t *testing.T) {
	for name, says := range map[string]string{
		"error-too-long":         "maximum context length is 256",
		"error-above-vocabulary": "Token id 999999 is out of vocabulary",
	} {
		_, err := replay(t, name, nil).Ask(context.Background(), []int{100}, 8)
		if err == nil || !strings.Contains(err.Error(), "400 Bad Request") || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReady(t *testing.T) {
	if err := replay(t, "health-ready", nil).Ready(context.Background()); err != nil {
		t.Error(err)
	}
	loading := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	if err := loading.Ready(context.Background()); err == nil {
		t.Error("ready while it says 503")
	}
}

// While vLLM loads, its port takes a connection and says nothing. One look must
// end by itself, long before the time for starting does, and not as ready.
func TestALookThatGetsNoReply(t *testing.T) {
	honest := readyTry
	readyTry = 50 * time.Millisecond
	t.Cleanup(func() { readyTry = honest })
	silent := serve(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	starting, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := silent.Ready(starting); err == nil || starting.Err() != nil {
		t.Errorf("%v; the time for starting: %v", err, starting.Err())
	}
}

// A stream that ends as promised, with one token fewer than asked for.
func TestHandmadeStreamThatIsShortOrLong(t *testing.T) {
	for length, says := range map[int]string{4: "3 tokens, 4 were asked for", 2: "3 tokens, 2 were asked for"} {
		events := 0
		err := readEvents(strings.NewReader(handmade), 2, length, func(client.Event) { events++ })
		if err == nil || !strings.Contains(err.Error(), says) || events != 3 {
			t.Errorf("%d asked for: %v, %d events", length, err, events)
		}
	}
}
