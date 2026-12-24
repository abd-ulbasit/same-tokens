// TestStories walks the code of this package through the model of the blocks,
// specs/blocks.qnt. The model checker wrote down every state the model can be in
// and every step it allows there (specs/blocks.map). For each of these states the
// test gets the real pool there, by the shortest way from the start, and compares
// what it holds. Then it tries every step there is. What the model allows must be
// done, and lead where the model says. What it does not allow must be refused,
// and a refusal must change nothing.
//
// What it shows: in these sizes the code does what the model does, in every state
// the model reaches. The sizes are small: three blocks, three requests, two
// blocks each at most, blocks of 2 positions, one goroutine. It says nothing
// about more of any of these, about the order in which a server picks the steps,
// or about sums. The longer ways to a state are not walked: two ways that look
// alike in the columns of the map are taken to leave the same pool behind. The
// numbers of a block that has no label are not compared. In the model no second
// block ever has several users, so sharing a second block is not walked here.
// TestRandomOrders (random_test.go) does that.
package memory

import (
	"fmt"
	"os"
	"slices"
	"testing"
)

// One letter of the model is one block of two tokens. d has the tokens of a, so
// the last block of "cd" is that of "sa": only the first block tells them apart.
var letterTokens = map[rune][]int{'s': {1, 2}, 'c': {3, 4}, 'a': {5, 6}, 'b': {7, 8}, 'd': {5, 6}}

var (
	prompts  = [3]string{"sa", "sb", "cd"} // of r1, r2 and r3
	requests = [3]string{"r1", "r2", "r3"}
	// What a filled block holds names the beginning it was calculated from.
	numberOf = map[string]float32{"s": 1, "sa": 2, "sb": 3, "c": 4, "cd": 5}
)

func tokensOf(beginning string) (tokens []int) {
	for _, letter := range beginning {
		tokens = append(tokens, letterTokens[letter]...)
	}
	return tokens
}

type tally struct{ states, steps, refusals int }

// What the whole model gives (docs/milestones/3-interfaces.md, "The map of the
// model"). With fewer, a part of the model was not asked about.
var whole = tally{states: 13908, steps: 64713, refusals: 243375}

// replay walks the code through the map. It stops at the first difference.
func replay(text string, model []byte) (tally, error) {
	states, err := readMap(text, model)
	if err != nil {
		return tally{}, err
	}
	ways, err := shortestWays(states)
	if err != nil {
		return tally{}, err
	}
	var seen tally
	for n := range states {
		if err := replayState(states, n, ways[n], &seen); err != nil {
			return seen, fmt.Errorf("state %d, reached by %v: %w", n, ways[n], err)
		}
		seen.states++
	}
	if seen != whole {
		return seen, fmt.Errorf("saw %+v, the whole model is %+v", seen, whole)
	}
	return seen, nil
}

// shortestWays gives for each state the steps that lead to it from state 0.
func shortestWays(states []modelState) ([][]move, error) {
	ways := make([][]move, len(states))
	reached := map[int]bool{0: true}
	for queue := []int{0}; len(queue) > 0; queue = queue[1:] {
		from := queue[0]
		for _, a := range states[from].steps {
			if !reached[a.to] {
				reached[a.to] = true
				ways[a.to] = append(slices.Clip(ways[from]), a.move)
				queue = append(queue, a.to)
			}
		}
	}
	if len(reached) != len(states) {
		return nil, fmt.Errorf("%d of %d states cannot be reached from state 0", len(states)-len(reached), len(states))
	}
	return ways, nil
}

// build makes a new pool and takes it along a way. Every allowed step starts
// from a new one: a pool cannot be copied by anything that is not itself on trial.
func build(way []move) (*world, error) {
	w := newWorld()
	for _, m := range way {
		if err := w.step(m); err != nil {
			return nil, err
		}
	}
	return w, nil
}

func replayState(states []modelState, n int, way []move, seen *tally) error {
	w, err := build(way)
	if err != nil {
		return err
	}
	if got := w.describe(states[n].text); got != states[n].text {
		return fmt.Errorf("another state\nmodel %s\ncode  %s", states[n].text, got)
	}
	allowed := map[move]bool{}
	for _, a := range states[n].steps {
		allowed[a.move] = true
		seen.steps++
		next, err := build(way)
		if err != nil {
			return err
		}
		if err := next.step(a.move); err != nil {
			return err
		}
		if want, got := states[a.to].text, next.describe(states[a.to].text); got != want {
			return fmt.Errorf("%v leads to another state\nmodel %s\ncode  %s", a.move, want, got)
		}
	}
	return refuseTheRest(w, allowed, seen)
}

// refuseTheRest tries, on one pool, every step that the map does not list. A
// request with its two blocks is not asked to share or take: only the model
// knows that its question ends there.
func refuseTheRest(w *world, allowed map[move]bool, seen *tally) error {
	before := w.everything()
	for r, request := range requests {
		tries := []move{{"fill", request, 0}, {"stop", request, 0}}
		if len(w.holders[r].Blocks) < len(prompts[r]) {
			for block := 1; block <= 3; block++ {
				tries = append(tries, move{"share", request, block}, move{"take", request, block})
			}
		}
		for _, m := range tries {
			if allowed[m] {
				continue
			}
			seen.refusals++
			if w.do(m) == "" {
				return fmt.Errorf("the model does not allow %v, the code does it", m)
			}
			if w.everything() != before {
				return fmt.Errorf("the refusal of %v changed something", m)
			}
		}
	}
	return nil
}

func specFiles(t *testing.T) (text string, model []byte) {
	t.Helper()
	written, err := os.ReadFile("../../specs/blocks.map")
	if err != nil {
		t.Fatal(err)
	}
	model, err = os.ReadFile("../../specs/blocks.qnt")
	if err != nil {
		t.Fatal(err)
	}
	return string(written), model
}

func TestStories(t *testing.T) {
	t.Parallel()
	text, model := specFiles(t)
	seen, err := replay(text, model)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d states, %d steps, %d refusals", seen.states, seen.steps, seen.refusals)
}
