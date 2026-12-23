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
	printWrapped(out, "Server build: ", strings.TrimPrefix(oneValue(builds), "build "))
	printWrapped(out, "Model file: ", oneValue(modelFiles(h.Command)))
	printWrapped(out, "Processor: ", oneValue([]string{h.Processor}))
	printWrapped(out, "Largest step: ", inTokens(oneValue(steps))+" (server's log)")
	out.WriteByte('\n')
}

// modelFiles are the files the command gives the server as its model.
func modelFiles(command []string) []string {
	var files []string
	for i := 1; i < len(command); i++ {
		if command[i-1] == "-m" || command[i-1] == "--model" {
			files = append(files, command[i])
		}
	}
	return files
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
			v = "not in the file"
		}
		if !slices.Contains(different, v) {
			different = append(different, v)
		}
	}
	switch len(different) {
	case 0:
		return "not in the file"
	case 1:
		return different[0]
	}
	return "not one value: " + strings.Join(different, " | ")
}
