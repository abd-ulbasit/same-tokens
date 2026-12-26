package fake

import (
	"slices"
	"testing"
)

// Each lie, and every check it must fail. No other may fail.
var vllmBreaks = map[string]string{
	"none":                       "",
	"log-lacks-a-line":           "lines",
	"log-has-a-line-twice":       "lines",
	"log-line-of-another-server": "lines",
	"hides-a-read":               "reads",
	"pushes-in-secret":           "reads",
	// Nobody pushed out: any more is too much. With too little memory 50 more
	// are within what push-outs can lose, 5,000 are not.
	"reads-more":     "context first-context",
	"reads-far-more": "context first-context more",
	"uses-cache":     "context first-context",
	// Only the first kill: a server that answered no second half.
	"asked-before-the-kill": "first-before",
	"plans-ahead":           "async_scheduling",
	"cache-on":              "enable_prefix_caching",
	"drafts":                "speculative_config",
	"one-token":             "max_num_batched_tokens together",
	// Only the gate asks for the format: here auto was asked for.
	"other-format": "dtype",
}

func TestEveryLieOfVLLMHasItsCheck(t *testing.T) {
	var listed []string
	for lie := range vllmBreaks {
		listed = append(listed, lie)
	}
	slices.Sort(listed)
	if !slices.Equal(listed, VLLMLies()) {
		t.Errorf("the lies are %v, the checks are written for %v", VLLMLies(), listed)
	}
}

func TestVLLMLies(t *testing.T) {
	for lie, want := range vllmBreaks {
		t.Run(lie, func(t *testing.T) {
			t.Parallel()
			dtype := "float32"
			if lie == "other-format" {
				dtype = "auto"
			}
			p := play(t, lie, dtype)
			if got := equations(p); got != want {
				t.Errorf("fails %q, want %q", got, want)
			}
			if lie == "none" {
				honestPlay(t, p)
			}
		})
	}
}

// honestPlay: every answer is the rule's, and the situations are what their
// names say.
func honestPlay(t *testing.T, p played) {
	t.Helper()
	sends := vllmQuestions()
	for _, r := range p.runs[:4] {
		for i, got := range r.answered {
			if !slices.Equal(got, ruleAnswer(sends[i], vllmLength)) {
				t.Errorf("question %d: %v", i+1, got)
			}
		}
	}
	for i, r := range p.runs {
		pushed := r.after.Pushed - r.before.Pushed
		// The fourth run is the one with too little memory.
		if (i == 3) != (pushed >= 4) {
			t.Errorf("run %d: %d pushed out", i+1, pushed)
		}
		if lost := r.after.Steps.Context - r.before.Steps.Context - int64(r.sent) - pushed; lost !=
			r.after.Steps.Context-r.before.Steps.Context+r.after.Steps.Next-r.before.Steps.Next-
				(int64(r.sent)+int64(r.received)-int64(r.answers)) {
			t.Errorf("run %d: %d tokens lost, and the other sum says otherwise", i+1, lost)
		}
	}
	for i, h := range p.halves {
		if !slices.Equal(h.received, ruleAnswer(h.question, len(h.received))) {
			t.Errorf("kill %d: %v", i+1, h.received)
		}
	}
}

// Nobody says which format: an honest one takes bfloat16.
func TestVLLMTakesBFloat16ByItself(t *testing.T) {
	if got := equations(play(t, "none", "auto")); got != "" {
		t.Errorf("fails %q", got)
	}
}
