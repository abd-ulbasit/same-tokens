// Command storymap turns the dump that TLC, the model checker, writes of a model
// in specs/ into its map (blocks.qnt into blocks.map, rescue.qnt into
// rescue.map): every state of the model, every step it allows there and the state
// that step leads to. specs/check.sh runs it.
//
// It exists so that the Go code can later be walked through every story of the
// model without Java. If it were wrong, a state or a step could be missing from
// the map, and the code would never be asked about it. So it refuses whatever it
// does not know and leaves nothing out.
//
// The same dump content gives the same bytes. The checker's own names for the
// states change from run to run, so the states are numbered again, by walking
// from the start and taking the steps of a state in the order of the alphabet.
//
// Usage: storymap MODEL DUMP LOG, where LOG is what TLC printed while it wrote
// DUMP. The name of MODEL says which variables and steps to expect. The map goes
// to standard output.
package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out, problems io.Writer) int {
	if len(args) != 3 {
		fmt.Fprintln(problems, "usage: storymap MODEL DUMP LOG")
		return 2
	}
	text, states, steps, err := build(args[0], args[1], args[2])
	if err == nil {
		_, err = io.WriteString(out, text)
	}
	if err != nil {
		fmt.Fprintf(problems, "storymap: making the map of %s from %s: %v\n", args[0], args[1], err)
		return 1
	}
	fmt.Fprintf(problems, "storymap: %d states, %d steps\n", states, steps)
	return 0
}

// build returns the whole map, so that nothing is written when something is wrong.
func build(modelFile, dumpFile, logFile string) (text string, states, steps int, err error) {
	model, modelErr := os.ReadFile(modelFile)
	dump, dumpErr := os.ReadFile(dumpFile)
	log, logErr := os.ReadFile(logFile)
	if err := errors.Join(modelErr, dumpErr, logErr); err != nil {
		return "", 0, 0, err
	}
	of, known := models[filepath.Base(modelFile)]
	if !known {
		return "", 0, 0, fmt.Errorf("%s is not a model that storymap knows", filepath.Base(modelFile))
	}
	g, err := parse(string(dump), of)
	if err != nil {
		return "", 0, 0, err
	}
	body, steps, err := g.walk()
	if err != nil {
		return "", 0, 0, err
	}
	// After the walk, which can say which line is wrong.
	if err := g.checkCounts(string(log)); err != nil {
		return "", 0, 0, err
	}
	// The name without its folder: the map must not depend on where it was made.
	head := fmt.Sprintf("%s %x\n%s\n", filepath.Base(modelFile), sha256.Sum256(model), of.columns)
	return head + body, len(g.states), steps, nil
}
