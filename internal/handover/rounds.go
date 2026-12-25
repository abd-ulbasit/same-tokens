// The rows about one round: how the victim ended, what the two engines were,
// which marks stand in the lines. With the counts in counts.go, if one does not
// hold, the round was no kill in the middle of an answer, and the whole run is
// refused: a round that is dropped could be one of 130, of which the best 100
// are shown.

package handover

import (
	"fmt"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// before is what the rounds so far have left, against which the next is held.
type before struct {
	conditions string          // of the whole run
	seen       map[string]bool // every mark, true when that engine was killed
	pods       map[string]bool // every uid of a killed Pod
	pair       [2]string       // the two engines that the next round must have
	// The counts each engine gave last. A new engine is not in it: all zeros.
	known map[string]wire.State
}

// start is what the answers of alone leave: both engines of the first round were
// asked every question at both temperatures, and nothing else.
func start(want verdict.KillsReference, run kills.Run) *before {
	first := run.Kills[0]
	asked := wire.State{Questions: 2 * len(want.Questions), Written: 2 * len(want.Questions) * want.Length}
	for _, q := range want.Questions {
		asked.Read += 2 * len(q.Prompt)
	}
	return &before{
		conditions: first.Conditions[0],
		seen:       map[string]bool{},
		pods:       map[string]bool{},
		pair:       [2]string{first.Victim, first.Survivor},
		known:      map[string]wire.State{first.Victim: asked, first.Survivor: asked},
	}
}

// rounds holds every round, in order.
func rounds(want verdict.KillsReference, asked Asked, run kills.Run) error {
	b := start(want, run)
	for r, k := range run.Kills {
		checks := []func() error{
			func() error { return ended(asked, b.pods, k) },
			func() error { return sameBuild(asked, b.conditions, k) },
			func() error { return marks(b.seen, k) },
			func() error { return chained(b.pair, k) },
			func() error { return answersAsked(want, k) },
			func() error { return whoWrote(k) },
			func() error { return survivorCounted(b.known[k.Survivor], k) },
			func() error { return victimCounted(want, asked, b.known[k.Victim], k) },
			func() error { return unfinished(asked, k) },
		}
		if r == 0 {
			checks = append(checks, func() error { return oneAtATime(b.known[k.Survivor], k) })
		}
		for _, check := range checks {
			if err := check(); err != nil {
				return fmt.Errorf("round %d%w", r+1, err)
			}
		}
		b.pair = [2]string{k.Survivor, k.Next}
		b.known[k.Survivor] = k.After
	}
	return nil
}

// The errors of the checks below begin with ": ", or with ", question" where
// one answer is meant, so that "round 3" reads on.

// ended: signal 9, or the kubelet's words for it, about a Pod that was not
// killed before.
func ended(asked Asked, pods map[string]bool, k kills.Kill) error {
	if asked.Where == "processes" {
		if k.Signal != 9 {
			return fmt.Errorf(": the engine ended by signal %d, want 9", k.Signal)
		}
		return nil
	}
	words := strings.Split(k.Pod, " ")
	if len(words) != 5 || words[0] == "" || strings.Join(words[1:], " ") != "Failed 137 Error 0" {
		return fmt.Errorf(`: the Pod did not end by signal 9: the kubelet says %q, want "uid Failed 137 Error 0"`, k.Pod)
	}
	if pods[words[0]] {
		return fmt.Errorf(": the Pod %q was killed before", words[0])
	}
	pods[words[0]] = true
	return nil
}

// sameBuild: one text of conditions for the whole run, in the round and in all
// three states, and the version that was asked for, wherever the record says
// which one it is.
func sameBuild(asked Asked, conditions string, k kills.Kill) error {
	if conditions == "" {
		return fmt.Errorf(": no conditions")
	}
	for _, got := range []string{k.Conditions[0], k.Conditions[1], k.Last.Conditions, k.Before.Conditions, k.After.Conditions} {
		if got != conditions {
			return fmt.Errorf(": other conditions, %q, the run began with %q", got, conditions)
		}
	}
	for _, broken := range []string{k.Broken, k.Last.Broken, k.Before.Broken, k.After.Broken} {
		if broken != asked.Broken {
			return fmt.Errorf(": broken is %q, asked for %q", broken, asked.Broken)
		}
	}
	return nil
}

// marks: every engine has one, a dead engine does not come back, two engines are
// two, and the one that takes the victim's place is one that was never there.
func marks(seen map[string]bool, k kills.Kill) error {
	for _, mark := range []string{k.Victim, k.Survivor} {
		if mark == "" {
			return fmt.Errorf(": the victim or the survivor has no mark")
		}
		if seen[mark] {
			return fmt.Errorf(": engine %q was killed before", mark)
		}
	}
	if k.Victim == k.Survivor {
		return fmt.Errorf(": the victim and the survivor are both %q", k.Victim)
	}
	_, old := seen[k.Next]
	if old || k.Next == "" || k.Next == k.Victim || k.Next == k.Survivor {
		return fmt.Errorf(": the engine that took the victim's place has the mark %q, want a new one", k.Next)
	}
	seen[k.Victim], seen[k.Survivor], seen[k.Next] = true, false, false
	return nil
}

// chained: the two engines are the survivor of the round before and the one that
// took the dead one's place. Without this a round could be copied, or taken from
// another run.
func chained(pair [2]string, k kills.Kill) error {
	got := [2]string{k.Victim, k.Survivor}
	if got != pair && got != [2]string{pair[1], pair[0]} {
		return fmt.Errorf(": the engines are %q and %q, the round before left %q and %q", got[0], got[1], pair[0], pair[1])
	}
	return nil
}

// answersAsked: each answer is of a question the judge knows, a whole one does
// not also say that it stopped early, and only a handed-over one has a wait.
func answersAsked(want verdict.KillsReference, k kills.Kill) error {
	for _, a := range k.Answers {
		if _, err := askedAs(want, a); err != nil {
			return fmt.Errorf(": %w", err)
		}
		at := fmt.Sprintf(", question %d at %g", a.Question, a.Temperature)
		switch {
		case a.Problem != "" && wholeAnswer(want, a) == nil:
			return fmt.Errorf("%s: all its lines are there and it says %q", at, a.Problem)
		case a.Wait < 0:
			return fmt.Errorf("%s: a wait of %d ms", at, a.Wait)
		case a.Wait != 0 && !handedOver(k, a):
			return fmt.Errorf("%s: a wait of %d ms without a hand-over", at, a.Wait)
		}
	}
	return nil
}

// handOver is the index of the survivor's first line, or -1.
func handOver(k kills.Kill, a kills.Answer) int {
	for i, line := range a.Lines {
		if line.Engine == k.Survivor {
			return i
		}
	}
	return -1
}

func wrote(mark string, a kills.Answer) bool {
	for _, line := range a.Lines {
		if line.Engine == mark {
			return true
		}
	}
	return false
}

// handedOver says whether both engines wrote for this answer.
func handedOver(k kills.Kill, a kills.Answer) bool {
	return wrote(k.Victim, a) && wrote(k.Survivor, a)
}

// whoWrote: no third engine; in one answer the victim and then the survivor, or
// the survivor alone; the victim in two answers, one at each temperature, which
// the survivor finished; and the other two, the survivor's own, also one at each.
func whoWrote(k kills.Kill) error {
	var victims, own []kills.Answer
	for _, a := range k.Answers {
		at := fmt.Sprintf(", question %d at %g", a.Question, a.Temperature)
		for _, line := range a.Lines {
			if line.Engine != k.Victim && line.Engine != k.Survivor {
				return fmt.Errorf("%s: a line of engine %q, which is neither the victim nor the survivor", at, line.Engine)
			}
		}
		if from := handOver(k, a); from >= 0 && wrote(k.Victim, kills.Answer{Lines: a.Lines[from:]}) {
			return fmt.Errorf("%s: the survivor wrote and then the victim", at)
		}
		if wrote(k.Victim, a) {
			victims = append(victims, a)
		} else {
			own = append(own, a)
		}
	}
	if len(victims) != 2 {
		return fmt.Errorf(": the victim wrote for %d answers, want 2", len(victims))
	}
	if t := victims[0].Temperature; t == victims[1].Temperature {
		return fmt.Errorf(": the victim wrote for two answers at %g, want one at 0 and one at %g", t, verdict.Chance)
	}
	for _, a := range victims {
		if !wrote(k.Survivor, a) {
			return fmt.Errorf(", question %d at %g: the victim wrote for it and the survivor did not",
				a.Question, a.Temperature)
		}
	}
	// Four answers and two of the victim's: two are left.
	if t := own[0].Temperature; t == own[1].Temperature {
		return fmt.Errorf(": the survivor's own two answers are at %g, want one at 0 and one at %g", t, verdict.Chance)
	}
	return nil
}
