// The rows that hold only for the right version: what the rounds tried. One
// good round copied a hundred times is a hundred kills at one place of one
// question.

package handover

import (
	"fmt"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// covered wants, at each temperature, enough different questions handed over and
// enough different places: a place is how many lines came before the survivor's
// first, from 1 to the length less 1.
func covered(asked Asked, run kills.Run) error {
	for _, temperature := range []float64{0, verdict.Chance} {
		questions, places := map[int]struct{}{}, map[int]struct{}{}
		for _, k := range run.Kills {
			for _, a := range k.Answers {
				if a.Temperature != temperature || !handedOver(k, a) {
					continue
				}
				questions[a.Question] = struct{}{}
				// A line too many must not count as one place more.
				if at := handOver(k, a); at < run.Length {
					places[at] = struct{}{}
				}
			}
		}
		if len(questions) < asked.Questions {
			return fmt.Errorf("at temperature %g, %d different questions were handed over, want %d",
				temperature, len(questions), asked.Questions)
		}
		if len(places) < asked.Places {
			return fmt.Errorf("at temperature %g, the hand-over was at %d different places, want %d",
				temperature, len(places), asked.Places)
		}
	}
	return nil
}
