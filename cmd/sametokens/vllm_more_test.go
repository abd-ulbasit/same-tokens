package main

// The rows of the table "For vLLM" that are told by file: the file of an honest
// run, with one number changed as the lie would have changed it, judged by
// "show". And the runs again with requests and servers that are late.

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func copyOf(t *testing.T, r record.Record) record.Record {
	t.Helper()
	again, err := record.Read(bytes.NewReader(writtenAs(t, r)))
	if err != nil {
		t.Fatal(err)
	}
	return again
}

// sums are the sums of the log after the first run of this situation.
func sums(t *testing.T, r *record.Record, situation string) *record.Run {
	t.Helper()
	at := slices.IndexFunc(r.Runs, func(run record.Run) bool { return run.Situation == situation })
	if at < 0 || r.Runs[at].After.Steps == nil {
		t.Fatalf("no run %q with a log", situation)
	}
	return &r.Runs[at]
}

func TestVLLMFileChangedByHand(t *testing.T) {
	t.Parallel()
	run := runVLLM(t, vllmPlan{lie: "none"})
	holdVLLM(t, run.shown, run.record, vllmVerdict{})
	const lines = "a line is missing, doubled, cut off, of another shape or of another server"
	together := func(code judge.Code, says string) vllmVerdict { return inRows(code, says, "together, run 1") }
	low := func(code judge.Code, says string) vllmVerdict { return inRows(code, says, "too little memory") }
	killed := func(code judge.Code, says string) vllmVerdict { return inRows(code, says, "killed, cut 32") }
	for name, c := range map[string]struct {
		want   vllmVerdict
		change func(t *testing.T, r *record.Record)
	}{
		"log-lacks-a-line": {together(judge.LogDiffers, lines), func(t *testing.T, r *record.Record) {
			sums(t, r, record.Together).After.Steps.Lines--
		}},
		"log-has-a-line-twice": {together(judge.LogDiffers, lines), func(t *testing.T, r *record.Record) {
			sums(t, r, record.Together).After.Steps.Lines++
		}},
		"log-line-of-another-server": {together(judge.LogDiffers, lines), func(t *testing.T, r *record.Record) {
			sums(t, r, record.Together).After.Steps.Odd = 1
		}},
		"hides-a-read": {low(judge.LogDiffers, "reads for 6 questions"), func(t *testing.T, r *record.Record) {
			steps := sums(t, r, record.LowMemory).After.Steps
			steps.Reads, steps.Next = steps.Reads-1, steps.Next+1
		}},
		"pushes-in-secret": {low(judge.LogDiffers, "reads for 6 questions"), func(t *testing.T, r *record.Record) {
			sums(t, r, record.LowMemory).After.Pushed--
		}},
		"reads-more": {together(judge.Uncounted, "context tokens more than were read"), func(t *testing.T, r *record.Record) {
			sums(t, r, record.Together).After.Steps.Context += 50
		}},
		// Taken on trust, see the design: after a push-out no counter says how
		// many context tokens there had to be, so a few too many pass. Nobody
		// may say that they are found.
		"50 more context tokens pass with too little memory": {vllmVerdict{}, func(t *testing.T, r *record.Record) {
			sums(t, r, record.LowMemory).After.Steps.Context += 50
		}},
		"5,000 more with too little memory": {low(judge.Uncounted, "more than a question of"), func(t *testing.T, r *record.Record) {
			sums(t, r, record.LowMemory).After.Steps.Context += 5000
		}},
		"First.Before changed by 1": {killed(judge.LogDiffers, "did not stand where the file's last request to it left it"), func(_ *testing.T, r *record.Record) {
			r.Kills[1].First.Before.Lines++
		}},
		"uses-cache in the first half of a kill": {killed(judge.Cached, "the killed server's log has only"), func(_ *testing.T, r *record.Record) {
			r.Kills[1].First.After.Context--
		}},
	} {
		t.Run(name, func(t *testing.T) {
			changed := copyOf(t, run.record)
			c.change(t, &changed)
			holdVLLM(t, run.show(t, strings.ReplaceAll(name, " ", "-"), changed), changed, c.want)
		})
	}
}

// One request at a time, under a log that says 2048: the questions sent together
// waited in line, and no row says anything else of them.
func TestVLLMOneTokenByFile(t *testing.T) {
	t.Parallel()
	run := runVLLM(t, vllmPlan{lie: "one-token"})
	changed := copyOf(t, run.record)
	for i := range changed.Servers {
		s := &changed.Servers[i]
		s.Info = strings.Replace(s.Info, "max_num_batched_tokens=1 ", "max_num_batched_tokens=2048 ", 1)
	}
	want := inRows(judge.NotTogether, "not served together", "together, run 1", "together, run 2")
	want.rows["too little memory"] = vllmRefusal{judge.NotPushedOut, "nobody was pushed out"}
	holdVLLM(t, run.show(t, "seen-2048", changed), changed, want)
}

// Nothing here may depend on who is faster: a server that starts late, and every
// second request late, change nothing.
func TestVLLMLate(t *testing.T) {
	t.Parallel()
	for late, lie := range map[string]string{"50ms": "none", "200ms": "pushes-in-secret"} {
		t.Run(late, func(t *testing.T) {
			t.Parallel()
			sleep := map[string]string{"50ms": "sleep 0.05", "200ms": "sleep 0.2"}[late]
			run := runVLLM(t, vllmPlan{lie: lie, late: late, first: sleep})
			holdVLLM(t, run.shown, run.record, vllmDesign[lie].want)
			checkVLLMLie(t, lie, run)
		})
	}
}
