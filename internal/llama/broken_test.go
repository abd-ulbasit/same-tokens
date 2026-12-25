package llama

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/client"
)

// jsonEvent is an event, or a whole answer, as the server writes one.
func jsonEvent(tokens []int, count, cached int, stop bool) (string, error) {
	text, err := json.Marshal(map[string]any{"tokens": tokens, "tokens_predicted": count,
		"stop": stop, "timings": map[string]int{"cache_n": cached}})
	return string(text), err
}

const (
	whole   = `{"tokens":[7],"tokens_predicted":1,"stop":true,"timings":{"cache_n":0}}`
	partial = `data: {"tokens":[7],"tokens_predicted":1,"stop":false,"timings":{"cache_n":0}}` + "\n\n"
	final   = `data: {"tokens":[],"tokens_predicted":1,"stop":true,"timings":{"cache_n":0}}` + "\n\n"
)

// respond sends a status and a body, and announces more bytes than it sends
// when short is set, as a server does that dies while replying.
func respond(status int, body string, short bool) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if short {
			w.Header().Set("Content-Length", "100000")
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	}
}

func TestAskRefuses(t *testing.T) {
	// Built from two parts so that this file holds no home path itself.
	home := `{"model":"/` + `Users/someone/model.gguf"}`
	for name, c := range map[string]struct {
		status int
		body   string
		short  bool
		want   string
	}{
		"HTTP error":   {400, `{"error":{"message":"Prompt contains invalid tokens"}}`, false, "400 Bad Request: \"{"},
		"redirect":     {302, "", false, "302 Found"},
		"not JSON":     {200, "<html>", false, `not the promised JSON`},
		"empty":        {200, "", false, `not the promised JSON`},
		"cut off":      {200, whole[:30], true, "the reply was cut off: unexpected EOF"},
		"two answers":  {200, whole + whole, false, "not the promised JSON"},
		"no tokens":    {200, strings.Replace(whole, `"tokens":[7],`, "", 1), false, "no tokens field"},
		"null tokens":  {200, strings.Replace(whole, "[7]", "null", 1), false, "no tokens field"},
		"no count":     {200, strings.Replace(whole, `"tokens_predicted":1,`, "", 1), false, "no tokens_predicted field"},
		"no stop":      {200, strings.Replace(whole, `"stop":true,`, "", 1), false, "no stop field"},
		"no cache_n":   {200, strings.Replace(whole, `"cache_n":0`, "", 1), false, "no timings.cache_n field"},
		"not finished": {200, strings.Replace(whole, "true", "false", 1), false, "stop is false"},
		"minus token":  {200, strings.Replace(whole, "[7]", "[-7]", 1), false, "a negative number"},
		"minus count":  {200, strings.Replace(whole, `:1,`, `:-1,`, 1), false, "a negative number"},
		"minus cached": {200, strings.Replace(whole, `n":0`, `n":-1`, 1), false, "a negative number"},
		"long reply":   {500, strings.Repeat("x", 3000), false, "and more, 3000 bytes"},
		"home path":    {200, home, false, "not shown because they hold a home path"},
	} {
		asked := serve(t, respond(c.status, c.body, c.short))
		answer, err := asked.Ask(context.Background(), []int{1, 2, 3}, 9)
		tokens := answer.Tokens
		if err == nil || tokens != nil || !strings.Contains(err.Error(), c.want) ||
			!strings.HasPrefix(err.Error(), "asking for 9 tokens after 3 tokens: ") {
			t.Errorf("%s: got %v and %v, want %q", name, tokens, err, c.want)
		}
		if err != nil && (len(err.Error()) > 500 || strings.Contains(err.Error(), "someone")) {
			t.Errorf("%s: the error is long or repeats the home path: %v", name, err)
		}
	}
}

func TestStreamRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
		short  bool
		events int
		want   string
	}{
		"HTTP error":       {400, `{"error":{}}`, false, 0, "400 Bad Request"},
		"no event":         {200, "", false, 0, "ended after 0 events without a final one"},
		"no final event":   {200, partial + partial, false, 2, "ended after 2 events without a final one"},
		"cut in a line":    {200, partial + partial[:20], false, 1, "cut off after 1 events, in the line"},
		"last line open":   {200, strings.TrimRight(final, "\n"), false, 0, "cut off after 0 events"},
		"connection broke": {200, partial, true, 1, "reading after 1 events: unexpected EOF"},
		"server's error":   {200, partial + `data: {"error":{"message":"boom"}}` + "\n\n", false, 1, "event 2: no"},
		"another field":    {200, "event: x\n" + final, false, 0, "unexpected line after 0 events"},
		"a whole answer":   {200, whole + "\n", false, 0, "unexpected line after 0 events"},
		"after the final":  {200, final + partial, false, 1, "unexpected line after 1 events"},
		"not JSON":         {200, "data: [DONE]\n\n" + final, false, 0, "event 1: not the promised JSON"},
	} {
		events := 0
		asked := serve(t, respond(c.status, c.body, c.short))
		err := asked.Stream(context.Background(), []int{1, 2, 3}, 9, func(client.Event) { events++ })
		if err == nil || events != c.events || !strings.Contains(err.Error(), c.want) ||
			!strings.HasPrefix(err.Error(), "streaming 9 tokens after 3 tokens: ") {
			t.Errorf("%s: %d events and %v, want %d and %q", name, events, err, c.events, c.want)
		}
	}
}

func TestStreamPassesOverCommentsAndReadsLongLines(t *testing.T) {
	long := strings.Replace(partial, "{", `{"content":"`+strings.Repeat("x", 1<<20)+`",`, 1)
	body := ":\n\n: ping\r\n" + long + ":\n\n" + strings.ReplaceAll(final, "\n", "\r\n")
	events, tokens := streamed(t, serve(t, reply(body)), question, 1)
	if len(events) != 2 || !slices.Equal(tokens, []int{7}) {
		t.Errorf("%d events with %v", len(events), tokens)
	}
}

// The context is the one time limit, also in the middle of a stream.
func TestStreamStopsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	asked := serve(t, func(w http.ResponseWriter, r *http.Request) {
		// Go sees a client leave only once the request has been read.
		io.Copy(io.Discard, r.Body)
		io.WriteString(w, partial)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	events := 0
	err := asked.Stream(ctx, question, 2, func(client.Event) { events++; cancel() })
	if events != 1 || !errors.Is(err, context.Canceled) {
		t.Errorf("%d events and %v", events, err)
	}
}

func TestCountersRefuses(t *testing.T) {
	good := saved(t, "metrics-after.txt")
	line := "llamacpp:n_decode_total 32\n"
	change := func(to string) string { return strings.Replace(good, line, to, 1) }
	cases := map[string]struct {
		status      int
		start, body string
		short       bool
		want        string
	}{
		"HTTP error":   {501, "1", "no --metrics", false, "501 Not Implemented"},
		"cut off":      {200, "1", good, true, "the reply was cut off"},
		"no header":    {200, "", good, false, "no Process-Start-Time-Unix header"},
		"cut line":     {200, "1", strings.TrimRight(good, "\n"), false, "cut off"},
		"twice":        {200, "1", change(line + line), false, "is there twice"},
		"minus":        {200, "1", change("llamacpp:n_decode_total -1\n"), false, "llamacpp:n_decode_total: \"-1\" is not"},
		"fraction":     {200, "1", change("llamacpp:n_decode_total 1.5\n"), false, "is not a whole number"},
		"exponent":     {200, "1", change("llamacpp:n_decode_total 1.23457e+06\n"), false, "is not a whole number"},
		"not a number": {200, "1", change("llamacpp:n_decode_total NaN\n"), false, "is not a whole number"},
		"too large":    {200, "1", change("llamacpp:n_decode_total 99999999999999999999\n"), false, "out of range"},
	}
	for _, name := range []string{"n_decode_total", "prompt_tokens_total", "prompt_tokens_cached_total", "tokens_predicted_total",
		"kv_preemptions_total", "kv_preempted_tokens_total", "spec_decode_num_drafts_total"} {
		c := cases["no header"]
		c.start, c.body = "1", strings.Replace(good, "\nllamacpp:"+name+" ", "\nother ", 1)
		c.want = "the counter llamacpp:" + name + " is missing"
		cases[name] = c
	}
	for name, c := range cases {
		asked := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if c.start != "" {
				w.Header().Set("Process-Start-Time-Unix", c.start)
			}
			respond(c.status, c.body, c.short)(w, r)
		})
		got, err := asked.Counters(context.Background())
		if err == nil || got.Calls != 0 || got.Start != "" || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %+v and %v, want %q", name, got, err, c.want)
		}
	}
}
