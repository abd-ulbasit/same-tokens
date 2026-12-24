package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

// verdict is what became of one change. The zero value means none was reached.
type verdict int

const (
	noVerdict   verdict = iota
	caught              // a test failed or panicked
	survived            // every test passed
	timedOut            // the tests did not finish, as with a loop that never ends
	notCompiled         // the compiler refused the changed file
)

// timeLimit is for each run of the tests. A variable so that tests can shorten it.
var timeLimit = "60s"

// What go test prints when a test is what failed. Anything else, such as a full
// disk, says nothing about the change. A compiler that crashes prints "panic: " too,
// but the line with the time comes only after the tests were built and ran.
var (
	testsRan   = regexp.MustCompile(`(?m)^FAIL\t\S+\t[0-9.]+s$`)
	testFailed = regexp.MustCompile(`(?m)^(\s*--- FAIL: |panic: |fatal error: (stack overflow|all goroutines))`)
)

func testArgs(dir string, more ...string) []string {
	args := append([]string{"test", "-vet=off", "-count=1", "-timeout=" + timeLimit}, more...)
	return append(args, "./"+filepath.ToSlash(dir))
}

// runAll tries every change, a few at a time: the machines this runs on are shared.
func runAll(dir string, all []mutation) ([]verdict, error) {
	results := make([]verdict, len(all))
	problems := make([]error, len(all))
	next := make(chan int)
	var workers sync.WaitGroup
	for range min(4, runtime.NumCPU()) {
		workers.Go(func() {
			for i := range next {
				results[i], problems[i] = try(dir, all[i])
			}
		})
	}
	for i := range all {
		next <- i
	}
	close(next)
	workers.Wait()
	return results, errors.Join(problems...)
}

// try runs the package's own tests with one file replaced by its changed copy.
func try(dir string, m mutation) (verdict, error) {
	temp, err := os.MkdirTemp("", "mutate-")
	if err != nil {
		return noVerdict, fmt.Errorf("making a folder for %q: %w", m.key, err)
	}
	defer os.RemoveAll(temp)
	original, err := filepath.Abs(m.path)
	if err != nil {
		return noVerdict, fmt.Errorf("finding %s: %w", m.path, err)
	}
	changed := filepath.Join(temp, filepath.Base(m.path))
	overlay := filepath.Join(temp, "overlay.json")
	replace, err := json.Marshal(map[string]map[string]string{"Replace": {original: changed}})
	if err != nil {
		return noVerdict, fmt.Errorf("writing the overlay for %q: %w", m.key, err)
	}
	if err := errors.Join(os.WriteFile(changed, m.source, 0o600), os.WriteFile(overlay, replace, 0o600)); err != nil {
		return noVerdict, fmt.Errorf("writing the change %q: %w", m.key, err)
	}
	// One build and one run for each change, up to the first test that fails: that
	// one has caught it.
	output, ok, err := goCommand(testArgs(dir, "-overlay="+overlay, "-failfast")...)
	ran := testsRan.MatchString(output)
	switch {
	case err != nil:
		return noVerdict, err
	case ok: // of a package that passes, go test shows nothing its tests print
		return survived, nil
	case ran && strings.Contains(output, "panic: test timed out after"):
		return timedOut, nil
	case ran && testFailed.MatchString(output):
		return caught, nil
	case !ran && compilerPointsAt(changed).MatchString(output):
		return notCompiled, nil
	}
	return noVerdict, fmt.Errorf("the tests did not pass, but no test failed or panicked, and the compiler does not point at the change, under %q:\n%s", m.key, output)
}

// compilerPointsAt finds a line of the changed copy. Its folder's name is unlike any
// other, so only the compiler can mean it. A file that cannot be read is named
// without a line, and says nothing about the change.
func compilerPointsAt(changed string) *regexp.Regexp {
	name := filepath.Join(filepath.Base(filepath.Dir(changed)), filepath.Base(changed))
	return regexp.MustCompile(regexp.QuoteMeta(name) + `:\d+(:\d+)?: `)
}

// goCommand runs the go command. An error means that it could not be run at all.
func goCommand(args ...string) (output string, ok bool, err error) {
	printed, err := exec.Command("go", args...).CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return string(printed), false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("running go %s: %w", strings.Join(args, " "), err)
	}
	return string(printed), true, nil
}
