package fake

import (
	"bufio"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const length = 128

func expect(t *testing.T, got map[string]int, want map[string]int) {
	t.Helper()
	for name, n := range want {
		if v, ok := got[name]; !ok || v != n {
			t.Errorf("%s is %d (there: %v), want %d", name, v, ok, n)
		}
	}
}

func total(asked [][]int) (tokens, longest int) {
	for _, q := range asked {
		tokens, longest = tokens+len(q), max(longest, len(q))
	}
	return tokens, longest
}

func right(t *testing.T, asked [][]int, answers []event) {
	t.Helper()
	for i, a := range answers {
		if !slices.Equal(a.Tokens, ruleAnswer(asked[i], length)) {
			t.Errorf("question %d: wrong tokens %v", i, a.Tokens)
		}
		if a.Predicted != length || !a.Stop || a.Timings.CacheN != 0 {
			t.Errorf("question %d: %+v", i, a)
		}
	}
}

func TestOneAtATime(t *testing.T) {
	t.Parallel()
	f := serve(t, Options{})
	asked := questions(6, 5)
	var answers []event
	for _, q := range asked {
		answers = append(answers, ask(t, f, q, length))
	}
	right(t, asked, answers)
	read, _ := total(asked)
	got, _ := metrics(t, f)
	expect(t, got, map[string]int{
		"n_decode_total": 6 * length, "prompt_tokens_total": read, "tokens_predicted_total": 6 * length,
		"prompt_tokens_cached_total": 0, "kv_preemptions_total": 0, "kv_preempted_tokens_total": 0,
		"spec_decode_num_drafts_total": 0, "n_busy_slots_per_decode": 1,
	})
}

func TestTogether(t *testing.T) {
	t.Parallel()
	f := serve(t, Options{})
	asked := questions(8, 5)
	right(t, asked, askAll(t, f, asked, length))
	read, _ := total(asked)
	got, _ := metrics(t, f)
	expect(t, got, map[string]int{
		"prompt_tokens_total": read, "tokens_predicted_total": 8 * length,
		"kv_preemptions_total": 0, "kv_preempted_tokens_total": 0,
	})
	// The last request to arrive still needs a call for each of its tokens.
	if calls := got["n_decode_total"]; calls < length || calls > 8*length/2 {
		t.Errorf("%d calls: not together", calls)
	}
}

func TestLittleMemory(t *testing.T) {
	t.Parallel()
	f := serve(t, Options{Memory: 400})
	asked := questions(8, 5)
	right(t, asked, askAll(t, f, asked, length))
	read, longest := total(asked)
	got, _ := metrics(t, f)
	expect(t, got, map[string]int{"prompt_tokens_total": read, "tokens_predicted_total": 8 * length})
	pushed, lost := got["kv_preemptions_total"], got["kv_preempted_tokens_total"]
	if pushed == 0 || lost <= pushed*longest {
		t.Errorf("pushed %d, lost %d, longest question %d", pushed, lost, longest)
	}
}

func TestStream(t *testing.T) {
	t.Parallel()
	f := serve(t, Options{})
	question := []int{9906, 1, 2}
	response := post(t, f, body(question, 5, true))
	if kind := response.Header.Get("Content-Type"); kind != "text/event-stream" {
		t.Errorf("content type %q", kind)
	}
	all := events(t, response.Body)
	if len(all) != 6 {
		t.Fatalf("%d events", len(all))
	}
	var tokens []int
	for i, e := range all[:5] {
		if e.Stop || e.Predicted != i+1 || len(e.Tokens) != 1 || e.Content == "" {
			t.Errorf("event %d: %+v", i, e)
		}
		tokens = append(tokens, e.Tokens...)
	}
	if !slices.Equal(tokens, ruleAnswer(question, 5)) {
		t.Errorf("tokens %v", tokens)
	}
	if last := all[5]; !last.Stop || last.Predicted != 5 || len(last.Tokens) != 0 {
		t.Errorf("final event: %+v", last)
	}
}

func TestHealthStartMarkAndLog(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	first := serve(t, Options{State: state, Limit: 1})
	second := serve(t, Options{State: state})
	_, mark := metrics(t, first)
	_, other := metrics(t, second)
	if mark != "1" || other != "2" {
		t.Errorf("start marks %q and %q", mark, other)
	}
	response, err := http.Get(first.url + "/health")
	if err != nil || response.StatusCode != 200 {
		t.Fatal(response, err)
	}
	response.Body.Close()
	for _, line := range []string{
		" common_params_print_info: build ",
		" common_param: system_info: n_threads = 1 ",
		"llama_context: n_ubatch              = 1\n",
		"llama_context: kv_unified            = true\n",
		"(  4096 cells,  30 layers,  8/1 seqs)",
	} {
		if !strings.Contains(first.log.String(), line) {
			t.Errorf("the log has no %q:\n%s", line, first.log)
		}
	}
}

func marked(state string) bool {
	_, err := os.Stat(filepath.Join(state, markFile))
	return err == nil
}

func TestMarkWhileAnswering(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	f := serve(t, Options{State: state})
	response := post(t, f, body([]int{1}, 200, true))
	lines := bufio.NewReader(response.Body)
	if _, err := lines.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if !marked(state) {
		t.Error("an answer is in progress and there is no mark")
	}
	events(t, lines)
	if marked(state) {
		t.Error("the answer is complete and the mark is still there")
	}
}

// Whoever has a token may kill the server at once, so the mark has to be right
// before a token leaves. Here a token cannot leave until the test takes it.
func TestMarkBeforeTheTokens(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]int{"the answer goes on": 2, "the answer ends": 1} {
		state := t.TempDir()
		if err := setMark(state, want == 1); err != nil {
			t.Fatal(err)
		}
		s := &server{options: Options{State: state}, core: core{slots: 1, memory: 100, limit: 8}}
		r := newRequest([]int{1}, want)
		r.out = make(chan int)
		s.core.add(r)
		returned := make(chan struct{})
		go func() {
			defer close(returned)
			s.call()
		}()
		right := func() bool { return marked(state) == (want > 1) }
		for deadline := time.Now().Add(10 * time.Second); !right() && time.Now().Before(deadline); {
			time.Sleep(time.Millisecond)
		}
		if !right() {
			t.Errorf("%s: the token can leave and the mark is %v", name, marked(state))
		}
		<-r.out
		<-returned
	}
}

// A client that goes away ends its request, as it does on llama.cpp.
func TestClientGoesAway(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	f := serve(t, Options{State: state})
	response := post(t, f, body([]int{1}, 4000, true))
	if _, err := bufio.NewReader(response.Body).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(time.Millisecond) {
		got, _ := metrics(t, f)
		if written := got["tokens_predicted_total"]; written > 0 {
			if written >= 4000 || marked(state) {
				t.Errorf("written %d, marked %v", written, marked(state))
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the request was never ended")
		}
	}
}

func TestRefusedRequests(t *testing.T) {
	t.Parallel()
	f := serve(t, Options{Memory: 100})
	good := body([]int{1, 2}, 10, false)
	for name, bad := range map[string]string{
		"not JSON":          "{",
		"two values":        good + good,
		"an unknown field":  strings.Replace(good, `"stream"`, `"seed":1,"stream"`, 1),
		"no question":       body(nil, 10, false),
		"not a token":       body([]int{vocabulary}, 10, false),
		"a negative token":  body([]int{-1}, 10, false),
		"no length":         body([]int{1}, 0, false),
		"too long":          body([]int{1, 2}, 99, false),
		"too large a sum":   body([]int{1, 2}, int(^uint(0)>>1), false),
		"warm":              strings.Replace(good, `"temperature":0`, `"temperature":1`, 1),
		"stops":             strings.Replace(good, `"ignore_eos":true`, `"ignore_eos":false`, 1),
		"no tokens back":    strings.Replace(good, `"return_tokens":true`, `"return_tokens":false`, 1),
		"the cache is on":   strings.Replace(good, `"cache_prompt":false`, `"cache_prompt":true`, 1),
		"no times in event": strings.Replace(good, `"timings_per_token":true`, `"timings_per_token":false`, 1),
	} {
		if status := post(t, f, bad).StatusCode; status != 400 {
			t.Errorf("%s: status %d, want 400", name, status)
		}
	}
	if status := post(t, f, body([]int{1, 2}, 98, false)).StatusCode; status != 200 {
		t.Errorf("an answer that just fits: status %d", status)
	}
}

func TestNewRefuses(t *testing.T) {
	good := Options{Slots: 1, Memory: 1, Limit: 1, State: t.TempDir(), Log: os.Stderr}
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, startsFile), []byte("many"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, spoil := range map[string]func(*Options){
		"slots":  func(o *Options) { o.Slots = 0 },
		"memory": func(o *Options) { o.Memory = 0 },
		"limit":  func(o *Options) { o.Limit = 0 },
		"state":  func(o *Options) { o.State = "" },
		"log":    func(o *Options) { o.Log = nil },
		"lie":    func(o *Options) { o.Lie = "wrong-first" },
		"starts": func(o *Options) { o.State = broken },
	} {
		o := good
		spoil(&o)
		if _, err := New(o); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: error %v", name, err)
		}
	}
}

func FuzzCompletion(f *testing.F) {
	f.Add(body([]int{1, 2}, 3, false))
	f.Add(body([]int{1}, 2, true))
	f.Add(`{"prompt":[1e9],"n_predict":-1}`)
	server, err := New(Options{Slots: 1, Memory: 64, Limit: 1, State: f.TempDir(), Log: io.Discard})
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, sent string) {
		if status := handle(server, sent); status != 200 && status != 400 {
			t.Errorf("status %d for %q", status, sent)
		}
	})
}
