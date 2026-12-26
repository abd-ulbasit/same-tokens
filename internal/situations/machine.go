package situations

// What the machine says about itself. macOS and Linux only.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// processor is the name of the processor.
func processor() (string, error) {
	text, err := ask("machdep.cpu.brand_string", "/proc/cpuinfo")
	if err == nil && runtime.GOOS == "linux" {
		text, err = modelName(text)
	}
	if err != nil {
		return "", fmt.Errorf("finding the name of the processor: %w", err)
	}
	return strings.TrimSpace(text), nil
}

// processorFeatures is what Linux says the processor has of features. Elsewhere
// nothing says it, the field stays empty, and judge refuses a file that needs it.
//
// A variable so that a test can play the machine.
var processorFeatures = func() (string, error) {
	if runtime.GOOS != "linux" {
		return "", nil
	}
	text, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return "", fmt.Errorf("finding the features of the processor: %w", err)
	}
	return features(string(text))
}

// load is the load average of the last minute.
func load() (float64, error) {
	text, err := ask("vm.loadavg", "/proc/loadavg")
	if err != nil {
		return 0, fmt.Errorf("reading the load average: %w", err)
	}
	return firstNumber(text)
}

// ask reads a value that macOS has under name and Linux in file.
func ask(name, file string) (string, error) {
	switch runtime.GOOS {
	case "darwin":
		sysctl := exec.Command("/usr/sbin/sysctl", "-n", name)
		// Ctrl-C goes to the whole process group. In ours it would end sysctl, and
		// the tool would name that as the reason why it stopped.
		sysctl.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		said, err := sysctl.Output()
		return string(said), err
	case "linux":
		said, err := os.ReadFile(file)
		return string(said), err
	}
	return "", errors.New("only macOS and Linux are known, this is " + runtime.GOOS)
}

// firstNumber reads the load from "{ 1.25 2.00 3.00 }" (macOS) or
// "1.25 2.00 3.00 1/200 12" (Linux).
func firstNumber(text string) (float64, error) {
	fields := strings.Fields(strings.Trim(text, "{ \n"))
	if len(fields) > 0 {
		if number, err := strconv.ParseFloat(fields[0], 64); err == nil && number >= 0 {
			return number, nil
		}
	}
	return 0, fmt.Errorf("reading the load average from %q", text)
}

// Load is the machine's load average over the last minute. Price asks what it is
// given, so that a test can say the machine is busy; the command gives this.
func Load() (float64, error) { return load() }
