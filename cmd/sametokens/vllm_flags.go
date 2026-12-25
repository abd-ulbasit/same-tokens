package main

// The flags of vLLM's command, before anything starts. One that is missing or
// other changes what is measured, or what can be seen of it, and a run would
// only tell hours later.

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/situations"
)

// What a flag of the command takes after it.
const (
	nothing  = ""  // a switch
	anything = "*" // a value the judge or the gate asks for
	aNumber  = "N"
)

// vllmFlags are the flags of the design's command, each with its value.
var vllmFlags = []struct{ name, value string }{
	{"--host", "127.0.0.1"},
	{"--port", "{port}"},
	{"--served-model-name", "m"},
	{"--dtype", anything},
	{"--seed", "0"},
	{"--no-enable-prefix-caching", nothing},
	{"--enable-logging-iteration-details", nothing},
	{"--max-num-batched-tokens", "2048"},
	{"--no-async-scheduling", nothing},
	{"--block-size", "32"},
	{"--max-model-len", aNumber},
	{"--num-gpu-blocks-override", "{memory}"},
}

// vllmAgainst undo a flag above, or, as --config does, can set any flag. None of
// these has a short form in v0.36.0, nor has a flag above.
var vllmAgainst = []string{"--enable-prefix-caching", "--async-scheduling",
	"--no-enable-logging-iteration-details", "--config"}

// given is one flag as the command has it.
type given struct {
	value  string
	there  bool // a value follows, or stands behind "="
	joined bool // it stands behind "="
	more   bool // a second word follows that could be another value
}

// checkVLLM is what only a run of vLLM can be sure to be refused for, or to
// lose.
func checkVLLM(p situations.Plan, longest int) error {
	if err := checkVLLMFlags(p.Command, longest, p.Length); err != nil {
		return err
	}
	if len(p.Also) == 0 {
		return errors.New("-also FILE is needed with -server vllm: its command names no file, only a folder")
	}
	return nil
}

// checkVLLMFlags names everything that is wrong with the command at once.
func checkVLLMFlags(command []string, longest, length int) error {
	found, wrong := readFlags(command)
	for _, flag := range vllmFlags {
		got := found[flag.name]
		switch {
		case len(got) == 0:
			wrong = append(wrong, flag.name+" is missing")
		case len(got) > 1:
			wrong = append(wrong, flag.name+" is there twice, and vLLM would take the last one")
		default:
			if err := checkValue(flag.name, flag.value, got[0], longest, length); err != nil {
				wrong = append(wrong, err.Error())
			}
		}
	}
	if len(wrong) > 0 {
		return errors.New("the command after -- is not that of vLLM as we measure it: " + strings.Join(wrong, "; "))
	}
	return nil
}

// readFlags finds the flags of the list, as vLLM reads them: "_" is "-", the
// value may stand behind "=", and a name may be cut short.
func readFlags(command []string) (found map[string][]given, wrong []string) {
	known := slices.Clone(vllmAgainst)
	for _, flag := range vllmFlags {
		known = append(known, flag.name)
	}
	found = map[string][]given{}
	for i, word := range command {
		if !strings.HasPrefix(word, "--") || word == "--" {
			continue
		}
		name, value, joined := strings.Cut(word, "=")
		name = strings.ReplaceAll(name, "_", "-")
		switch {
		case slices.Contains(vllmAgainst, name):
			wrong = append(wrong, name+" must not be there")
		case slices.Contains(known, name):
			got := given{value: value, there: joined, joined: joined}
			if rest := command[i+1:]; !joined && len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
				got.value, got.there = rest[0], true
				got.more = len(rest) > 1 && !strings.HasPrefix(rest[1], "-")
			}
			found[name] = append(found[name], got)
		default:
			// argparse takes a name that only one flag begins with for that flag.
			at := slices.IndexFunc(known, func(full string) bool { return strings.HasPrefix(full, name) })
			if at >= 0 {
				wrong = append(wrong, fmt.Sprintf("write %s in full: vLLM may take it for %s", name, known[at]))
			}
		}
	}
	return found, wrong
}

func checkValue(name, want string, got given, longest, length int) error {
	switch {
	case want == nothing && got.joined:
		return fmt.Errorf("%s takes no value", name)
	case want == nothing:
		return nil // a word after a switch is not its value
	case !got.there || got.value == "":
		return fmt.Errorf("%s has no value", name)
	case name == "--served-model-name" && got.more:
		return fmt.Errorf("%s takes one name here", name)
	case want == aNumber:
		return checkModelLength(got.value, longest, length)
	case want != anything && got.value != want:
		return fmt.Errorf("%s is %s, want %s", name, got.value, want)
	}
	return nil
}

// checkModelLength refuses a question that with its answer is longer than the
// command allows: vLLM would cut the answer short and say nothing of it.
func checkModelLength(value string, longest, length int) error {
	most, err := strconv.Atoi(value)
	if err != nil {
		return fmt.Errorf("--max-model-len %q: write it as a number, so that the questions can be held against it", value)
	}
	if longest+length > most {
		return fmt.Errorf("--max-model-len %d is too small: the longest question has %d tokens and -length adds %d",
			most, longest, length)
	}
	return nil
}
