package verdict

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// The questions come from the reference of the real model: their lengths decide
// what can be shared. The mutation job runs these tests over a thousand times, so
// the files are read once.
var readReference = sync.OnceValues(func() (Reference, error) {
	tokens, err1 := os.Open("../../reference/tokens.json")
	values, err2 := os.Open("../../reference/values.json")
	if err := errors.Join(err1, err2); err != nil {
		return Reference{}, err
	}
	defer tokens.Close()
	defer values.Close()
	return Read(tokens, values)
})

// realReference gives each test questions of its own to spoil. The layer values are shared.
func realReference(t *testing.T) Reference {
	t.Helper()
	want, err := readReference()
	if err != nil {
		t.Fatal(err)
	}
	want.Questions = slices.Clone(want.Questions)
	for i, q := range want.Questions {
		want.Questions[i].Prompt, want.Questions[i].Answer = slices.Clone(q.Prompt), slices.Clone(q.Answer)
	}
	return want
}

// threeRuns of the comparison, each true, on the fast path or not.
type compared struct {
	want              Reference
	alone, again, run report.Run
}

func (c compared) judge() (Seen, Differ, error) { return Together(c.want, c.alone, c.again, c.run) }

func printOf(question, k int) string { return fmt.Sprintf("%08x%08x", question, k) }

// answered gives every question its answer: odd ones that of the reference.
func answered(want Reference) []report.Answer {
	answers := make([]report.Answer, 32)
	for q := range answers {
		answers[q].Tokens = slices.Clone(want.Questions[q/2].Answer)
		for k := range 64 {
			answers[q].Fingerprints = append(answers[q].Fingerprints, printOf(q+1, k))
		}
	}
	return answers
}

// aloneRun is the log of each question alone with at most piece rows in a step.
func aloneRun(want Reference, threads, piece int) report.Run {
	run := report.Run{SHA256: want.SHA256, Threads: threads, LargestStep: piece, Answers: answered(want)}
	for q, question := range AskTogether(want).Questions {
		end := len(question) + 63
		for position := 0; position < end; {
			known := max(len(question), position+1)
			rows := min(piece, 16-position%16, known-position)
			run.Steps = append(run.Steps, [][3]int{{q + 1, position, rows}})
			position += rows
		}
	}
	run.Counted.Steps = len(run.Steps)
	for _, parts := range run.Steps {
		run.Counted.Rows += parts[0][2]
	}
	return run
}

// togetherRun is the log of the line of steps_sim_test.go: 8 at once, 32 rows.
// Only its log is used; the answers are those of answered.
func togetherRun(want Reference, blocks int, noTwo bool) report.Run {
	ask := AskTogether(want)
	asked := Asked{Questions: ask.Questions, Arrives: ask.Arrives, Positions: 16, Lengths: slices.Repeat([]int{64}, 32)}
	s := &sim{size: 16, together: 8, rows: 32, noTwo: noTwo}
	run := s.simulate(asked, blocks)
	run.SHA256, run.Threads, run.Answers = want.SHA256, 4, answered(want)
	h := handLog{run: run}
	h.count()
	return h.run
}

func safeRuns(t *testing.T) compared {
	want := realReference(t)
	return compared{want, aloneRun(want, 4, 1), aloneRun(want, 2, 7), togetherRun(want, 32, false)}
}

// otherPrint changes fingerprint k (from 0) of a question (from 1).
func otherPrint(run *report.Run, question, k int) {
	run.Answers[question-1].Fingerprints[k] = strings.Repeat("f", 16)
}

// fastRuns: question 1 differs after the 2 steps it had alone, as measured in
// the design's probes, and so does another question.
func fastRuns(t *testing.T) compared {
	c := safeRuns(t)
	c.run.Broken = "rule 1"
	for k := 2; k < 64; k++ {
		otherPrint(&c.run, 1, k)
	}
	otherPrint(&c.run, 2, 0)
	return c
}

func TestAskTogether(t *testing.T) {
	want := realReference(t)
	if err := TogetherReference(want); err != nil {
		t.Fatal(err)
	}
	ask := AskTogether(want)
	if ask.Length != 64 || len(ask.Questions) != 32 || len(ask.Arrives) != 32 || ask.Watch != nil {
		t.Fatalf("length %d, %d questions, %d arrivals, %d places", ask.Length, len(ask.Questions), len(ask.Arrives), len(ask.Watch))
	}
	start := want.Questions[15].Prompt[:48]
	for i := range 16 {
		q := want.Questions[i].Prompt
		if !slices.Equal(ask.Questions[2*i], q) || !slices.Equal(ask.Questions[2*i+1], slices.Concat(start, q)) {
			t.Errorf("reference question %d is not asked as it should be", i+1)
		}
	}
	for n, step := range ask.Arrives {
		if step != 2*n {
			t.Errorf("question %d arrives at step %d", n+1, step)
		}
	}
	// Question 31 is exactly five blocks, of which it can share three.
	if len(ask.Questions[30]) != 80 {
		t.Errorf("question 31 has %d tokens", len(ask.Questions[30]))
	}
	var file strings.Builder
	if err := report.WriteAsk(&file, ask); err != nil {
		t.Fatal(err)
	}
	read, err := report.ReadAsk(strings.NewReader(file.String()))
	if err != nil || !slices.Equal(read.Arrives, ask.Arrives) || len(read.Questions) != 32 {
		t.Errorf("read back: %v", err)
	}
}

func TestTogetherReference(t *testing.T) {
	for _, c := range []struct {
		name, says string
		spoil      func(*Reference)
	}{
		{"one question too few", "together is asked with 16 reference questions, the reference has 15", func(r *Reference) { r.Questions = r.Questions[:15] }},
		{"one too many", "together is asked with 16 reference questions, the reference has 17", func(r *Reference) { r.Questions = append(r.Questions, r.Questions[0]) }},
		{"a short answer", "together is asked for answers of 64 tokens, question 3 of the reference has 63", func(r *Reference) { r.Questions[2].Answer = r.Questions[2].Answer[:63] }},
		{"question 1 of 2 tokens", "together wants question 1 of the reference to be 1 token and question 16 at least 48: they are 2 and 80", func(r *Reference) { r.Questions[0].Prompt = []int{1, 2} }},
		{"a beginning too short", "together wants question 1 of the reference to be 1 token and question 16 at least 48: they are 1 and 47", func(r *Reference) { r.Questions[15].Prompt = r.Questions[15].Prompt[:47] }},
		{"a beginning just long enough", "", func(r *Reference) { r.Questions[15].Prompt = r.Questions[15].Prompt[:48] }},
	} {
		want := realReference(t)
		c.spoil(&want)
		err := TogetherReference(want)
		if c.says == "" {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		says(t, c.name, err, c.says)
		_, _, err = Together(want, report.Run{}, report.Run{}, report.Run{})
		says(t, c.name+", judging", err, c.says)
	}
}

func TestTogetherPassesAndDiffers(t *testing.T) {
	c := safeRuns(t)
	seen, differ, err := c.judge()
	if err != nil || differ != (Differ{Of: 32, OfFingerprints: 2048}) {
		t.Fatalf("safe: %+v %+v %v", seen, differ, err)
	}
	if seen.PerStep < 2 || seen.Shared < 1 || seen.PushedInAnswer < 1 || seen.Again < 1 || seen.Crowded < 1 {
		t.Errorf("seen %+v", seen)
	}
	if got := FirstChange(c.alone, c.run); got != "" {
		t.Errorf("first change %q", got)
	}
	// Some bits differ on the safe path: judged, not refused.
	otherPrint(&c.run, 5, 9)
	c.run.Answers[6].Tokens[3]++
	_, differ, err = c.judge()
	if err != nil || differ != (Differ{Answers: 1, Of: 32, Fingerprints: 1, OfFingerprints: 2048}) {
		t.Errorf("safe, one other: %+v %v", differ, err)
	}
	if got := FirstChange(c.alone, c.run); got != "question 5, token 10: the fingerprint is ffffffffffffffff, alone "+printOf(5, 9) {
		t.Errorf("first change %q", got)
	}
	c.run.Answers[0].Tokens[0]++
	if got := FirstChange(c.alone, c.run); !strings.HasPrefix(got, "question 1, token 1: the token is ") {
		t.Errorf("first change %q", got)
	}
	_, differ, err = fastRuns(t).judge()
	if err != nil || differ != (Differ{Of: 32, Fingerprints: 63, OfFingerprints: 2048}) {
		t.Errorf("fast: %+v %v", differ, err)
	}
}

func TestTogetherRefusesARun(t *testing.T) {
	// Question 31 is the reference's question 16.
	last := realReference(t).Questions[15].Answer[63]
	outside := fmt.Sprintf("the outside: alone, question 31, token 64 is %d, the reference's question 16 has %d", last+1, last)
	for _, c := range []struct {
		name  string
		says  []string
		spoil func(*compared)
	}{
		{"alone of another model", []string{"the run alone: it loaded the model"}, func(c *compared) { c.alone.SHA256 = "x" }},
		{"together of another model", []string{"the run together: it loaded"}, func(c *compared) { c.run.SHA256 = "x" }},
		{"alone broke the rule", []string{`the run alone: broken "rule 1"`}, func(c *compared) { c.alone.Broken = "rule 1" }},
		{"again together", []string{"the run alone again: broken \"\", together 1"}, func(c *compared) { c.again.Together = 1 }},
		{"alone with blocks", []string{"together 0, 9 shared blocks"}, func(c *compared) { c.alone.Blocks = 9 }},
		{"another rule broken", []string{`broken is "rule 2"`}, func(c *compared) { c.run.Broken = "rule 2" }},
		{"together is alone", []string{"together is 0"}, func(c *compared) { c.run = c.again }},
		{"no threads", []string{"the run together: 0 threads"}, func(c *compared) { c.run.Threads = 0 }},
		{"an answer too few", []string{"31 answers, want 32"}, func(c *compared) { c.run.Answers = c.run.Answers[:31] }},
		{"an empty fingerprint", []string{`the run alone: question 2: fingerprint 1 is ""`}, func(c *compared) { c.alone.Answers[1].Fingerprints[0] = "" }},
		{"a token too few", []string{"question 1: 63 tokens"}, func(c *compared) { c.run.Answers[0].Tokens = c.run.Answers[0].Tokens[1:] }},
		{"alone without a log", []string{"the run alone: the log"}, func(c *compared) { c.alone.Steps = nil }},
		{"again, a log of another size", []string{"the run alone again: the log: the run says largest_step 1"}, func(c *compared) { c.again.LargestStep = 1 }},
		{"a count that is wrong", []string{"the run together: the log: the run counted"}, func(c *compared) { c.run.Counted.Rows++ }},
		{"alone again in pieces of 6", []string{"alone, both: the largest steps are 1 and 6, want 1 and 7"}, func(c *compared) { c.again = aloneRun(c.want, 2, 6) }},
		{"alone again in pieces of 8", []string{"are 1 and 8"}, func(c *compared) { c.again = aloneRun(c.want, 2, 8) }},
		{"alone in pieces of 2", []string{"are 2 and 7"}, func(c *compared) { c.alone = aloneRun(c.want, 4, 2) }},
		{"one run twice", []string{"are 1 and 1"}, func(c *compared) { c.again = c.alone }},
		{"the same threads", []string{"alone, both: each had 4 threads"}, func(c *compared) { c.again.Threads = 4 }},
		{"one fingerprint again", []string{"alone, again: 0 of 32 answers and 1 of 2048 fingerprints", "question 32, token 64"},
			func(c *compared) { otherPrint(&c.again, 32, 63) }},
		{"one token again", []string{"alone, again: 1 of 32 answers", "question 2, token 1: the token is"},
			func(c *compared) { c.again.Answers[1].Tokens[0]++ }},
		{"the library says otherwise", []string{outside},
			func(c *compared) { c.alone.Answers[30].Tokens[63]++; c.again.Answers[30].Tokens[63]++ }},
		{"a log that cannot be", []string{"the run together: step 0"}, func(c *compared) { c.run.Steps[0][0][1] = 1 }},
	} {
		base := safeRuns(t)
		c.spoil(&base)
		seen, differ, err := base.judge()
		says(t, c.name, err, c.says...)
		if seen != (Seen{}) || differ != (Differ{}) {
			t.Errorf("%s: a refusal gave %+v %+v", c.name, seen, differ)
		}
	}
}

// One thread is a way to run like any other.
func TestTogetherTakesOneThread(t *testing.T) {
	c := safeRuns(t)
	c.alone.Threads, c.run.Threads = 1, 1
	if _, _, err := c.judge(); err != nil {
		t.Error(err)
	}
}

// Even questions have no answer in the library to be held against.
func TestTogetherTakesAnyAnswerBehindTheCommonBeginning(t *testing.T) {
	c := safeRuns(t)
	for _, run := range []*report.Run{&c.alone, &c.again, &c.run} {
		run.Answers[31].Tokens[63]++
	}
	if _, _, err := c.judge(); err != nil {
		t.Error(err)
	}
}

// The false runs of the design's probes. Each is refused by the rule meant for it.
func TestTogetherRefusesFalseRuns(t *testing.T) {
	// Each request in a call of its own: all but question 1 differ.
	own := safeRuns(t)
	own.run.Broken = "rule 1"
	for q := 2; q <= 32; q++ {
		for k := range 64 {
			otherPrint(&own.run, q, k)
		}
	}
	_, _, err := own.judge()
	says(t, "a call for each request", err, "the witness", "all its 64 fingerprints are those of alone")
	// The same, with another order for one row too: question 1 differs from the start.
	for k := range 64 {
		otherPrint(&own.run, 1, k)
	}
	_, _, err = own.judge()
	says(t, "another order for one row", err, "the witness", "fingerprint 1 is the first not that of alone, and it comes from step 0, which held questions [1]")
	// Never two users of a block, and the true number of blocks.
	want := realReference(t)
	for _, blocks := range []int{36, 40} {
		never := safeRuns(t)
		never.run = togetherRun(want, blocks, true)
		_, _, err = never.judge()
		says(t, fmt.Sprintf("no two users, %d blocks", blocks), err, "a block with two users: in 0 of")
		// The same, saying it has fewer.
		never.run.Blocks = 32
		_, _, err = never.judge()
		says(t, fmt.Sprintf("no two users, %d blocks, says 32", blocks), err, "read at least", "at most the 32 there are")
	}
}

// byItself moves every row of question 1 into a step of its own, after the rows
// the others had in that step, but for the row at position `shared` (-1: none).
// The log stays true, and question 1 has company in that one step at most.
func byItself(run *report.Run, shared int) {
	var steps [][][3]int
	for _, parts := range run.Steps {
		var one, others [][3]int
		for _, part := range parts {
			if part[0] == 1 && part[1] != shared {
				one = append(one, part)
			} else {
				others = append(others, part)
			}
		}
		for _, split := range [][][3]int{others, one} {
			if len(split) > 0 {
				steps = append(steps, split)
			}
		}
	}
	h := handLog{run: *run}
	h.run.Steps = steps
	h.count()
	*run = h.run
}

// Question 1 in steps of its own, while the others run in other steps, is no
// witness: no other request's rows were in its loop.
func TestTogetherRefusesAWitnessWithoutCompany(t *testing.T) {
	fast := fastRuns(t)
	byItself(&fast.run, -1)
	_, _, err := fast.judge()
	says(t, "a fast run", err, "the witness, question 1: fingerprint 3 is the first not that of alone", "which held questions [1]:")
	// The safe path, saying it broke the rule, with one late fingerprint changed.
	lie := safeRuns(t)
	lie.run.Broken = "rule 1"
	otherPrint(&lie.run, 1, 63)
	byItself(&lie.run, -1)
	_, _, err = lie.judge()
	says(t, "a safe run that says rule 1", err, "the witness, question 1: fingerprint 64 is the first", "which held questions [1]:")
	// The same with company once, where its fingerprint is that of alone.
	once := safeRuns(t)
	once.run.Broken = "rule 1"
	otherPrint(&once.run, 1, 63)
	byItself(&once.run, 2)
	_, _, err = once.judge()
	says(t, "company once", err, "the witness, question 1: fingerprint 64 is the first", "which held questions [1]:")
}

// Each limit of "something happened" and "a block with two users", on both sides.
func TestTogetherLimits(t *testing.T) {
	enough := Seen{PerStep: 2, Shared: 1, PushedInAnswer: 1, Again: 1, Crowded: 1, Steps: 9}
	if err := somethingHappened(enough); err != nil {
		t.Error(err)
	}
	if err := twoUsers(enough, 4); err != nil {
		t.Error(err)
	}
	for _, c := range []struct {
		says string
		less func(*Seen)
	}{
		{"1.9999 requests per step", func(s *Seen) { s.PerStep = 1.9999 }},
		{"0 blocks shared", func(s *Seen) { s.Shared = 0 }},
		{"0 push-outs in an answer", func(s *Seen) { s.PushedInAnswer, s.Pushed = 0, 5 }},
		{"0 rows calculated again", func(s *Seen) { s.Again = 0 }},
	} {
		seen := enough
		c.less(&seen)
		says(t, c.says, somethingHappened(seen), "something happened", c.says, "want at least 2, 1, 1 and 1")
	}
	enough.Crowded = 0
	says(t, "nobody crowded", twoUsers(enough, 4), "a block with two users: in 0 of 9 steps", "the 4 blocks")
}

// A small witness: question 1 has one row in every step, question 2 comes in
// step `other`.
func small(other int, differ ...int) (alone, run report.Run) {
	prints := func() []report.Answer {
		return []report.Answer{{Fingerprints: []string{"a", "b", "c", "d"}}}
	}
	alone, run = report.Run{Answers: prints()}, report.Run{Answers: prints()}
	for p := range 4 {
		parts := [][3]int{{1, p, 1}}
		if p == other {
			parts = append(parts, [3]int{2, 0, 1})
		}
		run.Steps = append(run.Steps, parts)
	}
	for _, k := range differ {
		run.Answers[0].Fingerprints[k] = "x"
	}
	return alone, run
}

func TestWitness(t *testing.T) {
	for _, c := range []struct {
		name   string
		other  int
		differ []int
		says   string
	}{
		{"differs in the shared step", 2, []int{2}, ""},
		// After the first change its own memory is different too.
		{"and later in steps of its own", 2, []int{2, 3}, ""},
		{"company from its second step", 1, []int{1}, ""},
		{"differs first after the company", 2, []int{3}, "fingerprint 4 is the first not that of alone, and it comes from step 3, which held questions [1]: want another question in it"},
		{"differs one before", 2, []int{1, 2}, "fingerprint 2 is the first not that of alone, and it comes from step 1, which held questions [1]: want another question in it"},
		{"never differs", 2, nil, "all its 4 fingerprints are those of alone, want at least 1 that is not"},
		{"company from its first step", 0, []int{1}, "it had company in its first step, step 0, want it alone there"},
		{"never any company", 9, []int{1}, "fingerprint 2 is the first not that of alone, and it comes from step 1, which held questions [1]: want another question in it"},
	} {
		err := witness(small(c.other, c.differ...))
		if c.says == "" && err != nil {
			t.Errorf("%s: %v", c.name, err)
		} else if c.says != "" {
			says(t, c.name, err, c.says)
		}
	}
	for name, spoil := range map[string]func(*report.Run){
		"2 rows from position 1": func(r *report.Run) { r.Steps[1][0][2] = 2 },
		"1 rows from position 0": func(r *report.Run) { r.Steps[1][0][1] = 0 },
		"1 rows from position 2": func(r *report.Run) { r.Steps[1][0][1] = 2 },
	} {
		alone, run := small(2, 2)
		spoil(&run)
		says(t, name, witness(alone, run), "step 1: "+name, "want 1 row from position 1")
	}
	// Of two such parts the first is named.
	alone, run := small(2, 2)
	run.Steps[1][0][1], run.Steps[3][0][1] = 0, 0
	says(t, "two jumps", witness(alone, run), "step 1: 1 rows from position 0, want 1 row from position 1")
	// A step of another question alone is no company, wherever it stands. (In a
	// whole log it cannot stand before question 1's first row: question 1 arrives
	// at step 0, and no step is empty while it waits.)
	alone, run = small(2, 2)
	run.Steps = append([][][3]int{{{2, 0, 1}}}, run.Steps...)
	if err := witness(alone, run); err != nil {
		t.Errorf("another first: %v", err)
	}
}
