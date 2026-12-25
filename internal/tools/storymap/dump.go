package main

// The dump is a graph in the dot language. TLC writes one thing on each line,
// so it is read line by line, and each line must be one of the shapes below.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	header = []string{
		"strict digraph DiskGraph {",
		"node [shape=box,style=rounded]",
		"nodesep=0.35;",
		"subgraph cluster_graph {",
		`color="white";`,
	}
	// A dump that was cut off has no such end.
	footer = []string{"}", "}"}

	// quoted is the inside of a text in quotes, where a backslash takes the next
	// character with it.
	quoted    = `((?:[^"\\]|\\.)*)`
	startLine = regexp.MustCompile(`^(-?\d+) \[label="` + quoted + `",style = filled\]$`)
	stateLine = regexp.MustCompile(`^(-?\d+) \[label="` + quoted + `",tooltip="` + quoted + `"\];$`)
	stepLine  = regexp.MustCompile(`^(-?\d+) -> (-?\d+) \[label="` + quoted + `",color="black",fontcolor="black"\];$`)
	// Only for drawing the graph: which boxes stand side by side.
	rankLine = regexp.MustCompile(`^\{rank = same; (?:-?\d+;)+\}$`)
)

// graph is the dump, with the states still under the names that TLC gave them.
type graph struct {
	of     *model
	start  string
	states map[string]string // name -> the state's line of the map, without number and steps
	steps  map[string]map[string]target
	// stepLines counts every step line, also those that say a step again.
	stepLines int
}

type target struct {
	to   string
	line int // where the dump says so
}

func parse(dump string, of *model) (graph, error) {
	g := graph{of: of, states: map[string]string{}, steps: map[string]map[string]target{}}
	lines := strings.Split(strings.TrimSuffix(dump, "\n"), "\n")
	end := len(lines) - len(footer)
	if end < len(header) {
		return g, fmt.Errorf("the dump has only %d lines", len(lines))
	}
	for i, line := range lines {
		var err error
		switch {
		case i < len(header):
			err = want(line, header[i])
		case i >= end:
			err = want(line, footer[i-end])
		default:
			err = g.read(line, i+1)
		}
		if err != nil {
			return g, lineError(i+1, line, err)
		}
	}
	if g.start == "" {
		return g, errors.New("the dump has no start: no state is filled")
	}
	return g, nil
}

func want(line, expected string) error {
	if line != expected {
		return fmt.Errorf("expected %q here", expected)
	}
	return nil
}

func lineError(number int, line string, err error) error {
	// A line of the drawing can be hundreds of kilobytes long.
	if len(line) > 800 {
		line = line[:800] + "..."
	}
	return fmt.Errorf("line %d: %w\n%s", number, err, line)
}

func (g *graph) read(line string, number int) error {
	if m := stepLine.FindStringSubmatch(line); m != nil {
		return g.addStep(m[1], m[2], m[3], number)
	}
	if m := stateLine.FindStringSubmatch(line); m != nil {
		if m[2] != m[3] {
			return errors.New("the label and the tooltip of the state differ")
		}
		return g.addState(m[1], m[2])
	}
	if m := startLine.FindStringSubmatch(line); m != nil {
		if g.start != "" {
			return fmt.Errorf("a second start; the first is state %s", g.start)
		}
		g.start = m[1]
		return g.addState(m[1], m[2])
	}
	if !rankLine.MatchString(line) {
		return errors.New("a line of an unknown shape")
	}
	return nil
}

func (g *graph) addState(name, label string) error {
	if _, ok := g.states[name]; ok {
		return fmt.Errorf("state %s is there twice", name)
	}
	row, err := g.of.stateRow(label)
	g.states[name] = row
	return err
}

// addStep notes one step. TLC writes a step once for every way it found to take
// it (fill and stop once for each block that could have been chosen), so the same
// step may come again, but only with the same end.
func (g *graph) addStep(from, to, label string, number int) error {
	g.stepLines++
	step, err := g.of.stepName(label)
	if err != nil {
		return err
	}
	if g.steps[from] == nil {
		g.steps[from] = map[string]target{}
	}
	if old, ok := g.steps[from][step]; ok && old.to != to {
		return fmt.Errorf("%q leads to state %s here and to state %s on line %d", step, to, old.to, old.line)
	}
	g.steps[from][step] = target{to, number}
	return nil
}
