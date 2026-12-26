package fake

// GET /metrics, in the names and form of the library vLLM uses: a HELP and a
// TYPE line, every number with a point or an exponent. Only a part of the page.

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// pythonFloat writes a number as the Python library of vLLM's metrics does:
// with an exponent from a million on, else with a point.
func pythonFloat(v float64) string {
	if v >= 1e6 {
		return strconv.FormatFloat(v, 'e', -1, 64)
	}
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".0"
	}
	return text
}

const vllmLabels = `engine="0",model_name="m"`

// startedAt is the mark of the start: a time, another one for every start.
func startedAt(start int) float64 { return float64(179820417000+start) / 100 }

func (s *vllmServer) metrics(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	c := s.line.counters
	s.mu.Unlock()
	vllmHeader(w)
	w.Header().Set("Content-Type", "text/plain; version=1.0.0; charset=utf-8")
	writeVLLMMetrics(w, c, startedAt(s.start))
}

func writeVLLMMetrics(w io.Writer, c vllmCounters, start float64) {
	head := func(name, kind, help string) {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
	}
	line := func(name, labels string, value float64) {
		fmt.Fprintf(w, "%s{%s} %s\n", name, labels, pythonFloat(value))
	}
	head("process_start_time_seconds", "gauge", "Start time of the process since unix epoch in seconds.")
	fmt.Fprintf(w, "process_start_time_seconds %s\n", pythonFloat(start))
	for _, counter := range []struct {
		name, help string
		value      int
	}{
		{"prefix_cache_queries", "Prefix cache queries, in terms of number of queried tokens.", 0},
		{"num_preemptions", "Cumulative number of preemption from the engine.", c.pushed},
		{"prompt_tokens", "Number of prefill tokens processed.", c.read},
		{"prompt_tokens_cached", "Number of cached prompt tokens (local + external).", 0},
		{"generation_tokens", "Number of generation tokens processed.", c.written},
	} {
		head("vllm:"+counter.name+"_total", "counter", counter.help)
		line("vllm:"+counter.name+"_total", vllmLabels, float64(counter.value))
		head("vllm:"+counter.name+"_created", "gauge", counter.help)
		line("vllm:"+counter.name+"_created", vllmLabels, start)
	}
	const name, help = "vllm:iteration_tokens_total", "Histogram of number of tokens per engine_step."
	head(name, "histogram", help)
	// Every step is put in the widest bucket: no one here reads the others.
	for _, bucket := range []struct {
		le    string
		count int
	}{{"1.0", 0}, {"8.0", 0}, {"+Inf", c.calls}} {
		line(name+"_bucket", `engine="0",le="`+bucket.le+`",model_name="m"`, float64(bucket.count))
	}
	line(name+"_count", vllmLabels, float64(c.calls))
	line(name+"_sum", vllmLabels, float64(c.read+c.written))
	head(name+"_created", "gauge", help)
	line(name+"_created", vllmLabels, start)
}
