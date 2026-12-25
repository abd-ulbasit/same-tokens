package main

// The 1-minute load average, which the speed rule of the PRD reads. A load that
// cannot be read is an error: a 0 would say that the machine was idle.

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
)

// loadAverage asks uptime, which macOS and Linux both have. Go's standard
// library has no call for it.
func loadAverage() (float64, error) {
	command := exec.Command("uptime")
	// In some languages it writes a decimal comma.
	command.Env = append(command.Environ(), "LC_ALL=C")
	text, err := command.Output()
	if err != nil {
		return 0, fmt.Errorf("reading the load average: %w", err)
	}
	return parseLoad(string(text))
}

// The first of three numbers: "load averages: 2.70 2.81 2.90" on macOS and
// "load average: 0.52, 0.58, 0.59" on Linux.
var firstLoad = regexp.MustCompile(`load averages?: ([0-9]+\.[0-9]+),? [0-9]+\.[0-9]+,? [0-9]+\.[0-9]+\n$`)

func parseLoad(text string) (float64, error) {
	found := firstLoad.FindStringSubmatch(text)
	if found == nil {
		return 0, fmt.Errorf("reading the load average: %q does not end with three loads", text)
	}
	return strconv.ParseFloat(found[1], 64)
}
