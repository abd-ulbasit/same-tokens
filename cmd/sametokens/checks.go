package main

// What is certain to go wrong and can be seen before any server is started. A
// run takes long, and would end in a refused row.

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/own"
)

func checkStart(o options, asked [][]int) error {
	p := o.plan
	engine := p.Kind.Name == own.Kind.Name
	if err := checkPlaces(p.Command, engine); err != nil {
		return err
	}
	longest := 0
	for _, question := range asked {
		longest = max(longest, len(question))
	}
	switch {
	case p.LowMemory > 0 && p.LowMemory < p.Limit: // speed has no -low-memory
		return fmt.Errorf("-low-memory %d is below -limit %d: llama.cpp would lower its step to the memory, "+
			"and that row would be refused", p.LowMemory, p.Limit)
	case engine && !fitsBlocks(longest+p.Length, p.Memory):
		return fmt.Errorf("-memory %d blocks of %d are too few: the longest question has %d tokens and -length adds %d",
			p.Memory, engineBlock, longest, p.Length)
	case !engine && longest+p.Length > p.Memory:
		return fmt.Errorf("-memory %d is too small: the longest question has %d tokens and -length adds %d",
			p.Memory, longest, p.Length)
	case p.AtOnce < 2:
		return fmt.Errorf("-at-once %d: asking together needs 2 or more", p.AtOnce)
	case len(asked) < 2:
		return fmt.Errorf("-questions %s holds 1 question: asking together needs 2 or more", o.questions)
	}
	return nil
}

// checkPlaces wants a place in the command for each number the tool fills in.
// Our engine has no limit, so a {limit} there would be filled in with 0.
func checkPlaces(command []string, engine bool) error {
	has := func(name string) bool {
		return slices.ContainsFunc(command, func(word string) bool { return strings.Contains(word, name) })
	}
	needed := []string{"{port}", "{memory}", "{limit}"}
	if engine {
		if has("{limit}") {
			return errors.New("the command after -- has {limit}: our engine has no limit, take it out")
		}
		needed = needed[:2]
	}
	for _, name := range needed {
		if !has(name) {
			return fmt.Errorf("the command after -- has no %s: write '%s' where the server takes that number", name, name)
		}
	}
	return nil
}

// engineBlock is how many tokens our engine keeps in one block. Its -blocks, and
// so {memory}, counts these.
const engineBlock = 16

// fitsBlocks says whether blocks hold a question and its answer, of so many
// tokens in all. The last token of an answer is never calculated, so it takes no
// room.
func fitsBlocks(tokens, blocks int) bool { return (tokens-2)/engineBlock < blocks }
