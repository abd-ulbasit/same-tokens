package table

import (
	"bytes"
	"slices"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// printHead names what the table is about. Where the head holds no value, or
// more than one, it says so: picking one would name a server that may not have
// given the answers.
func printHead(out *bytes.Buffer, h record.Head) {
	var builds, steps []string
	for _, s := range h.Servers {
		builds = append(builds, s.Build)
		step := ""
		if s.LargestStep != 0 {
			step = strconv.Itoa(s.LargestStep)
		}
		steps = append(steps, step)
	}
	printValue(out, "Server build: ", strings.TrimPrefix(oneValue(builds), "build "))
	printValue(out, "Command: ", oneValue([]string{strings.Join(h.Command, " ")}))
	printValue(out, "Processor: ", oneValue([]string{h.Processor}))
	if h.Speaks == "engine" {
		printValue(out, "Path: ", pathLine(h.Servers))
		out.WriteString(compared + "\n")
	} else {
		printValue(out, "Largest step: ", inTokens(oneValue(steps))+" (server's log)")
	}
	out.WriteByte('\n')
}

func printValue(out *bytes.Buffer, label, value string) {
	out.WriteString(label + plain(value) + "\n")
}

// inTokens adds the unit to a single number, and to nothing else.
func inTokens(step string) string {
	if _, err := strconv.Atoi(step); err != nil {
		return step
	}
	if step == "1" {
		return step + " token"
	}
	return step + " tokens"
}

func oneValue(values []string) string {
	var different []string
	for _, v := range values {
		if v == "" {
			v = "not recorded"
		}
		if !slices.Contains(different, v) {
			different = append(different, v)
		}
	}
	switch len(different) {
	case 0:
		return "not recorded"
	case 1:
		return different[0]
	}
	return "not one value: " + strings.Join(different, " | ")
}
