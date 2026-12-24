package main

// The 1-minute load average, which the speed rule of the PRD reads. A load that
// cannot be read is an error: a 0 would say that the machine was idle.

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

const thisSystem = runtime.GOOS

// loadAverage asks system, which is this one except in a test.
func loadAverage(system string) (float64, error) {
	var text []byte
	var err error
	switch system {
	case "linux":
		text, err = os.ReadFile("/proc/loadavg")
	case "darwin":
		// Go's standard library has no call for it without cgo.
		command := exec.Command("/usr/sbin/sysctl", "-n", "vm.loadavg")
		// In some languages sysctl writes a decimal comma.
		command.Env = append(command.Environ(), "LC_ALL=C")
		text, err = command.Output()
	default:
		err = fmt.Errorf("there is no way known to read it on %s", system)
	}
	if err != nil {
		return 0, fmt.Errorf("reading the load average: %w", err)
	}
	load, err := parseLoad(string(text))
	if err != nil {
		return 0, fmt.Errorf("reading the load average: %w", err)
	}
	return load, nil
}

// parseLoad takes the first of three numbers, as "0.52 0.58 0.59 ..." on Linux
// and "{ 2.70 2.81 2.90 }" on macOS.
func parseLoad(text string) (float64, error) {
	fields := strings.Fields(strings.Trim(text, "{} \n"))
	if len(fields) < 3 {
		return 0, fmt.Errorf("%q is not three numbers", text)
	}
	load, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || load < 0 || math.IsNaN(load) || math.IsInf(load, 0) {
		return 0, fmt.Errorf("%q does not start with a load", text)
	}
	return load, nil
}
