package fake

// The fake beside what the real server said, kept in ../vllm/testdata: not only
// what our reader takes, but the form of it.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/client"
)

func recorded(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../vllm/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

var digits = regexp.MustCompile(`\d+`)

func form(line string) string { return digits.ReplaceAllString(line, "N") }

// asks sends one request to a new honest fake and returns the whole reply. A
// body is said to be JSON.
func asks(t *testing.T, method, path, body string) (*http.Response, string) {
	t.Helper()
	if body == "" {
		return asksAs(t, "", method, path, body)
	}
	return asksAs(t, "application/json", method, path, body)
}

// asksAs is asks with the type of the body in the sender's own words.
func asksAs(t *testing.T, kind, method, path, body string) (*http.Response, string) {
	t.Helper()
	o := honestOptions(t, "none", vllmMemory)
	o.Log = io.Discard
	handler, err := NewVLLM(o)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	request, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if kind != "" {
		request.Header.Set("Content-Type", kind)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	text, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, string(text)
}

// shape is a JSON text with its keys in their order and every value as its kind.
func shape(t *testing.T, text string) string {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(text))
	var out strings.Builder
	var value func()
	token := func() json.Token {
		next, err := decoder.Token()
		if err != nil {
			t.Fatalf("%v in %s", err, text)
		}
		return next
	}
	value = func() {
		switch v := token().(type) {
		case json.Delim: // "{" or "[": the ends are taken below
			out.WriteString(v.String())
			for decoder.More() {
				if v == '{' {
					fmt.Fprintf(&out, " %s:", token())
				}
				value()
			}
			out.WriteString(token().(json.Delim).String())
		case string:
			out.WriteString("s")
		case float64:
			out.WriteString("n")
		case bool:
			out.WriteString("b")
		case nil:
			out.WriteString("0")
		}
	}
	value()
	return out.String()
}

// oneEach leaves one of the numbers that follow each other in a list: the two
// answers need not be equally long.
func oneEach(shape string) string { return regexp.MustCompile(`n+`).ReplaceAllString(shape, "n") }

func realReply(t *testing.T, name string) (*http.Response, string) {
	t.Helper()
	response, err := http.ReadResponse(bufio.NewReader(strings.NewReader(recorded(t, name+".reply"))), nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, string(body)
}

func sameHead(t *testing.T, got, want *http.Response) {
	t.Helper()
	if got.StatusCode != want.StatusCode {
		t.Errorf("status %d, the real one %d", got.StatusCode, want.StatusCode)
	}
	for _, name := range []string{"Server", "Vary", "Content-Type"} {
		if got.Header.Get(name) != want.Header.Get(name) {
			t.Errorf("%s is %q, the real one %q", name, got.Header.Get(name), want.Header.Get(name))
		}
	}
}

func TestVLLMRepliesHaveTheRealForm(t *testing.T) {
	t.Parallel()
	for name, request := range map[string]string{
		"completion-whole":       recorded(t, "completion-whole.request.json"),
		"completion-stream":      recorded(t, "completion-stream.request.json"),
		"error-above-vocabulary": strings.Replace(recorded(t, "completion-whole.request.json"), "1604", "999999", 1),
		"health-ready":           "",
	} {
		method, path := "POST", "/v1/completions"
		if name == "health-ready" {
			method, path = "GET", "/health"
		}
		got, body := asks(t, method, path, request)
		real, realBody := realReply(t, name)
		sameHead(t, got, real)
		events, realEvents := strings.Split(body, "\n\n"), strings.Split(realBody, "\n\n")
		if len(events) != len(realEvents) {
			t.Fatalf("%s: %d parts, the real reply has %d:\n%s", name, len(events), len(realEvents), body)
		}
		for i := range events {
			mine, theirs := strings.TrimPrefix(events[i], "data: "), strings.TrimPrefix(realEvents[i], "data: ")
			if theirs != "[DONE]" && theirs != "" {
				mine, theirs = oneEach(shape(t, mine)), oneEach(shape(t, theirs))
			}
			if mine != theirs {
				t.Errorf("%s, part %d:\n%s\nthe real one:\n%s", name, i+1, mine, theirs)
			}
		}
	}
}

// in says that every one of these lines is among the real ones, in their order.
func inOrder(t *testing.T, mine, real []string) {
	t.Helper()
	at := 0
	for _, line := range mine {
		found := slices.Index(real[at:], line)
		if found < 0 {
			t.Errorf("the real page has no such line here: %s", line)
			continue
		}
		at += found
	}
}

var floatValue = regexp.MustCompile(` [0-9]+\.[0-9]+(e\+[0-9]+)?$`)

func TestVLLMMetricsHaveTheRealForm(t *testing.T) {
	t.Parallel()
	response, page := asks(t, "GET", "/metrics", "")
	if response.StatusCode != 200 {
		t.Fatal(response.Status)
	}
	lines := func(text string) (all []string) {
		for line := range strings.Lines(text) {
			line = strings.TrimSuffix(line, "\n")
			if !strings.HasPrefix(line, "#") {
				if !floatValue.MatchString(line) {
					t.Errorf("not a number as Python writes it: %s", line)
				}
				line = floatValue.ReplaceAllString(line, " V")
			}
			all = append(all, line)
		}
		return all
	}
	inOrder(t, lines(page), lines(recorded(t, "metrics.txt")))
}

// The log of one question, and of its start.
func TestVLLMLogHasTheRealForm(t *testing.T) {
	t.Parallel()
	f := serveVLLM(t, honestOptions(t, "none", vllmMemory))
	if _, err := f.client.Ask(context.Background(), []int{1, 2, 3}, 3); err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(f.log.read())
	if err != nil {
		t.Fatal(err)
	}
	mine := strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
	real := strings.Split(recorded(t, "server.log"), "\n")
	var forms []string
	for _, line := range real {
		forms = append(forms, form(line))
	}
	for _, line := range mine[2:] { // the line that ends the start, and the steps
		if !slices.Contains(forms, form(line)) {
			t.Errorf("no real line has this form: %s", line)
		}
	}
	for i, after := range []string{"non-default args: {", " with config: "} {
		head, list, _ := strings.Cut(mine[i], after)
		realHead, realList, found := strings.Cut(real[i], after)
		if !found || form(head) != form(realHead) {
			t.Errorf("line %d begins %q, the real one %q", i+1, head, realHead)
		}
		// Each word as it stands in the real line, and after the one before it.
		rest := form(realList)
		for _, word := range words(form(list), i) {
			at := strings.Index(rest, word)
			if at < 0 {
				t.Errorf("line %d: the real line has no %q after the words before it", i+1, word)
				continue
			}
			rest = rest[at+len(word):]
		}
	}
}

// words cuts a line of settings at its commas. The last value of each is left
// open: the real dictionaries go on.
func words(list string, line int) []string {
	all := strings.Split(strings.TrimSuffix(list, "}"), ", ")
	if line == 0 {
		// The port is the server's, and the real line has the folder's words first.
		all = slices.DeleteFunc(all, func(w string) bool { return strings.HasPrefix(w, "'host'") })
	}
	return all
}

// The real server refuses and cuts short in these ways, and the client must see
// the same from the fake.
func TestVLLMRefusesAsTheRealOne(t *testing.T) {
	t.Parallel()
	f := serveVLLM(t, honestOptions(t, "none", vllmMemory))
	for says, send := range map[string][]int{
		"maximum context length is 256":        slices.Repeat([]int{100}, 300),
		"Token id 999999 is out of vocabulary": {999999},
		"4 tokens, 8 were asked for":           slices.Repeat([]int{100}, 252),
	} {
		_, err := f.client.Ask(context.Background(), send, 8)
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("want %q: %v", says, err)
		}
	}
	err := f.client.Stream(context.Background(), []int{999999}, 8, func(client.Event) {})
	if err == nil || !strings.Contains(err.Error(), "400 Bad Request") {
		t.Error(err)
	}
	small := serveVLLM(t, honestOptions(t, "none", 3))
	_, err = small.client.Ask(context.Background(), slices.Repeat([]int{1}, 60), 8)
	if err == nil || !strings.Contains(err.Error(), "needs 3 blocks, there are 2") {
		t.Error(err)
	}
	for _, body := range []string{
		"{", `{"model":"other"}`, `{"model":"m","prompt":[1],"max_tokens":1,"temperature":1}`,
		`{"model":"m","prompt":[],"max_tokens":1,"temperature":0,"ignore_eos":true,"return_token_ids":true}`,
	} {
		if response, _ := asks(t, "POST", "/v1/completions", body); response.StatusCode != 400 {
			t.Errorf("%s: %s", body, response.Status)
		}
	}
}

// The real server answers only a question that says it is JSON. The fake did not
// ask, and so no test saw that the tool did not say it.
func TestVLLMWantsJSONSaid(t *testing.T) {
	t.Parallel()
	const question = `{"model":"m","prompt":[1],"max_tokens":1,"temperature":0,"ignore_eos":true,"return_token_ids":true}`
	const refusal = `{"error":{"message":"1 validation error:\n  Unsupported Media Type: Only 'application/json' is allowed",` +
		`"type":"Bad Request","param":null,"code":400}}`
	for kind, want := range map[string]int{
		"application/json": 200, "Application/JSON; charset=utf-8": 200,
		"": 400, "text/plain": 400, "application/jsonl": 400, "text/plain; application/json": 400,
		"application/json ;charset=utf-8": 400,
	} {
		response, body := asksAs(t, kind, "POST", "/v1/completions", question)
		if response.StatusCode != want {
			t.Errorf("type %q: %s, want %d", kind, response.Status, want)
		}
		if want == 400 && body != refusal {
			t.Errorf("type %q: got %s, want %s", kind, body, refusal)
		}
	}
}

func TestVLLMRefusesAtTheStart(t *testing.T) {
	t.Parallel()
	good := honestOptions(t, "none", 8)
	good.Log = &bytes.Buffer{}
	for says, change := range map[string]func(o *VLLMOptions){
		`no lie "nothing"`:     func(o *VLLMOptions) { o.Lie = "nothing" },
		"blocks 1":             func(o *VLLMOptions) { o.Blocks = 1 },
		"max model length 0":   func(o *VLLMOptions) { o.MaxModelLen = 0 },
		"max batched tokens 0": func(o *VLLMOptions) { o.MaxBatched = 0 },
		`dtype "half"`:         func(o *VLLMOptions) { o.Dtype = "half" },
		"a state folder":       func(o *VLLMOptions) { o.State = "" },
		"and a log":            func(o *VLLMOptions) { o.Log = nil },
		"number of starts":     func(o *VLLMOptions) { o.State += "/no/such" },
		"writing its log":      func(o *VLLMOptions) { o.Log = full{} },
	} {
		o := good
		change(&o)
		if _, err := NewVLLM(o); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("want %q: %v", says, err)
		}
	}
}

type full struct{}

func (full) Write([]byte) (int, error) { return 0, fmt.Errorf("no space left") }
