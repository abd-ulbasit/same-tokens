// What each round asks and where it cuts. It is worked out from the number of
// the round alone, so that two runs do the same.

package main

import "github.com/abd-ulbasit/same-tokens/internal/verdict"

// ask is one question of a round: its number from 1, and the temperature.
type ask struct {
	question    int
	temperature float64
}

// plan is one round.
type plan struct {
	victim int    // which of the router's two engines is killed, 0 or 1
	cut    int    // lines of each of its answers that have arrived at the kill
	asks   [4]ask // in the order they are sent: the router gives them to the engines in turns
}

// cutStep goes through all numbers of lines from 1 to length-1, as it shares no
// factor with 179 or 63, and a short run is spread over all of them.
const cutStep = 37

// planned gives round k, from 0, of answers to questions questions. The cut is
// from 1 to mostCut lines.
func planned(k, questions, mostCut int) plan {
	p := plan{victim: k % 2, cut: 1 + (cutStep*k)%mostCut}
	// The victim's two questions move on each round, so that each of them is
	// handed over at both temperatures. The survivor gets the next two.
	half := questions / 2
	for slot := range 2 {
		shift := 0
		if slot != p.victim {
			shift = 1
		}
		p.asks[slot] = ask{1 + (k+shift)%questions, 0}
		p.asks[slot+2] = ask{1 + (k+half+shift)%questions, verdict.Chance}
	}
	return p
}
