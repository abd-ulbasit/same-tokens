package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// walk numbers the states from the start, 0, in the order in which a walk that
// goes level by level meets them, and writes a line for each.
func (g graph) walk() (body string, steps int, err error) {
	if err := g.checkEnds(); err != nil {
		return "", 0, err
	}
	number := map[string]int{g.start: 0}
	queue := []string{g.start}
	seen := map[string]bool{}
	var out strings.Builder
	for n := 0; n < len(queue); n++ {
		name := queue[n]
		row := g.states[name]
		// Two states that look the same would mean that the columns lose something.
		if seen[row] {
			return "", 0, fmt.Errorf("two states of the dump give the same line: %s", row)
		}
		seen[row] = true
		var list []string
		for _, step := range slices.Sorted(maps.Keys(g.steps[name])) {
			to := g.steps[name][step].to
			if _, ok := number[to]; !ok {
				number[to] = len(queue)
				queue = append(queue, to)
			}
			list = append(list, fmt.Sprintf("%s %d", step, number[to]))
		}
		steps += len(list)
		fmt.Fprintf(&out, "%d | %s | %s\n", n, row, orDash(strings.Join(list, ", ")))
	}
	if len(queue) != len(g.states) {
		return "", 0, fmt.Errorf("%d of the %d states cannot be reached from the start", len(g.states)-len(queue), len(g.states))
	}
	return out.String(), steps, nil
}

// checkEnds finds a step from or to a state that the dump does not describe, also
// one in a part that the walk never gets to. It reports the earliest line.
func (g graph) checkEnds() error {
	var bad string
	first := 0
	for from, steps := range g.steps {
		for step, t := range steps {
			_, fromKnown := g.states[from]
			_, toKnown := g.states[t.to]
			if (!fromKnown || !toKnown) && (first == 0 || t.line < first) {
				first = t.line
				bad = fmt.Sprintf("%q from state %s to state %s", step, from, t.to)
			}
		}
	}
	if first != 0 {
		return fmt.Errorf("line %d: a step with a state that the dump does not describe: %s", first, bad)
	}
	return nil
}
