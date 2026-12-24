// The comparison of answers given together with answers given alone, as in
// docs/milestones/3-interfaces.md, "Rules of the judge", the second table: one
// function for each row, in its order. It takes three runs of the same 32
// questions: each alone, each alone once more, and all of them together.
//
// What would go wrong if it were wrong: a run that shows nothing, because no
// block ever had two users, nobody was pushed out, or each request was
// calculated by itself, would be published as "together changes no answer". So a
// run that shows nothing is an error, never "the same" and never "differs".

package verdict

import (
	"errors"
	"fmt"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// The questions of the design. None of these may change without it.
const (
	togetherQuestions = 16 // of the reference, each asked twice
	togetherTokens    = 64 // per answer
	sharedStart       = 48 // tokens of the last reference question: three blocks
	arriveApart       = 2  // steps between one arrival and the next
	blockPositions    = 16
	aloneStep         = 1 // the largest step of "alone"
	againStep         = 7 // and of "alone again"
	perStepFloor      = 2 // requests per step, the PRD's "together"
)

// TogetherReference says why want cannot be used for the questions of
// AskTogether. Another reference would give other questions, so that the run
// would show less than the design says.
func TogetherReference(want Reference) error {
	if len(want.Questions) != togetherQuestions {
		return fmt.Errorf("together is asked with %d reference questions, the reference has %d",
			togetherQuestions, len(want.Questions))
	}
	for i, q := range want.Questions {
		if len(q.Answer) != togetherTokens {
			return fmt.Errorf("together is asked for answers of %d tokens, question %d of the reference has %d",
				togetherTokens, i+1, len(q.Answer))
		}
	}
	// The witness needs one row in every step, which only a single token gives.
	first, last := len(want.Questions[0].Prompt), len(want.Questions[togetherQuestions-1].Prompt)
	if first != 1 || last < sharedStart {
		return fmt.Errorf("together wants question 1 of the reference to be 1 token and question %d at least %d: they are %d and %d",
			togetherQuestions, sharedStart, first, last)
	}
	return nil
}

// AskTogether is the 32 questions: number 2i-1 is reference question i, number
// 2i the same behind the common beginning, so that there are blocks to share.
// want must have passed TogetherReference.
func AskTogether(want Reference) report.Ask {
	ask := report.Ask{Length: togetherTokens}
	start := want.Questions[togetherQuestions-1].Prompt[:sharedStart]
	for _, q := range want.Questions {
		ask.Questions = append(ask.Questions, slices.Clone(q.Prompt), slices.Concat(start, q.Prompt))
	}
	for i := range ask.Questions {
		ask.Arrives = append(ask.Arrives, arriveApart*i)
	}
	return ask
}

// Together judges run against alone. An error is a refusal: nothing was judged.
// Without one, a Differ of no differences is a pass. A run that broke rule 1 and
// is not refused always differs, because the witness wants it to.
func Together(want Reference, alone, again, run report.Run) (Seen, Differ, error) {
	refused := func(err error) (Seen, Differ, error) { return Seen{}, Differ{}, err }
	if err := TogetherReference(want); err != nil {
		return refused(err)
	}
	ask := AskTogether(want)
	// Each run is held against what was asked before anything is read from it.
	_, errAlone := judgedLog(want, ask, "alone", alone)
	_, errAgain := judgedLog(want, ask, "alone again", again)
	seen, errRun := judgedLog(want, ask, "together", run)
	if err := errors.Join(errAlone, errAgain, errRun); err != nil {
		return refused(err)
	}
	for _, rule := range []func() error{
		func() error { return aloneBoth(alone, again) },
		func() error { return aloneAgain(alone, again) },
		func() error { return theOutside(want, alone) },
		func() error { return somethingHappened(seen) },
		func() error { return twoUsers(seen, run.Blocks) },
	} {
		if err := rule(); err != nil {
			return refused(err)
		}
	}
	differ := differences(alone, run).Differ
	if run.Broken != "" {
		if err := witness(alone, run); err != nil {
			return refused(fmt.Errorf("the witness, question 1: %w", err))
		}
	}
	return seen, differ, nil
}

// judgedLog refuses a run that is not what its name says, and works out from its
// log what happened. The runs alone go through Steps too: else their largest
// step, and that there was one question in each, would be their own word.
func judgedLog(want Reference, ask report.Ask, which string, run report.Run) (Seen, error) {
	if err := howItRan(want, which == "together", run); err != nil {
		return Seen{}, fmt.Errorf("the run %s: %w", which, err)
	}
	asked := Asked{Questions: ask.Questions, Arrives: ask.Arrives, Positions: blockPositions,
		Lengths: slices.Repeat([]int{ask.Length}, len(ask.Questions))}
	seen, err := Steps(asked, run)
	if err != nil {
		return Seen{}, fmt.Errorf("the run %s: %w", which, err)
	}
	return seen, nil
}

func howItRan(want Reference, together bool, run report.Run) error {
	if run.SHA256 != want.SHA256 {
		return fmt.Errorf("it loaded the model %q, the reference is of %q", run.SHA256, want.SHA256)
	}
	switch {
	case together && run.Broken != "" && run.Broken != "rule 1":
		return fmt.Errorf("broken is %q, want \"rule 1\" or nothing", run.Broken)
	case together && run.Together == 0:
		return errors.New("together is 0: each question was asked alone")
	case !together && (run.Broken != "" || run.Together != 0 || run.Blocks != 0):
		return fmt.Errorf("broken %q, together %d, %d shared blocks: alone is the safe path with none of these",
			run.Broken, run.Together, run.Blocks)
	}
	if run.Threads < 1 {
		return fmt.Errorf("%d threads cannot be", run.Threads)
	}
	if n := togetherQuestions * 2; len(run.Answers) != n {
		return fmt.Errorf("%d answers, want %d", len(run.Answers), n)
	}
	for i, a := range run.Answers {
		if err := full(a, togetherTokens); err != nil {
			return fmt.Errorf("question %d: %w", i+1, err)
		}
	}
	return nil
}

// aloneBoth: the two runs alone must be two ways of running.
func aloneBoth(alone, again report.Run) error {
	if alone.LargestStep != aloneStep || again.LargestStep != againStep {
		return fmt.Errorf("alone, both: the largest steps are %d and %d, want %d and %d",
			alone.LargestStep, again.LargestStep, aloneStep, againStep)
	}
	if alone.Threads == again.Threads {
		return fmt.Errorf("alone, both: each had %d threads, they must differ", alone.Threads)
	}
	return nil
}

// aloneAgain: an engine that does not repeat itself alone has nothing to compare with.
func aloneAgain(alone, again report.Run) error {
	if c := differences(alone, again); c.Token != "" {
		return fmt.Errorf("alone, again: %d of %d answers and %d of %d fingerprints are not those of alone, want none; first: %s",
			c.Answers, c.Of, c.Fingerprints, c.OfFingerprints, FirstChange(alone, again))
	}
	return nil
}

// theOutside: all runs can be wrong in the same way. The library cannot.
func theOutside(want Reference, alone report.Run) error {
	for i, q := range want.Questions {
		// Question 2i+1 counted from 1 is at index 2i.
		for k, token := range alone.Answers[2*i].Tokens {
			if token != q.Answer[k] {
				return fmt.Errorf("the outside: alone, question %d, token %d is %d, the reference's question %d has %d",
					2*i+1, k+1, token, i+1, q.Answer[k])
			}
		}
	}
	return nil
}

// somethingHappened: without company, a shared block, and a push-out that cost an
// answer some work, "no difference" says nothing.
func somethingHappened(seen Seen) error {
	if seen.PerStep < perStepFloor || seen.Shared < 1 || seen.PushedInAnswer < 1 || seen.Again < 1 {
		return fmt.Errorf("something happened: %g requests per step, %d blocks shared, %d push-outs in an answer, "+
			"%d rows calculated again; want at least %d, 1, 1 and 1",
			seen.PerStep, seen.Shared, seen.PushedInAnswer, seen.Again, perStepFloor)
	}
	return nil
}

// twoUsers: Shared alone does not say that two read one block at the same time.
func twoUsers(seen Seen, blocks int) error {
	if seen.Crowded < 1 {
		return fmt.Errorf("a block with two users: in %d of %d steps the questions read more than the %d blocks there are, want at least 1",
			seen.Crowded, seen.Steps, blocks)
	}
	return nil
}

// witness asks for proof, from the fingerprints, that rows of different requests
// went through one loop of the fast path. The log only says they were in one step.
//
// Question 1 is one token, so it has one row in every step, and the row at
// position p gives fingerprint p+1. A row that goes through the fast path by
// itself is calculated as alone. So say question 2 arrives in step 2: the
// fingerprints 1 and 2 of question 1 must be those of alone, and from the third
// on some must not.
//
// Without this two engines that never put two requests into one loop would pass
// as runs that broke rule 1, since their other fingerprints differ:
//
//   - one that calls its sums once per request: longer questions go four rows at
//     a time and differ, question 1 never does;
//   - one that also adds in another order for a single row: question 1 differs,
//     but already in the fingerprints 1 and 2, when it had no company.
func witness(alone, run report.Run) error {
	first, shared, err := stepsOfTheWitness(run.Steps)
	if err != nil {
		return err
	}
	if shared <= first {
		return fmt.Errorf("its first step is %d and the first with another question is %d (-1: none), want one after its first",
			first, shared)
	}
	before := 0 // rows of question 1 before it had company: fingerprints 1 to before
	for _, parts := range run.Steps[:shared] {
		before += len(parts)
	}
	want, got := alone.Answers[0].Fingerprints, run.Answers[0].Fingerprints
	for i := range before {
		if got[i] != want[i] {
			return fmt.Errorf("fingerprint %d is not that of alone, though no other question had a part before step %d", i+1, shared)
		}
	}
	if slices.Equal(got[before:], want[before:]) {
		return fmt.Errorf("its %d fingerprints from step %d on are all those of alone, want at least 1 that is not",
			len(got)-before, shared)
	}
	return nil
}

// stepsOfTheWitness gives the first step with question 1 and the first with
// another question, -1 without. It refuses a part of question 1 that is not one
// row right after its last one: only then is its k-th part its k-th fingerprint.
func stepsOfTheWitness(steps [][][3]int) (first, shared int, err error) {
	first, shared = -1, -1
	next := 0
	for step, parts := range steps {
		for _, part := range parts {
			if part[0] != 1 {
				if shared < 0 {
					shared = step
				}
				continue
			}
			if part[1] != next || part[2] != 1 {
				return 0, 0, fmt.Errorf("step %d: %d rows from position %d, want 1 row from position %d, without a jump",
					step, part[2], part[1], next)
			}
			next++
			if first < 0 {
				first = step
			}
		}
	}
	return first, shared, nil
}

// differences counts what of run is not as in alone. Both have all their answers.
func differences(alone, run report.Run) Compared {
	var c Compared
	for q, a := range alone.Answers {
		c.add(q+1, a, run.Answers[q])
	}
	return c
}

// FirstChange names the first question and token at which run is not alone, or
// gives "" when there is none. Both runs must have passed Together's checks of
// their answers.
func FirstChange(alone, run report.Run) string {
	for q, a := range alone.Answers {
		b := run.Answers[q]
		for i, f := range a.Fingerprints {
			if b.Tokens[i] != a.Tokens[i] {
				return fmt.Sprintf("question %d, token %d: the token is %d, alone %d", q+1, i+1, b.Tokens[i], a.Tokens[i])
			}
			if b.Fingerprints[i] != f {
				return fmt.Sprintf("question %d, token %d: the fingerprint is %s, alone %s", q+1, i+1, b.Fingerprints[i], f)
			}
		}
	}
	return ""
}
