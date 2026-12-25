package judge

// What the price takes from the command and the load: the switch that makes the
// fast rounds fast, and whether the machine was quiet enough for its threads.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// fastSwitch is the one argument of cmd/engine that makes its sums take the fast
// path. The engine says so by the word fastMark at the end of its conditions.
const (
	fastSwitch = "-break-rule-1"
	fastMark   = " broken=1"
)

// oneSwitch wants the fast rounds to differ by that switch, and the command that
// both share to be without it in every spelling the engine reads.
func oneSwitch(p record.Price) *refusal {
	if p.Switch != fastSwitch {
		return refuse(WrongPath, "the switch of the fast rounds is %q, it must be %q, the engine's argument for the fast path",
			p.Switch, fastSwitch)
	}
	at := slices.IndexFunc(p.Command, func(word string) bool {
		name, _, _ := strings.Cut(word, "=")
		return name == fastSwitch || name == "-"+fastSwitch
	})
	if at >= 0 {
		return refuse(WrongPath, "the command holds %q: the safe rounds would take the fast path too", p.Command[at])
	}
	return nil
}

// threadsOf is the number behind -threads in the command, which must be there
// once. Every other way to write it is counted too: the last one wins in the
// engine, and the load would be held against the wrong number.
func threadsOf(command []string) (threads int, ok bool) {
	var found, at int
	for i, word := range command {
		name, _, _ := strings.Cut(word, "=")
		if name == "-threads" || name == "--threads" {
			found, at = found+1, i
		}
	}
	if found != 1 || command[at] != "-threads" || at+1 == len(command) {
		return
	}
	// The engine reads 010 as 8, so only a number written the plain way is taken.
	threads, err := strconv.Atoi(command[at+1])
	ok = err == nil && threads >= 1 && strconv.Itoa(threads) == command[at+1]
	return
}

// quietMachine holds the load before each round against its limit.
func quietMachine(p record.Price) *refusal {
	threads, ok := threadsOf(p.Command)
	if !ok {
		return refuse(NoSettings, `the command must hold "-threads" with a number of 1 or more exactly once, or the load cannot be judged`)
	}
	for i, round := range p.Rounds {
		load := round.Run.Load
		// Written this way round, so that "not a number" is refused too.
		switch {
		case i == 0 && !(load < quietLoad):
			return refuse(TooBusy, "round 1: the load was %.2f before all rounds, it must be under %.0f: stop whatever else is running and measure again",
				load, quietLoad)
		// Round 1 is under this too, once it has passed the case above.
		case !(load <= float64(threads)+spare):
			return refuse(TooBusy, "round %d: the load was %.2f, over the %d threads of the engine + %d: stop whatever else is running and measure again",
				i+1, load, threads, spare)
		}
	}
	return nil
}
