package fake

// What no reading from outside shows, or only by luck: who is pushed out, what a
// step that pushes out does not do, what is written before a token leaves, and
// the wait before the last one. Steps are made by hand, so nothing is timed.

import (
	"io"
	"slices"
	"testing"
	"time"
)

func handLine(usable int) *vllmLine {
	return &vllmLine{usable: usable, log: io.Discard, logSteps: true, vllmHabits: honestVLLM()}
}

func TestVLLMPushesOutTheYoungest(t *testing.T) {
	t.Parallel()
	l := handLine(4)
	var written []vllmStep
	l.write = func(_ *vllmLine, s vllmStep) { written = append(written, s) }
	// Each takes one block, and needs a second one for its second token.
	first := l.add(slices.Repeat([]int{1}, 32), 4)
	second := l.add(slices.Repeat([]int{2}, 32), 4)
	third := l.add(slices.Repeat([]int{3}, 32), 4)
	l.step()
	l.step()
	if !slices.Equal(l.running, []*vllmRequest{first, second}) || !slices.Equal(l.waiting, []*vllmRequest{third}) {
		t.Fatalf("running %v, waiting %v", l.running, l.waiting)
	}
	if got := written[1]; got.generating != 2 || got.reads != 0 || l.counters.pushed != 1 {
		t.Errorf("%+v, %d pushed out", got, l.counters.pushed)
	}
	// A request that waits needs room for all it has: nobody is let in before
	// the two are done, and then it reads all of it, once more.
	for range 3 {
		l.step()
	}
	if got := written[len(written)-1]; !got.again || got.reads != 1 || got.context != 33 || l.counters.read != 96 {
		t.Errorf("%+v, %d read", got, l.counters.read)
	}
}

// The line of a step is written before its token leaves, so that a server that
// is killed has a line for every token anybody got.
func TestVLLMWritesTheLineBeforeTheToken(t *testing.T) {
	t.Parallel()
	l := handLine(8)
	r := l.add([]int{1, 2}, 3)
	lines := 0
	l.write = func(*vllmLine, vllmStep) {
		if len(r.out) != lines {
			t.Errorf("%d tokens had left before line %d", len(r.out), lines+1)
		}
		lines++
	}
	for r.left() > 0 {
		l.step()
	}
	if lines != 3 || len(r.out) != 3 {
		t.Errorf("%d lines, %d tokens", lines, len(r.out))
	}
}

func TestVLLMWaitsBeforeTheLastTokenOfAStream(t *testing.T) {
	t.Parallel()
	for _, stream := range []bool{true, false} {
		o := honestOptions(t, "none", 8)
		o.Log, o.Pause = io.Discard, time.Hour
		s, err := newVLLMServer(o)
		if err != nil {
			t.Fatal(err)
		}
		s.line.add([]int{1}, 3).stream = stream
		var waits []time.Duration
		for range 3 {
			wait, _ := s.call() // nothing sleeps here
			waits = append(waits, wait)
		}
		want := []time.Duration{callCost, callCost, callCost}
		if stream {
			want[1] += time.Hour
		}
		if !slices.Equal(waits, want) {
			t.Errorf("stream %v: %v, want %v", stream, waits, want)
		}
	}
}
