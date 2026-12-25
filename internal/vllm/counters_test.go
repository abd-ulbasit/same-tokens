package vllm

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// serve starts a server on this machine and returns a client for it.
func serve(t *testing.T, handler http.HandlerFunc) Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return Client{Port: server.Listener.Addr().(*net.TCPAddr).Port}
}

func page(t *testing.T, text string) (record.Counters, error) {
	return serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/metrics" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(text))
	}).Counters(context.Background())
}

func TestCountersOfARealPage(t *testing.T) {
	got, err := page(t, readFile(t, "metrics.txt"))
	want := record.Counters{Start: "1.79820417318e+09", Calls: 241, Read: 354, Written: 1024, Pushed: 10}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v; want %+v", got, err, want)
	}
}

// On a Mac the server's page has no start mark: the library gives it on Linux
// alone. So the real page of a Mac is refused, and with the mark put in by hand
// its numbers are those of eight questions with three push-outs.
func TestARealPageOfAMac(t *testing.T) {
	mac := readFile(t, "metrics-mac.txt")
	got, err := page(t, mac)
	if err == nil || !strings.Contains(err.Error(), "process_start_time_seconds is missing") || got != (record.Counters{}) {
		t.Errorf("%+v, %v", got, err)
	}
	got, err = page(t, mac+"process_start_time_seconds 1\n") // handmade
	want := record.Counters{Start: "1", Calls: 168, Read: 73, Written: 1024, Pushed: 3}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v; want %+v", got, err, want)
	}
}

// line is the real line of a counter.
func line(t *testing.T, text, name string) string {
	t.Helper()
	for l := range strings.Lines(text) {
		if strings.HasPrefix(l, name+"{") || strings.HasPrefix(l, name+" ") {
			return l
		}
	}
	t.Fatalf("no line of %s", name)
	return ""
}

var wanted = []string{"process_start_time_seconds", "vllm:iteration_tokens_total_count",
	"vllm:prompt_tokens_total", "vllm:generation_tokens_total", "vllm:num_preemptions_total",
	"vllm:prompt_tokens_cached_total", "vllm:prefix_cache_queries_total"}

// Each number is read from the line of its own name. Without that line it is
// an error, also with others of nearly the same name, and so it is with two.
func TestCounterMissingOrTwice(t *testing.T) {
	real := readFile(t, "metrics.txt")
	for _, name := range wanted {
		l := line(t, real, name)
		for what, text := range map[string]string{
			"missing": strings.Replace(real, l, "", 1),
			"twice":   real + strings.Replace(l, `engine="0"`, `engine="1"`, 1),
		} {
			got, err := page(t, text)
			if err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), what) ||
				got != (record.Counters{}) {
				t.Errorf("%s %s: %+v, %v", name, what, got, err)
			}
		}
	}
}

// The cache's two counters go into one number: either of them shows it.
func TestCachedIsBoth(t *testing.T) {
	real := readFile(t, "metrics.txt")
	for name, value := range map[string]string{"vllm:prompt_tokens_cached_total": "7", "vllm:prefix_cache_queries_total": "5"} {
		l := line(t, real, name)
		got, err := page(t, strings.Replace(real, l, strings.Replace(l, "} 0.0", "} "+value+".0", 1), 1))
		if err != nil || value != map[int64]string{7: "7", 5: "5"}[got.Cached] {
			t.Errorf("%s: %d, %v", name, got.Cached, err)
		}
	}
}

// Python writes a number of ten million and more with an exponent, and all its
// digits.
func TestCounterValues(t *testing.T) {
	real := readFile(t, "metrics.txt")
	l := line(t, real, "vllm:prompt_tokens_total")
	with := func(value string) string {
		return strings.Replace(real, l, strings.Replace(l, "354.0", value, 1), 1)
	}
	// The forms of floatToGoString in prometheus_client: from a million on.
	for value, want := range map[string]int64{"999999.0": 999999, "1e+06": 1000000, "1.234567e+06": 1234567,
		"1.2345678e+07": 12345678} {
		if got, err := page(t, with(value)); err != nil || got.Read != want {
			t.Errorf("%s: %d, %v", value, got.Read, err)
		}
	}
	for _, value := range []string{"354.5", "-354.0", "NaN", "+Inf", "0x162p0", "3_54", "1e+300", "9.007199254740993e+15", "354.0 17", ""} {
		got, err := page(t, with(value))
		if err == nil || !strings.Contains(err.Error(), "vllm:prompt_tokens_total") || got != (record.Counters{}) {
			t.Errorf("%q: %+v, %v", value, got, err)
		}
	}
}

func TestPageThatIsCut(t *testing.T) {
	real := readFile(t, "metrics.txt")
	got, err := page(t, strings.TrimSuffix(real, "\n"))
	if err == nil || !strings.Contains(err.Error(), "cut off") || got != (record.Counters{}) {
		t.Errorf("%+v, %v", got, err)
	}
}

func FuzzCounters(f *testing.F) {
	f.Add(readFile(f, "metrics.txt"))
	f.Add("process_start_time_seconds 1\n")
	f.Fuzz(func(t *testing.T, text string) {
		got, err := parseCounters(text)
		if err != nil && got != (record.Counters{}) {
			t.Errorf("%+v beside %v", got, err)
		}
		if err == nil && (got.Start == "" || min(got.Calls, got.Read, got.Cached, got.Written, got.Pushed) < 0) {
			t.Errorf("%q: %+v", text, got)
		}
	})
}
