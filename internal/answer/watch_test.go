package answer

import (
	"slices"
	"testing"
	"time"
)

// TestWatchingChangesNothing: every position that is read, watched and not. The
// numbers handed to Watch are the engine's own, the stored values among them,
// so a Watch that wrote to them would change the answer it is there to check.
func TestWatchingChangesNothing(t *testing.T) {
	m, questions := tiny(t)
	for i, q := range questions {
		settings := Settings{Length: len(q.Answer), Threads: 1}
		plain, err := Run(m, pool(16, 5), q.Prompt, settings)
		if err != nil {
			t.Fatalf("question %d: %v", i+1, err)
		}
		for position := range len(q.Prompt) + len(q.Answer) - 1 {
			settings.Watch = append(settings.Watch, position)
		}
		watched, err := Run(m, pool(16, 5), q.Prompt, settings)
		if err != nil {
			t.Fatalf("question %d, watched: %v", i+1, err)
		}
		if !slices.Equal(watched.Tokens, plain.Tokens) {
			t.Errorf("question %d: watched tokens %v, not watched %v", i+1, watched.Tokens, plain.Tokens)
		}
		if !slices.Equal(watched.Fingerprints, plain.Fingerprints) {
			t.Errorf("question %d: watching changed a fingerprint", i+1)
		}
		if watched.LargestStep != plain.LargestStep {
			t.Errorf("question %d: largest step %d watched, %d not", i+1, watched.LargestStep, plain.LargestStep)
		}
	}
}

// TestClockStartsBeforeTheQuestion: the speed rule counts the time of reading
// the question. No bound on real durations would hold on every machine, so the
// clock of the start is replaced: it is set back an hour, which First and Last
// then have to show, and it looks whether the pool's one block is still there,
// which it is only before the question is sent.
func TestClockStartsBeforeTheQuestion(t *testing.T) {
	m, questions := tiny(t)
	p := pool(16, 1)
	now = func() time.Time {
		if b := p.Take(); b == nil {
			t.Error("the clock was read for the start when the question had begun")
		} else {
			p.Give(b)
		}
		return time.Now().Add(-time.Hour)
	}
	defer func() { now = time.Now }()
	got, err := Run(m, p, questions[3].Prompt, Settings{Length: 1, Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got.First < 3600 || got.Last < 3600 {
		t.Errorf("first %g s, last %g s: not counted from the start", got.First, got.Last)
	}
}

// 16 tokens and an answer of 1 read positions 0 to 15: one block of 16.
func TestTakesNoBlockTooMany(t *testing.T) {
	m, _ := tiny(t)
	question := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	if _, err := Run(m, pool(16, 1), question, Settings{Length: 1, Threads: 1}); err != nil {
		t.Fatal(err)
	}
}
