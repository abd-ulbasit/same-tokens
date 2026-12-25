package main

// What is certain to go wrong and can be seen before any server is started. A
// run takes long, and would end in a refused row.

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/own"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/situations"
	"github.com/abd-ulbasit/same-tokens/internal/vllm"
)

func checkStart(o options, asked [][]int) error {
	p := o.plan
	if err := checkPlaces(p.Command, p.Kind); err != nil {
		return err
	}
	longest := 0
	for _, question := range asked {
		longest = max(longest, len(question))
	}
	if p.Kind.Name == own.Kind.Name {
		if err := checkEngine(o, asked); err != nil {
			return err
		}
	}
	if err := checkMemory(p, longest); err != nil {
		return err
	}
	if p.Kind.Name == vllm.Kind.Name {
		if err := checkVLLM(p, longest); err != nil {
			return err
		}
	}
	switch {
	case p.AtOnce < 2:
		return fmt.Errorf("-at-once %d: asking together needs 2 or more", p.AtOnce)
	case len(asked) < 2:
		return fmt.Errorf("-questions %s holds 1 question: asking together needs 2 or more", o.questions)
	}
	return nil
}

// checkMemory wants room for the longest question with its answer. {memory}
// counts tokens, or the blocks of the kind, some of which the server keeps.
func checkMemory(p situations.Plan, longest int) error {
	size, kept := p.Kind.Block, p.Kind.Kept
	tokens := longest + p.Length
	switch {
	// speed has no -low-memory
	case p.Kind.Limit && p.LowMemory > 0 && p.LowMemory < p.Limit:
		return fmt.Errorf("-low-memory %d is below -limit %d: llama.cpp would lower its step to the memory, "+
			"and that row would be refused", p.LowMemory, p.Limit)
	case size > 0 && !fitsBlocks(tokens, size, p.Memory-kept):
		return fmt.Errorf("-memory %d blocks of %d are too few: the longest question has %d tokens and -length adds %d",
			p.Memory, size, longest, p.Length)
	case size == 0 && tokens > p.Memory:
		return fmt.Errorf("-memory %d is too small: the longest question has %d tokens and -length adds %d",
			p.Memory, longest, p.Length)
	// vLLM waits for ever with a question that no memory holds.
	case p.Kind.Name == vllm.Kind.Name && p.LowMemory > 0 && !fitsBlocks(tokens, size, p.LowMemory-kept):
		return fmt.Errorf("-low-memory %d blocks of %d are too few: the server could never finish a question of "+
			"%d tokens with %d more", p.LowMemory, size, longest, p.Length)
	}
	return nil
}

// checkPlaces wants a place in the command for each number the tool fills in. A
// server without a limit would have a {limit} filled in with 0.
func checkPlaces(command []string, kind client.Kind) error {
	has := func(name string) bool {
		return slices.ContainsFunc(command, func(word string) bool { return strings.Contains(word, name) })
	}
	needed := []string{"{port}", "{memory}", "{limit}"}
	if !kind.Limit {
		if has("{limit}") {
			return fmt.Errorf("the command after -- has {limit}: %s has no limit, take it out", called[kind.Name])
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

// called names a kind without a limit in an error.
var called = map[string]string{"engine": "our engine", "vllm": "vLLM as we start it"}

// engineBlock is how many tokens our engine keeps in one block. Its -blocks, and
// so {memory}, counts these.
const engineBlock = 16

// fitsBlocks says whether blocks of size tokens hold a question and its answer,
// of so many tokens in all. The last token of an answer is never calculated, so
// it takes no room.
func fitsBlocks(tokens, size, blocks int) bool { return (tokens-2)/size < blocks }

// checkEngine is what only a run of our engine can be sure to be refused for.
func checkEngine(o options, asked [][]int) error {
	if err := checkBeginnings(asked); err != nil {
		return fmt.Errorf("-questions %s: %w", o.questions, err)
	}
	if o.fastSwitch == "" { // not price
		return nil
	}
	if err := checkSwitch(o.plan.Command, o.fastSwitch); err != nil {
		return err
	}
	return checkThreads(o.plan.Command)
}

// checkBeginnings wants no two questions with the same first block: one would
// find the other's in the engine, and the judge would refuse the rows. What the
// answers to shorter questions add cannot be known before.
func checkBeginnings(asked [][]int) error {
	seen := map[[engineBlock]int]int{}
	for i, question := range asked {
		if len(question) < engineBlock {
			continue
		}
		block := [engineBlock]int(question[:engineBlock])
		if first, found := seen[block]; found {
			return fmt.Errorf("questions %d and %d begin with the same %d tokens: one would find the other's blocks, "+
				"and the run would be refused", first, i+1, engineBlock)
		}
		seen[block] = i + 1
	}
	return nil
}

// checkSwitch asks the judge about the switch and the command, with a price that
// holds nothing else: the judge looks at both before it looks at a round.
func checkSwitch(command []string, fastSwitch string) error {
	empty := record.Price{Switch: fastSwitch, Head: record.Head{
		Speaks: own.Kind.Name, Unsaid: own.Kind.Unsaid, Command: command, Length: 1, Servers: make([]record.Server, 16),
	}}
	for i := range 16 {
		run := record.Run{Situation: record.Together, Problem: "nothing was run"}
		empty.Rounds = append(empty.Rounds, record.PriceRound{Fast: i%4 == 1 || i%4 == 2, Run: run})
	}
	if paths := judge.PathPrice(empty); paths.Code == judge.WrongPath {
		return errors.New(paths.Refused)
	}
	return nil
}

// checkThreads wants "-threads" and a number of 1 or more once, written the
// plain way: the judge holds the load against that number. Its own reading of
// the command is not exported, so a test holds this one against it.
func checkThreads(command []string) error {
	found, plain := 0, false
	for i, word := range command {
		name, _, _ := strings.Cut(word, "=")
		if name != "-threads" && name != "--threads" {
			continue
		}
		found++
		if word == "-threads" && i+1 < len(command) {
			n, err := strconv.Atoi(command[i+1])
			plain = err == nil && n >= 1 && strconv.Itoa(n) == command[i+1]
		}
	}
	if found != 1 || !plain {
		return errors.New(`the command after -- must hold "-threads" with a number of 1 or more exactly once: ` +
			"the price's load is judged against it")
	}
	return nil
}
