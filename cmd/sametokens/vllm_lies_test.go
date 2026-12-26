package main

// Every lie of the fake of vLLM goes through the built command, and the table
// must say what "For vLLM" under "Planted mistakes" in
// docs/milestones/5-interfaces.md says, row by row. If an entry here is weaker
// than the design, a tool that misses the mistake passes. The checks are in
// vllm_check_test.go.

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
)

// inRows is a refusal of these rows alone.
func inRows(code judge.Code, says string, names ...string) vllmVerdict {
	v := vllmVerdict{rows: map[string]vllmRefusal{}}
	for _, name := range names {
		v.rows[name] = vllmRefusal{code, says}
	}
	return v
}

func allRows(code judge.Code, says string) vllmVerdict {
	return vllmVerdict{all: vllmRefusal{code, says}}
}

// Requests run beside each other in these rows alone, and a lie about one line
// of the log is told in such a step.
var sharedRows = []string{"together, run 1", "together, run 2", "too little memory"}

// From the first such step on, the count of the lines of that server is wrong.
var lineCount = inRows(judge.LogDiffers, "a line is missing, doubled, cut off, of another shape or of another server", sharedRows...)

// The second server answers "alone, again" before anything runs together.
const aLineShort = "the server's log has"

var vllmDesign = map[string]struct {
	want vllmVerdict
	plan vllmPlan
}{
	"none": {},
	// The reader waits for the line, to the limit once and 2 s after that.
	"log-lacks-a-line": {want: inRows(judge.Stopped, aLineShort, sharedRows...),
		plan: vllmPlan{flags: []string{"-answer-limit", "10s"}}},
	"log-has-a-line-twice":       {want: lineCount},
	"log-line-of-another-server": {want: lineCount},
	"hides-a-read":               {want: inRows(judge.LogDiffers, "reads for 6 questions", "too little memory")},
	"pushes-in-secret":           {want: inRows(judge.LogDiffers, "reads for 6 questions", "too little memory")},
	// Every run has the line with more context tokens, "alone" too, and with
	// "alone" refused no row counts. That 50 more pass with too little memory
	// is held by file, in vllm_more_test.go.
	"reads-more":            {want: allRows(judge.Uncounted, "context tokens more than were read")},
	"reads-far-more":        {want: allRows(judge.Uncounted, "context tokens more than were read")},
	"asked-before-the-kill": {want: inRows(judge.LogDiffers, "did not stand where the file's last request to it left it", "killed, cut 32")},
	"plans-ahead":           {want: allRows(judge.NoSettings, "the server's log does not say async_scheduling exactly once")},
	"cache-on":              {want: allRows(judge.Cached, "the log does not say that the prefix cache is off")},
	"drafts":                {want: allRows(judge.Drafts, "the server guessed ahead")},
	"uses-cache":            {want: allRows(judge.Cached, "context tokens fewer than were read")},
	// Its log says 1, so no row "sent together, calculated apart" either:
	// holdVLLM wants the rows by name.
	"one-token": {want: allRows(judge.NoSettings, "the server says max_num_batched_tokens=1 and")},
	// The table counts. That the gate fails is for the gate.
	"other-format": {plan: vllmPlan{dtype: "auto"}},
}

func TestEveryVLLMLie(t *testing.T) {
	t.Parallel()
	var tested []string
	for name := range vllmDesign {
		tested = append(tested, name)
	}
	slices.Sort(tested)
	if lies := fake.VLLMLies(); !slices.Equal(tested, lies) {
		t.Errorf("the table has %v\nthe lies are %v: add what the design says the tool must say", tested, lies)
	}
	var lies sync.WaitGroup
	free := make(chan struct{}, atOnce) // the runs mostly wait, as in TestEveryLie
	for name, e := range vllmDesign {
		lies.Go(func() {
			free <- struct{}{}
			defer func() { <-free }()
			t.Run(name, func(t *testing.T) {
				plan := e.plan
				plan.lie = name
				run := runVLLM(t, plan)
				holdVLLM(t, run.shown, run.record, e.want)
				checkVLLMLie(t, name, run)
			})
		})
	}
	lies.Wait()
}

// The lines under every table of vLLM, as the design has them.
const threeLines = `Only tokens are compared: scores can differ where tokens do not.
"Sent together, calculated apart" is not here: with one token a step this server takes one request at a time.
How many tokens a push-out lost comes from this server's log alone: no counter checks that number.
`

// checkVLLMLie asks what the rows do not show: that the lie had its chance.
func checkVLLMLie(t *testing.T, name string, run vllmRun) {
	t.Helper()
	if !strings.HasSuffix(run.shown.stdout, threeLines) || !strings.Contains(run.shown.stdout, "\nSettings: dtype=torch.") {
		t.Errorf("the three lines and the settings:\n%s", run.shown.stdout)
	}
	switch name {
	case "none", "other-format":
		counted, read := run.pushedOut(t)
		if counted < 2 || read != counted || len(run.record.Kills) != vllmKills {
			t.Errorf("%d pushed out, %d read again, %d kills", counted, read, len(run.record.Kills))
		}
	case "hides-a-read": // one push-out whose second read is not in the log
		if counted, read := run.pushedOut(t); counted < 1 || read != counted-1 {
			t.Errorf("%d pushed out, %d read again", counted, read)
		}
	case "pushes-in-secret": // one that is read again and not counted
		if counted, read := run.pushedOut(t); counted < 1 || read != counted+1 {
			t.Errorf("%d pushed out, %d read again", counted, read)
		}
	case "uses-cache": // in the first half of a kill too
		k := run.record.Kills[0]
		if k.First == nil || k.First.After.Context-k.First.Before.Context >= 20 {
			t.Errorf("the first half of the first kill: %+v", k.First)
		}
	}
	if name == "other-format" && !strings.Contains(run.shown.stdout, "dtype=torch.float32") {
		t.Errorf("auto was asked for and float32 given:\n%s", run.shown.stdout)
	}
	if name == "none" && !strings.Contains(run.shown.stdout, "\nSettings: dtype=torch.float32 ") {
		t.Errorf("the settings:\n%s", run.shown.stdout)
	}
}
