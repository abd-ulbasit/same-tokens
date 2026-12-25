package main

// The values of a model as TLC writes them, and as the map writes them. A new
// variable, action, request, try, block or letter is refused: the map has a
// column for each, and the Go test that reads it has to know them too.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// model is what storymap knows about one model of specs/.
type model struct {
	prefix    string   // before every name in the dump
	columns   string   // the second line of the map: what stands where below it
	variables []string // those of the model, in the order of the map's columns
	// Each pattern matches the whole value of one variable and picks out its parts.
	patterns map[string]*regexp.Regexp
	stepName func(label string) (string, error)
}

// models holds them under the name of their file.
var models = map[string]*model{"blocks.qnt": &blocks, "rescue.qnt": &rescue}

// What is taken out of a value to leave its letters or numbers.
var punctuation = strings.NewReplacer("<", "", ">", "", "{", "", "}", "", `"`, "", ",", "", " ", "")

func whole(pattern string) *regexp.Regexp { return regexp.MustCompile("^(?:" + pattern + ")$") }

// stateRow turns the label of a state, `/\\ name = value\n...`, into its
// columns of the map.
func (of *model) stateRow(label string) (string, error) {
	columns := map[string]string{}
	for _, part := range strings.Split(label, `\n`) {
		rest, isVariable := strings.CutPrefix(part, `/\\ `+of.prefix)
		name, value, hasValue := strings.Cut(rest, " = ")
		if !isVariable || !hasValue || of.patterns[name] == nil {
			return "", fmt.Errorf("an unknown variable: %s", part)
		}
		if _, ok := columns[name]; ok {
			return "", fmt.Errorf("the variable %s is there twice", name)
		}
		// In the dump a quote in a value has a backslash before it.
		m := of.patterns[name].FindStringSubmatch(strings.ReplaceAll(value, `\"`, `"`))
		if m == nil {
			return "", fmt.Errorf("an unknown value of %s: %s", name, value)
		}
		columns[name] = column(name, m[1:])
	}
	if len(columns) != len(of.variables) {
		return "", errors.New("the state does not give all the variables")
	}
	row := make([]string, len(of.variables))
	for i, name := range of.variables {
		row[i] = columns[name]
	}
	return strings.Join(row, " | "), nil
}

// column writes the parts of one value. "-" stands for nothing.
func column(name string, parts []string) string {
	if name == "filling" || name == "alive" { // a yes or no for each: who said yes
		var who strings.Builder
		for i, p := range parts {
			if p == "TRUE" {
				fmt.Fprint(&who, i+1)
			}
		}
		return orDash(who.String())
	}
	short := make([]string, len(parts))
	for i, p := range parts {
		short[i] = orDash(punctuation.Replace(p))
	}
	return strings.Join(short, " ")
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
