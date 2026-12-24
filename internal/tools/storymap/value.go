package main

// The values of the model as TLC writes them, and as the map writes them. A new
// variable, action, request, block or letter is refused: the map has a column for
// each, and the Go test that reads it has to know them too.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const prefix = "intact_blocks_"

// variables are those of the model, in the order of the map's columns.
var variables = []string{"label", "data", "users", "free", "held", "filling"}

var (
	word    = `<<(?:"[sabcd]"(?:, "[sabcd]")*)?>>`
	blocks  = `<<(?:[123](?:, [123])*)?>>`
	perName = `\[r1 \|-> (V), r2 \|-> (V), r3 \|-> (V)\]`

	// Each pattern matches the whole value of one variable and picks out its parts.
	patterns = map[string]*regexp.Regexp{
		"label":   whole(`<<(` + word + `), (` + word + `), (` + word + `)>>`),
		"data":    whole(`<<(` + word + `), (` + word + `), (` + word + `)>>`),
		"users":   whole(`<<([0-3]), ([0-3]), ([0-3])>>`),
		"free":    whole(`\{((?:[123](?:, [123])*)?)\}`),
		"held":    whole(strings.ReplaceAll(perName, "V", blocks)),
		"filling": whole(strings.ReplaceAll(perName, "V", "TRUE|FALSE")),
	}

	stepLabel = whole(prefix + `(?:(fill|stop)\(\\"(r[123])\\"\)|(share|take)\(\\"(r[123])\\",([123])\))`)

	// What is taken out of a value to leave its letters or numbers.
	punctuation = strings.NewReplacer("<", "", ">", "", "{", "", "}", "", `"`, "", ",", "", " ", "")
)

func whole(pattern string) *regexp.Regexp { return regexp.MustCompile("^(?:" + pattern + ")$") }

// stepName turns intact_blocks_take(\"r1\",2) into "take r1 2".
func stepName(label string) (string, error) {
	m := stepLabel.FindStringSubmatch(label)
	if m == nil {
		return "", fmt.Errorf("an unknown action: %s", label)
	}
	if m[1] != "" {
		return m[1] + " " + m[2], nil
	}
	return m[3] + " " + m[4] + " " + m[5], nil
}

// stateRow turns the label of a state, `/\\ name = value\n...`, into its
// columns of the map.
func stateRow(label string) (string, error) {
	columns := map[string]string{}
	for _, part := range strings.Split(label, `\n`) {
		rest, isVariable := strings.CutPrefix(part, `/\\ `+prefix)
		name, value, hasValue := strings.Cut(rest, " = ")
		if !isVariable || !hasValue || patterns[name] == nil {
			return "", fmt.Errorf("an unknown variable: %s", part)
		}
		if _, ok := columns[name]; ok {
			return "", fmt.Errorf("the variable %s is there twice", name)
		}
		// In the dump a quote in a value has a backslash before it.
		m := patterns[name].FindStringSubmatch(strings.ReplaceAll(value, `\"`, `"`))
		if m == nil {
			return "", fmt.Errorf("an unknown value of %s: %s", name, value)
		}
		columns[name] = column(name, m[1:])
	}
	if len(columns) != len(variables) {
		return "", errors.New("the state does not give all six variables")
	}
	row := make([]string, len(variables))
	for i, name := range variables {
		row[i] = columns[name]
	}
	return strings.Join(row, " | "), nil
}

// column writes the parts of one value. "-" stands for nothing.
func column(name string, parts []string) string {
	if name == "filling" {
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
