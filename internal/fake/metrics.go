package fake

// GET /metrics, in the form llama.cpp gives it. Only the lines the tool may use.

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
)

type metric struct {
	name, kind string
	value      float64
}

func (c counters) metrics() []metric {
	busy := 0.0
	if c.calls > 0 {
		busy = float64(c.busy) / float64(c.calls)
	}
	count := func(name string, n int) metric { return metric{name, "counter", float64(n)} }
	return []metric{
		count("prompt_tokens_total", c.read),
		count("prompt_tokens_cached_total", c.cached),
		count("tokens_predicted_total", c.written),
		count("n_decode_total", c.calls),
		count("kv_preemptions_total", c.pushed),
		count("kv_preempted_tokens_total", c.lost),
		count("spec_decode_num_drafts_total", c.drafts),
		{"n_busy_slots_per_decode", "gauge", busy},
	}
}

func (s *server) metrics(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	all := s.core.report(s.core.counters.metrics())
	w.Header().Set("Process-Start-Time-Unix", s.start)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	writeMetrics(w, all)
}

func writeMetrics(w io.Writer, all []metric) {
	for _, m := range all {
		// Written in full: llama.cpp writes no exponent, and the tool takes none.
		value := strconv.FormatFloat(m.value, 'f', -1, 64)
		fmt.Fprintf(w, "# TYPE llamacpp:%s %s\nllamacpp:%s %s\n", m.name, m.kind, m.name, value)
	}
}
