package main

// specs/blocks.qnt: who may use a block of cache memory.

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	word      = `<<(?:"[sabcd]"(?:, "[sabcd]")*)?>>`
	blockList = `<<(?:[123](?:, [123])*)?>>`
	perName   = `\[r1 \|-> (V), r2 \|-> (V), r3 \|-> (V)\]`

	blocks = model{
		prefix:    "intact_blocks_",
		columns:   "state | label 1 2 3 | data 1 2 3 | users 1 2 3 | free | held r1 r2 r3 | filling | steps",
		variables: []string{"label", "data", "users", "free", "held", "filling"},
		patterns: map[string]*regexp.Regexp{
			"label":   whole(`<<(` + word + `), (` + word + `), (` + word + `)>>`),
			"data":    whole(`<<(` + word + `), (` + word + `), (` + word + `)>>`),
			"users":   whole(`<<([0-3]), ([0-3]), ([0-3])>>`),
			"free":    whole(`\{((?:[123](?:, [123])*)?)\}`),
			"held":    whole(strings.ReplaceAll(perName, "V", blockList)),
			"filling": whole(strings.ReplaceAll(perName, "V", "TRUE|FALSE")),
		},
		stepName: blockStep,
	}

	blockLabel = whole(`intact_blocks_(?:(fill|stop)\(\\"(r[123])\\"\)|(share|take)\(\\"(r[123])\\",([123])\))`)
)

// blockStep turns intact_blocks_take(\"r1\",2) into "take r1 2".
func blockStep(label string) (string, error) {
	m := blockLabel.FindStringSubmatch(label)
	if m == nil {
		return "", fmt.Errorf("an unknown action: %s", label)
	}
	if m[1] != "" {
		return m[1] + " " + m[2], nil
	}
	return m[3] + " " + m[4] + " " + m[5], nil
}
