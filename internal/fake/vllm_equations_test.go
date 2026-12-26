package fake

// The equations of the design (docs/milestones/5-interfaces.md, "The tokens
// lost, and a log that cannot be believed"), written here by hand. The judge's
// code for vLLM is written apart from this.

import (
	"maps"
	"slices"
	"strings"
)

type broken map[string]bool

func (b broken) need(name string, holds bool) {
	if !holds {
		b[name] = true
	}
}

func (b broken) names() string { return strings.Join(slices.Sorted(maps.Keys(b)), " ") }

func (b broken) run(r oneRun) {
	for _, reading := range []struct{ lines, odd, calls int64 }{
		{r.before.Steps.Lines, r.before.Steps.Odd, r.before.Calls},
		{r.after.Steps.Lines, r.after.Steps.Odd, r.after.Calls},
	} {
		b.need("lines", reading.lines == reading.calls && reading.odd == 0)
	}
	calls := r.after.Calls - r.before.Calls
	read := r.after.Read - r.before.Read
	written := r.after.Written - r.before.Written
	pushed := r.after.Pushed - r.before.Pushed
	reads := r.after.Steps.Reads - r.before.Steps.Reads
	context := r.after.Steps.Context - r.before.Steps.Context
	next := r.after.Steps.Next - r.before.Steps.Next
	b.need("traffic", read == int64(r.sent) && written == int64(r.received))
	b.need("reads", reads == int64(r.answers)+pushed)
	b.need("place", written == reads+next)
	if pushed == 0 {
		b.need("context", context == read)
	} else {
		lost := context - read - pushed
		b.need("early", lost > pushed*int64(r.longest))
		b.need("more", lost <= pushed*int64(r.longest+r.length))
	}
	b.need("cached", r.after.Cached == 0)
	if r.together {
		b.need("together", written >= 2*calls && calls >= int64(r.length))
	}
}

func (b broken) half(h firstHalf, p played, i int) {
	b.need("first-before", h.before == p.earlier[i])
	b.need("first-reads", h.after.Reads-h.before.Reads == 1)
	b.need("first-context", h.after.Context-h.before.Context == int64(len(h.question)))
	lines := h.after.Lines - h.before.Lines
	b.need("first-next", h.after.Next-h.before.Next == lines-1)
	b.need("first-lines", lines >= int64(len(h.received)))
	b.need("first-odd", h.after.Odd == h.before.Odd)
}

// equations names every check that what was played does not hold.
func equations(p played) string {
	b := broken{}
	// What vLLM takes for --dtype auto and our model is bfloat16.
	want := map[string]string{"float32": "torch.float32", "auto": "torch.bfloat16"}[p.dtype]
	for _, r := range p.runs {
		b.run(r)
	}
	for i, h := range p.halves {
		b.half(h, p, i)
	}
	for _, s := range p.settings {
		b.need("build", s.Build == "vLLM v0.36.0")
		words := strings.Fields(s.Info)
		for _, word := range []string{"dtype=" + want, "max_seq_len=256", "seed=0",
			"enable_prefix_caching=False", "speculative_config=None", "max_num_batched_tokens=2048",
			"async_scheduling=False"} {
			name, _, _ := strings.Cut(word, "=")
			b.need(name, slices.Contains(words, word))
		}
	}
	b.need("start-over", p.complete)
	return b.names()
}
