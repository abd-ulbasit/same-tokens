// The rows about what the engines counted. The marks in the lines are written
// down by the program that kills. Each engine's own counts must tell the same
// story.

package handover

import (
	"fmt"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// survivorCounted: the survivor's counts before the round are those last known
// of it, so that it did nothing between. In the round it took one question for
// each answer it wrote for and no more, read all tokens before its first line,
// and wrote the lines with its mark.
func survivorCounted(known wire.State, k kills.Kill) error {
	if k.Before.Engine != k.Survivor || k.After.Engine != k.Survivor {
		return fmt.Errorf(": the states before and after the round are of %q and %q, the survivor is %q",
			k.Before.Engine, k.After.Engine, k.Survivor)
	}
	before := [3]int{k.Before.Questions, k.Before.Read, k.Before.Written}
	if last := [3]int{known.Questions, known.Read, known.Written}; before != last {
		return fmt.Errorf(": before the round the survivor's questions, read and written are %v, last known %v", before, last)
	}
	questions, read, written := 0, 0, 0
	for _, a := range k.Answers {
		if from := handOver(k, a); from >= 0 {
			questions++
			read += a.Lines[from].Position
			written += len(a.Lines) - from
		}
	}
	// A question that was asked twice shows here.
	if got := k.After.Questions - k.Before.Questions; got != questions {
		return fmt.Errorf(": the survivor's questions grew by %d, the marks say %d", got, questions)
	}
	if got := k.After.Read - k.Before.Read; got != read {
		return fmt.Errorf(": the survivor's read grew by %d, the marks say %d", got, read)
	}
	if got := k.After.Written - k.Before.Written; got != written {
		return fmt.Errorf(": the survivor's written grew by %d, the marks say %d", got, written)
	}
	return nil
}

// victimCounted: since its counts were last known, the victim took the two
// questions it wrote for, each once, and wrote tokens of them.
func victimCounted(want verdict.KillsReference, asked Asked, known wire.State, k kills.Kill) error {
	if k.Last.Engine != k.Victim {
		return fmt.Errorf(": the state right before the kill is of engine %q, the victim is %q", k.Last.Engine, k.Victim)
	}
	read, lines := 0, 0
	for _, a := range k.Answers {
		if !wrote(k.Victim, a) {
			continue
		}
		read += len(want.Questions[a.Question-1].Prompt)
		for _, line := range a.Lines {
			if line.Engine == k.Victim {
				lines++
			}
		}
	}
	// whoWrote has seen that it wrote for two answers.
	if got := k.Last.Questions - known.Questions; got != 2 {
		return fmt.Errorf(": the victim's questions grew by %d, want 2", got)
	}
	if got := k.Last.Read - known.Read; got != read {
		return fmt.Errorf(": the victim's read grew by %d, its two questions have %d tokens", got, read)
	}
	least, most := writtenRange(asked, want.Length, lines)
	if got := k.Last.Written - known.Written; got < least || got > most {
		return fmt.Errorf(": the victim's written grew by %d, want from %d to %d", got, least, most)
	}
	return nil
}

// oneAtATime: the answers of alone were asked for one after the other. Then no
// step chose more than one token, so an engine made at least as many steps as it
// wrote tokens. Asked together they share steps, and alone would be no measure.
// The counts are first seen in the first round, where the victim has answered
// two questions more, with two tokens a step at most.
func oneAtATime(alone wire.State, k kills.Kill) error {
	if k.Before.Steps < alone.Written {
		return fmt.Errorf(": the survivor wrote the %d tokens of alone in %d steps: it was not asked one at a time",
			alone.Written, k.Before.Steps)
	}
	since := k.Last.Written - alone.Written
	if least := alone.Written + (since+1)/2; k.Last.Steps < least {
		return fmt.Errorf(": the victim made %d steps, at least %d if alone was asked one at a time", k.Last.Steps, least)
	}
	return nil
}

// writtenRange is how many tokens the victim can say it wrote, right before the
// kill. With processes the gate holds lines back, so it wrote at least those
// that arrived, and at most both answers whole. A Pod goes on writing between
// its state and the signal, so more lines can arrive than it counted: there
// both answers had begun, and neither was finished, as its waiting says.
func writtenRange(asked Asked, length, lines int) (least, most int) {
	if asked.Where == "pods" {
		return 2, 2 * (length - 1)
	}
	return lines, 2 * length
}

// unfinished: with Pods the victim itself must say, right before the kill, that
// both answers are not done. With processes it is only printed.
func unfinished(asked Asked, k kills.Kill) error {
	if asked.Where == "pods" && k.Last.Waiting != 2 {
		return fmt.Errorf(": right before the kill the victim had %d unfinished answers, want 2", k.Last.Waiting)
	}
	return nil
}
