package main

// What is certain to go wrong and can be seen before any server is started. A
// run takes long, and would end in a refused row.

import (
	"fmt"
	"slices"
	"strings"
)

func checkStart(o options, asked [][]int) error {
	p := o.plan
	for _, name := range []string{"{port}", "{memory}", "{limit}"} {
		has := func(word string) bool { return strings.Contains(word, name) }
		if !slices.ContainsFunc(p.Command, has) {
			return fmt.Errorf("the command after -- has no %s: write '%s' where the server takes that number", name, name)
		}
	}
	longest := 0
	for _, question := range asked {
		longest = max(longest, len(question))
	}
	switch {
	case p.LowMemory > 0 && p.LowMemory < p.Limit: // speed has no -low-memory
		return fmt.Errorf("-low-memory %d is below -limit %d: llama.cpp would lower its step to the memory, "+
			"and that row would be refused", p.LowMemory, p.Limit)
	case longest+p.Length > p.Memory:
		return fmt.Errorf("-memory %d is too small: the longest question has %d tokens and -length adds %d",
			p.Memory, longest, p.Length)
	case p.AtOnce < 2:
		return fmt.Errorf("-at-once %d: asking together needs 2 or more", p.AtOnce)
	case len(asked) < 2:
		return fmt.Errorf("-questions %s holds 1 question: asking together needs 2 or more", o.questions)
	}
	return nil
}
