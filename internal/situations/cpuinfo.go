package situations

// The processor's name in /proc/cpuinfo. Results are compared by this name. On
// arm64 it tells apart the designs of the cores, not the chips around them: two
// chips with the same numbers and other "Features" get one name. The gate also
// compares the system info line and the CPU library, within one format of file
// (Differs in internal/gate/same.go). If two processors passed for one, a
// difference between them would be read as the server changing its answer.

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

// wanted are the features that choose the code vLLM's sums can take on amd64.
var wanted = []string{"avx2", "avx512f", "avx512_bf16", "amx_tile", "amx_bf16"}

// features says which of the wanted ones the first processor has, in that order.
// It is what the processor has, not what a server took.
func features(cpuinfo string) (string, error) {
	for line := range strings.Lines(cpuinfo) {
		key, value, _ := strings.Cut(line, ":")
		if key = strings.TrimSpace(key); key != "flags" && key != "Features" {
			continue
		}
		has := strings.Fields(value)
		return strings.Join(slices.DeleteFunc(slices.Clone(wanted), func(name string) bool {
			return !slices.Contains(has, name)
		}), " "), nil
	}
	return "", errors.New("/proc/cpuinfo has no line \"flags\" and no line \"Features\"")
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
		// A virtual machine that hides the processor shows part 0x000, and so does
		// a real APM X-Gene (asm/cputype.h), so the numbers cannot say which it is.
		if implementer == "0x00" || part == "0x000" {
			return "", fmt.Errorf("/proc/cpuinfo gives processor %s as implementer %s, part %s, which is not taken "+
				"to say what it is (a virtual machine that hides the processor shows such numbers, and so do "+
				"a few real ones): results could not be told apart. "+
				"Run the tool where the processor is shown, on a Mac in macOS itself", core["processor"], implementer, part)
		}
		kinds = append(kinds, fmt.Sprintf("implementer %s part %s variant %s revision %s",
			implementer, part, core["CPU variant"], core["CPU revision"]))
	}
	slices.Sort(kinds)
	return "arm64 " + strings.Join(slices.Compact(kinds), " + "), nil
}
