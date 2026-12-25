// Package handover judges a run of kills: that carrying an answer on from a
// killed engine to another one changed no token and no fingerprint. It takes the
// record of package kills, what was asked for on the command line, and the
// library's answers as package verdict reads them. The rules are those of
// docs/milestones/4-interfaces.md, "Rules of the judge".
//
// It stands alone, apart from package verdict, because it judges another record
// by its own rules, and because its mutation job must end in time beside the
// others.
//
// What would go wrong if it were wrong: kills that hit nothing, a hand-over that
// never happened or a wrong version that changed nothing would be published as
// "100 kills, no answer changed". So there are two groups of rules, kept apart.
// The first refuses: the run shows nothing and no verdict is given. It is in
// this file and in alone.go, rounds.go, counts.go and broken.go. The second
// judges: an answer is not that of alone. It is in judged.go.
package handover

import (
	"fmt"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// Asked is what the command line asked for. The three numbers are the smallest
// that will do. Only a small test of real engines gives others than the command.
type Asked struct {
	Where     string // "processes" or "pods"
	Broken    string // "" for the right version, else "rule 1" or "rule 4"
	Least     int    // kills
	Places    int    // different places of the hand-over, at each temperature
	Questions int    // different questions handed over, at each temperature
}

// Judge judges a run of kills. An error is a refusal: nothing was judged.
func Judge(want verdict.KillsReference, asked Asked, run kills.Run) (Seen, error) {
	if err := wholeRun(want, asked, run); err != nil {
		return Seen{}, err
	}
	alone, err := aloneAnswers(want, asked, run)
	if err != nil {
		return Seen{}, err
	}
	if err := rounds(want, asked, run); err != nil {
		return Seen{}, err
	}
	if asked.Broken == "" {
		err = covered(asked, run)
	} else {
		err = ownReason(want, asked, run, alone)
	}
	if err != nil {
		return Seen{}, err
	}
	return judgeRounds(want, run, alone), nil
}

// wholeRun holds the rows about the run as a whole.
func wholeRun(want verdict.KillsReference, asked Asked, run kills.Run) error {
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
