package judge

// The 48 batches of the trial of vLLM, from both its runs
// (docs/evidence/milestone-5-vllm.txt has their links): the sums of the counters
// and of the log's lines, and no answers. Each batch had a part of a server's
// life; here each is held as if it were all of it. The tokens themselves are
// made up, only their number is that of the batch.

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

type batch struct {
	Batch                                                     string
	Answers, Sent, Received                                   int
	Calls, Read, Written, Pushed, Lines, Reads, Context, Next int64
	Lost                                                      int64 // as the script of the trial worked it out
	cached, odd                                               int64
}

const trialLongest = 74

func (b batch) subject() subject {
	length := b.Received / b.Answers
	server := record.Server{Start: "s", Build: "vLLM v0.36.0", Info: vllmInfo}
	s := subject{length: length, server: server, alone: server, known: true, features: "avx2"}
	for q := 1; q <= b.Answers; q++ {
		sent := b.Sent / b.Answers
		if q <= b.Sent%b.Answers {
			sent++
		}
		s.want = append(s.want, record.Answer{Question: q, Sent: make([]int, sent)})
		tokens := length
		if q == 1 {
			tokens += b.Received % b.Answers // none, unless a token was lost or made up
		}
		s.run.Answers = append(s.run.Answers, record.Answer{Question: q, Sent: make([]int, sent), Tokens: make([]int, tokens)})
	}
	s.run.Before = record.Counters{Start: "s", Steps: &record.Steps{}}
	s.run.After = record.Counters{Start: "s", Calls: b.Calls, Read: b.Read, Cached: b.cached, Written: b.Written, Pushed: b.Pushed,
		Steps: &record.Steps{Lines: b.Lines, Odd: b.odd, Reads: b.Reads, Context: b.Context, Next: b.Next}}
	return s
}

// code is what the rules of vLLM say of a batch: those of "too little memory"
// when somebody was pushed out, and else those of a run where nobody may be.
func (b batch) code() Code {
	k := kinds["vllm"]
	rules := append(append([]rule{}, k.every...), k.low(trialLongest)...)
	if b.Pushed == 0 {
		rules = append(append(append([]rule{}, k.every...), pushedOut), k.exact...)
	}
	if why := firstRefusal(b.subject(), rules...); why != nil {
		return why.code
	}
	return Counts
}

func trial(t *testing.T) []batch {
	t.Helper()
	data, err := os.ReadFile("testdata/vllm-trial.json")
	if err != nil {
		t.Fatal(err)
	}
	var batches []batch
	if err := json.Unmarshal(data, &batches); err != nil {
		t.Fatal(err)
	}
	return batches
}

// With 25, 29 and 33 blocks every push-out lost enough; with 21 and fewer not.
func tooFewBlocks(name string) bool {
	_, after, found := strings.Cut(name, "blocks ")
	number, _, _ := strings.Cut(after, ",")
	blocks, err := strconv.Atoi(number)
	return found && err == nil && blocks < 25
}

// The 12 numbers of a batch, each of which is made 1 less and 1 more.
var trialNumbers = map[string]func(b *batch, by int){
	"sent": func(b *batch, by int) { b.Sent += by }, "received": func(b *batch, by int) { b.Received += by },
	"calls": func(b *batch, by int) { b.Calls += int64(by) }, "read": func(b *batch, by int) { b.Read += int64(by) },
	"written": func(b *batch, by int) { b.Written += int64(by) }, "pushed": func(b *batch, by int) { b.Pushed += int64(by) },
	"cached": func(b *batch, by int) { b.cached += int64(by) }, "lines": func(b *batch, by int) { b.Lines += int64(by) },
	"odd": func(b *batch, by int) { b.odd += int64(by) }, "reads": func(b *batch, by int) { b.Reads += int64(by) },
	"context": func(b *batch, by int) { b.Context += int64(by) }, "next": func(b *batch, by int) { b.Next += int64(by) },
}

func TestTrialOfVLLM(t *testing.T) {
	batches := trial(t)
	counted, without, tries, passed := 0, 0, 0, 0
	for _, b := range batches {
		want := Counts
		if tooFewBlocks(b.Batch) {
			want = PushedTooEarly
		}
		if got := b.code(); got != want {
			t.Errorf("%s: %q, want %q", b.Batch, got, want)
		}
		if b.Pushed == 0 {
			without++
		} else if got := extraContext(b.subject()) - b.Pushed; got != b.Lost {
			t.Errorf("%s: %d tokens lost, the script had %d", b.Batch, got, b.Lost)
		}
		if want != Counts {
			continue
		}
		counted++
		for name, change := range trialNumbers {
			for _, by := range []int{-1, 1} {
				spoiled := b
				change(&spoiled, by)
				tries++
				// Context tokens after a push-out are what no counter holds.
				pass := spoiled.code() == Counts
				if pass != (name == "context" && b.Pushed > 0) {
					t.Errorf("%s: %s changed by %d: counts %v", b.Batch, name, by, pass)
				}
				if pass {
					passed++
				}
			}
		}
	}
	if len(batches) != 48 || without != 10 || counted != 32 || tries != 768 || passed != 44 {
		t.Errorf("%d batches, %d without a push-out, %d count; %d of %d changed numbers passed", len(batches), without, counted, passed, tries)
	}
}

// With 29 blocks 50 context tokens more pass, and 5,000 more never.
func TestTrialContextTokensOnTrust(t *testing.T) {
	seen := 0
	for _, b := range trial(t) {
		if !strings.Contains(b.Batch, "blocks 29,") {
			continue
		}
		seen++
		few, many := b, b
		few.Context += 50
		many.Context += 5000
		if few.code() != Counts || many.code() != Uncounted {
			t.Errorf("%s: 50 more %q, 5000 more %q", b.Batch, few.code(), many.code())
		}
	}
	if seen != 6 {
		t.Errorf("%d batches with 29 blocks, want 6", seen)
	}
}
