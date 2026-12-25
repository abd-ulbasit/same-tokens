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

// survivorCounted: for each answer it wrote for, the survivor read all tokens
// before its first line, and it wrote the lines with its mark.
func survivorCounted(k kills.Kill) error {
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

// victimCounted: since its counts were last known, the victim took the two
// questions it wrote for, and wrote at least the lines that arrived. It can have
// written more, up to both answers whole: lines that were on the way, or held
// back, are lost with it.
func victimCounted(want verdict.KillsReference, known wire.State, k kills.Kill) error {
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
	if got := k.Last.Written - known.Written; got < lines || got > 2*want.Length {
		return fmt.Errorf(": the victim's written grew by %d, want from %d to %d", got, lines, 2*want.Length)
	}
	return nil
}

// unfinished: with Pods the victim itself must say, right before the kill, that
// both answers are not done. With processes it is only printed.
func unfinished(asked Asked, k kills.Kill) error {
	if asked.Where == "pods" && k.Last.Waiting != 2 {
		return fmt.Errorf(": right before the kill the victim had %d unfinished answers, want 2", k.Last.Waiting)
	}
	return nil
}
