// The rows about one round: how the victim ended, what the two engines were,
// which marks stand in the lines and what the survivor counted. If one does not
// hold, the round was no kill in the middle of an answer, and the whole run is
// refused: a round that is dropped could be one of 130, of which the best 100
// are shown.

package verdict

import (
	"fmt"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
)

// rounds holds every round, in order. seen is every mark so far, true when that
// engine was killed.
func rounds(want KillsReference, asked KillsAsked, run kills.Run) error {
	seen := map[string]bool{}
	for r, k := range run.Kills {
		checks := []func() error{
			func() error { return ended(asked, k) },
			func() error { return sameBuild(asked, k) },
			func() error { return marks(seen, k) },
			func() error { return answersAsked(want, k) },
			func() error { return whoWrote(k) },
			func() error { return counted(k) },
			func() error { return unfinished(asked, k) },
		}
		for _, check := range checks {
			if err := check(); err != nil {
				return fmt.Errorf("round %d%w", r+1, err)
			}
		}
	}
	return nil
}

// The errors of the checks below begin with ": ", or with ", question" where
// one answer is meant, so that "round 3" reads on.

// ended: signal 9, or the kubelet's words for it.
func ended(asked KillsAsked, k kills.Kill) error {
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
	return nil
}

// sameBuild: one build and model, and the version that was asked for, wherever
// the record says which one it is.
func sameBuild(asked KillsAsked, k kills.Kill) error {
	switch {
	case k.Conditions[0] == "":
		return fmt.Errorf(": no conditions")
	case k.Conditions[0] != k.Conditions[1]:
		return fmt.Errorf(": the two engines ran under other conditions, %q and %q", k.Conditions[0], k.Conditions[1])
	}
	for _, broken := range []string{k.Broken, k.Last.Broken, k.Before.Broken, k.After.Broken} {
		if broken != asked.Broken {
			return fmt.Errorf(": broken is %q, asked for %q", broken, asked.Broken)
		}
	}
	return nil
}

// marks: a dead engine does not come back, two engines are two, and the one that
// takes the victim's place is one that was never there.
func marks(seen map[string]bool, k kills.Kill) error {
	for _, mark := range []string{k.Victim, k.Survivor} {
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

// answersAsked: each answer is of a question the judge knows, and a whole one
// does not also say that it stopped early.
func answersAsked(want KillsReference, k kills.Kill) error {
	for _, a := range k.Answers {
		if _, err := askedAs(want, a); err != nil {
			return fmt.Errorf(": %w", err)
		}
		if a.Problem != "" && wholeAnswer(want, a) == nil {
			return fmt.Errorf(", question %d at %g: all its lines are there and it says %q",
				a.Question, a.Temperature, a.Problem)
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

// whoWrote: no third engine; in one answer the victim and then the survivor, or
// the survivor alone; and the victim in two answers, one at each temperature,
// which the survivor finished.
func whoWrote(k kills.Kill) error {
	var victims []kills.Answer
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
		}
	}
	if len(victims) != 2 {
		return fmt.Errorf(": the victim wrote for %d answers, want 2", len(victims))
	}
	if t := victims[0].Temperature; t == victims[1].Temperature {
		return fmt.Errorf(": the victim wrote for two answers at %g, want one at 0 and one at %g", t, chance)
	}
	for _, a := range victims {
		if handOver(k, a) < 0 {
			return fmt.Errorf(", question %d at %g: the victim wrote for it and the survivor did not",
				a.Question, a.Temperature)
		}
	}
	return nil
}

// counted: the survivor's own counts must tell the same story as the marks. For
// each answer it wrote for, it read all tokens before its first line.
func counted(k kills.Kill) error {
	if k.Before.Engine != k.Survivor || k.After.Engine != k.Survivor {
		return fmt.Errorf(": the states before and after the round are of %q and %q, the survivor is %q",
			k.Before.Engine, k.After.Engine, k.Survivor)
	}
	read, written := 0, 0
	for _, a := range k.Answers {
		if from := handOver(k, a); from >= 0 {
			read += a.Lines[from].Position
			written += len(a.Lines) - from
		}
	}
	if got := k.After.Read - k.Before.Read; got != read {
		return fmt.Errorf(": the survivor's read grew by %d, the marks say %d", got, read)
	}
	if got := k.After.Written - k.Before.Written; got != written {
		return fmt.Errorf(": the survivor's written grew by %d, the marks say %d", got, written)
	}
	return nil
}

// unfinished: with Pods the victim itself must say, right before the kill, that
// both answers are not done. With processes it is only printed.
func unfinished(asked KillsAsked, k kills.Kill) error {
	switch {
	case asked.Where != "pods":
	case k.Last.Engine != k.Victim:
		return fmt.Errorf(": the state right before the kill is of engine %q, the victim is %q", k.Last.Engine, k.Victim)
	case k.Last.Waiting != 2:
		return fmt.Errorf(": right before the kill the victim had %d unfinished answers, want 2", k.Last.Waiting)
	}
	return nil
}
