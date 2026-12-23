package fake

// What a client of the server sees, for the tests here.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type fixture struct {
	url  string
	log  *bytes.Buffer
	held *server // set by serveHeld, nil for serve
}

// serve starts a server. Zero values in o get ordinary ones.
func serve(t *testing.T, o Options) fixture {
	t.Helper()
	o, log := filled(t, o)
	handler, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return fixture{url: server.URL, log: log}
}

func filled(t *testing.T, o Options) (Options, *bytes.Buffer) {
	t.Helper()
	log := &bytes.Buffer{}
	o.Slots, o.Memory, o.Limit, o.Log = orElse(o.Slots, 8), orElse(o.Memory, 4096), orElse(o.Limit, 512), log
	if o.State == "" {
		o.State = t.TempDir()
	}
	return o, log
}

func orElse(n, other int) int {
	if n == 0 {
		return other
	}
	return n
}

type event struct {
	Content   string `json:"content"`
	Tokens    []int  `json:"tokens"`
	Stop      bool   `json:"stop"`
	Predicted int    `json:"tokens_predicted"`
	Timings   struct {
		CacheN int `json:"cache_n"`
	} `json:"timings"`
}

func body(question []int, length int, stream bool) string {
	b, _ := json.Marshal(map[string]any{
		"prompt": question, "n_predict": length, "temperature": 0, "ignore_eos": true,
		"return_tokens": true, "cache_prompt": false, "stream": stream, "timings_per_token": true,
	})
	return string(b)
}

func post(t *testing.T, f fixture, body string) *http.Response {
	t.Helper()
	response, err := http.Post(f.url+"/completion", "application/json", strings.NewReader(body))
	if err != nil {
		t.Error(err)
		t.FailNow()
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func ask(t *testing.T, f fixture, question []int, length int) event {
	t.Helper()
	var answer event
	response := post(t, f, body(question, length, false))
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil || response.StatusCode != 200 {
		t.Errorf("status %d, %v", response.StatusCode, err)
	}
	return answer
}

// events reads a stream to its end.
func events(t *testing.T, r io.Reader) []event {
	t.Helper()
	var all []event
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		var e event
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			t.Error(err)
		}
		all = append(all, e)
	}
	return all
}

// askAll asks every question at the same time. On a held server the first call
// is made only when all of them have arrived, however long that takes.
func askAll(t *testing.T, f fixture, asked [][]int, length int) []event {
	t.Helper()
	if f.held != nil {
		f.held.hold(t)
	}
	answers := make([]event, len(asked))
	var done sync.WaitGroup
	for i, q := range asked {
		done.Add(1)
		go func() {
			defer done.Done()
			answers[i] = ask(t, f, q, length)
		}()
	}
	if f.held != nil {
		f.held.release(t, len(asked))
	}
	done.Wait()
	return answers
}

// metrics returns the numbers of GET /metrics by name, and the start mark.
func metrics(t *testing.T, f fixture) (map[string]int, string) {
	t.Helper()
	response, err := http.Get(f.url + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	values := map[string]int{}
	lines := bufio.NewScanner(response.Body)
	for lines.Scan() {
		name, value, _ := strings.Cut(strings.TrimPrefix(lines.Text(), "llamacpp:"), " ")
		n, err := strconv.ParseFloat(value, 64)
		if err != nil {
			continue // a comment
		}
		// The tool takes a counter only as a whole number written in full.
		if strings.HasSuffix(name, "_total") && strings.Trim(value, "0123456789") != "" {
			t.Errorf("%s is written %q", name, value)
		}
		values[name] = int(n)
	}
	return values, response.Header.Get("Process-Start-Time-Unix")
}

func port(t *testing.T, f fixture) int {
	t.Helper()
	n, err := strconv.Atoi(f.url[strings.LastIndex(f.url, ":")+1:])
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// handle gives the server a request without a network.
func handle(server http.Handler, sent string) int {
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("POST", "/completion", strings.NewReader(sent)))
	return response.Code
}
