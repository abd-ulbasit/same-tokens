package situations

// The processor's name in /proc/cpuinfo. Results are compared by this name, so
// two types of processor must never get the same one. If they did, a difference
// between the processors would be read as the server changing its answer.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// armNumbers are the lines Linux on arm64 has for each core in place of a name:
// the fields of the register MIDR_EL1, as
// https://github.com/torvalds/linux/blob/master/arch/arm64/kernel/cpuinfo.c
// prints them. asm/cputype.h beside it lists what the values stand for.
var armNumbers = []string{"CPU implementer", "CPU variant", "CPU part", "CPU revision"}

// modelName finds the name in the text of /proc/cpuinfo. Where the arm numbers
// are, they are the name: a process with the 32-bit personality also gets a
// "model name" there, which holds the revision and no more.
func modelName(cpuinfo string) (string, error) {
	var model string
	var cores []map[string]string // one for each block that is a processor
	arm := false
	for block := range strings.SplitSeq(cpuinfo, "\n\n") {
		lines := map[string]string{}
		for line := range strings.Lines(block) {
			key, value, _ := strings.Cut(line, ":")
			lines[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
		if _, is := lines["processor"]; is {
			cores = append(cores, lines)
		}
		if model == "" {
			model = lines["model name"]
		}
		arm = arm || lines["CPU implementer"] != ""
	}
	switch {
	case arm:
		return armName(cores)
	case model != "":
		return model, nil
	}
	return "", errors.New("/proc/cpuinfo has no line \"model name\" and no line \"CPU implementer\"")
}

// armName names every kind of core once, in a fixed order, so that a machine
// with two kinds is another type than a machine with one of them. How many there
// are of a kind is not part of it: the number of threads may differ.
func armName(cores []map[string]string) (string, error) {
	var kinds []string
	for _, core := range cores {
		for _, key := range armNumbers {
			if core[key] == "" {
				return "", fmt.Errorf("/proc/cpuinfo has no line %q for processor %s", key, core["processor"])
			}
		}
		implementer, part := core["CPU implementer"], core["CPU part"]
		if implementer == "0x00" || part == "0x000" {
			return "", fmt.Errorf("/proc/cpuinfo gives processor %s as implementer %s, part %s, which does not say "+
				"what it is, as in a virtual machine that hides it: results could not be told apart. "+
				"Run the tool where the processor is shown, on a Mac in macOS itself", core["processor"], implementer, part)
		}
		kinds = append(kinds, fmt.Sprintf("implementer %s part %s variant %s revision %s",
			implementer, part, core["CPU variant"], core["CPU revision"]))
	}
	slices.Sort(kinds)
	return "arm64 " + strings.Join(slices.Compact(kinds), " + "), nil
}
