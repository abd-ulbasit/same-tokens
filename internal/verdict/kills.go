// The judge of the kills, as in docs/milestones/4-interfaces.md, "Rules of the
// judge". It takes the record that the program that kills wrote, and what was
// asked for on the command line: that decides the rules, not the record.
//
// What would go wrong if it were wrong: kills that hit nothing, a hand-over that
// never happened or a wrong version that changed nothing would be published as
// "100 kills, no answer changed". So there are two groups of rules, kept apart.
// The first refuses: the run shows nothing and no verdict is given. It is in
// this file and in kills_alone.go, kills_rounds.go and kills_broken.go. The
// second judges: an answer is not that of alone. It is in kills_judged.go.

package verdict

import (
	"fmt"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
)

// KillsAsked is what the command line asked for.
type KillsAsked struct {
	Where  string // "processes" or "pods"
	Broken string // "" for the right version, else "rule 1" or "rule 4"
	Least  int    // the smallest number of kills
}

// Kills judges a run of kills. An error is a refusal: nothing was judged.
func Kills(want KillsReference, asked KillsAsked, run kills.Run) (Killed, error) {
	if err := wholeRun(want, asked, run); err != nil {
		return Killed{}, err
	}
	alone, err := aloneAnswers(want, asked, run)
	if err != nil {
		return Killed{}, err
	}
	if err := rounds(want, asked, run); err != nil {
		return Killed{}, err
	}
	if asked.Broken != "" {
		if err := ownReason(want, asked, run, alone); err != nil {
			return Killed{}, err
		}
	}
	return judgeRounds(want, run, alone), nil
}

// wholeRun holds the rows about the run as a whole.
func wholeRun(want KillsReference, asked KillsAsked, run kills.Run) error {
	switch {
	case run.Where != asked.Where:
		return fmt.Errorf("the record is of %q, asked for %q", run.Where, asked.Where)
	case len(run.Kills) < asked.Least || len(run.Kills) == 0:
		return fmt.Errorf("%d kills, want %d or more", len(run.Kills), asked.Least)
	case run.Length != want.Length:
		return fmt.Errorf("answers of %d tokens, want %d", run.Length, want.Length)
	}
	return nil
}
