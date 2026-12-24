package main

import (
	"fmt"
	"regexp"
	"strconv"
)

// The last count that TLC prints. Its lines of progress, printed before it, begin
// with other words.
var countLine = regexp.MustCompile(`(?m)^(\d+) states generated, (\d+) distinct states found, 0 states left on queue\.$`)

// checkCounts compares the dump with what TLC says it did. A dump that lost lines
// can look whole, because another step still leads to the same state. TLC writes
// one step line for each state it generates except the start, and one state for
// each distinct one.
func (g graph) checkCounts(log string) error {
	found := countLine.FindAllStringSubmatch(log, -1)
	if len(found) != 1 {
		return fmt.Errorf("TLC's log has %d lines with its count of states, want 1", len(found))
	}
	generated, generatedErr := strconv.Atoi(found[0][1])
	distinct, distinctErr := strconv.Atoi(found[0][2])
	if generatedErr != nil || distinctErr != nil {
		return fmt.Errorf("TLC's count is not a number: %s", found[0][0])
	}
	if g.stepLines != generated-1 || len(g.states) != distinct {
		return fmt.Errorf("the dump has %d step lines and %d states, TLC's count gives %d and %d: lines are lost or added",
			g.stepLines, len(g.states), generated-1, distinct)
	}
	return nil
}
