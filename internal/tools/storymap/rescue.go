package main

// specs/rescue.qnt: carrying an answer on when an engine dies.

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	answered = `<<(?:[123](?:, [123])*)?>>` // tokens that the reader or the router has
	arriving = `<<(?:[0-3](?:, [0-3])*)?>>` // tokens on the way; 0 arrived half
	perTry   = `<<(V), (V), (V)>>`

	rescue = model{
		prefix:    "intact_rescue_",
		columns:   "state | got | known | tries | hears | asked 1 2 3 | wrote 1 2 3 | way 1 2 3 | alive | steps",
		variables: []string{"got", "known", "tries", "hears", "asked", "wrote", "way", "alive"},
		patterns: map[string]*regexp.Regexp{
			"got":   whole(`(` + answered + `)`),
			"known": whole(`(` + answered + `)`),
			"tries": whole(`([0-3])`),
			"hears": whole(`([0-3])`),
			"asked": whole(strings.ReplaceAll(perTry, "V", "[0-3]")),
			"wrote": whole(strings.ReplaceAll(perTry, "V", "[0-3]")),
			"way":   whole(strings.ReplaceAll(perTry, "V", arriving)),
			"alive": whole(strings.ReplaceAll(perTry, "V", "TRUE|FALSE")),
		},
		stepName: rescueStep,
	}

	rescueLabel = whole(`intact_rescue_(?:(ask|leave)|(write|hear)\(([123])\)|kill\(([123]),([0-3]),(TRUE|FALSE)\))`)
)

// rescueStep turns intact_rescue_kill(1,2,TRUE) into "kill 1 2 half".
func rescueStep(label string) (string, error) {
	m := rescueLabel.FindStringSubmatch(label)
	switch {
	case m == nil:
		return "", fmt.Errorf("an unknown action: %s", label)
	case m[1] != "":
		return m[1], nil
	case m[2] != "":
		return m[2] + " " + m[3], nil
	case m[6] == "TRUE":
		return "kill " + m[4] + " " + m[5] + " half", nil
	}
	return "kill " + m[4] + " " + m[5], nil
}
