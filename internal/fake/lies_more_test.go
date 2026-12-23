package fake

// What the comparison in lies_test.go cannot see.

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/llama"
)

// The mark repeats for the server that follows a killed one, and only then.
func TestSameStartMark(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	var marks []string
	for _, killed := range []bool{false, false, true, true, false} {
		if killed { // the server before this one was answering when it ended
			if err := setMark(state, true); err != nil {
				t.Fatal(err)
			}
		}
		_, mark := metrics(t, serve(t, Options{Lie: "same-start-mark", State: state}))
		marks = append(marks, mark)
	}
	if want := []string{"1", "2", "2", "2", "5"}; !slices.Equal(marks, want) {
		t.Errorf("start marks %v, want %v", marks, want)
	}
}

// The first token a request writes after it was pushed out is wrong, once. No
// other token is. The scheduler is driven by hand, so that this has no timing.
func TestWrongAfterPush(t *testing.T) {
	for _, memory := range []int{200, 4096} {
		s, err := newServer(Options{Lie: "wrong-after-push", Slots: 8, Memory: memory, Limit: 512,
			State: t.TempDir(), Log: io.Discard})
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range questions(8, 5) {
			s.core.add(newRequest(q, 40))
		}
		wrong, first := 0, 0 // wrong tokens, and the pushed requests seen writing
		written := map[*request]bool{}
		for s.core.hasWork() {
			for _, r := range s.core.turn() {
				n := len(r.tokens)
				after := r.pushes > 0 && !written[r]
				if after {
					written[r], first = true, first+1
				}
				if r.tokens[n-1] != next(r.tokens[:n-1]) {
					wrong++
					if !after || first != 1 {
						t.Errorf("memory %d: a wrong token that was not the first after a push", memory)
					}
				}
			}
		}
		pushes := memory == 200
		if (s.core.pushed > 0) != pushes || (wrong == 1) != pushes || wrong > 1 {
			t.Errorf("memory %d: pushed %d, %d wrong tokens", memory, s.core.pushed, wrong)
		}
	}
}

// The tool's own client must be able to read what a lying server says. One that
// it cannot read would be refused for that, and not for its lie.
func TestTheToolCanRead(t *testing.T) {
	t.Parallel()
	for _, lie := range Lies() {
		if lie == "hangs-at-start" {
			continue
		}
		f := serve(t, Options{Lie: lie})
		client := llama.Client{Port: port(t, f)}
		for range 2 {
			_, err := client.Counters(t.Context())
			if missing := err != nil && strings.Contains(err.Error(), "is missing"); (err != nil) != (lie == "no-counter") || missing != (err != nil) {
				t.Errorf("%s: %v", lie, err)
			}
		}
		if _, _, err := llama.ReadLog(strings.NewReader(f.log.String())); err != nil {
			t.Errorf("%s: reading the log: %v", lie, err)
		}
	}
}
