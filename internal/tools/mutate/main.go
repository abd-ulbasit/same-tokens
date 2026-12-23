// Command mutate changes a package's code one place at a time and checks that a
// test fails for each change.
//
// It exists because coverage shows which lines ran, not whether a wrong line
// would be noticed. For the code that decides a verdict that is not enough. A
// change that no test notices must be listed, with a reason, in the package's
// mutants.txt. If this command were wrong, a judge with untested rules would
// look tested.
//
// It is our own small program and not an existing tool because a judge is mostly
// limits and reasons for refusal, so numbers, texts and whole statements have to
// be changed too.
//
// The source files are never written to: each change is given to the go command
// with -overlay.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// What a test run said about one change.
const (
	killed    = iota // a test failed, or ran into the time limit
	survived         // every test passed
	notViable        // the changed code does not compile
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: mutate PACKAGE-FOLDER...")
		os.Exit(2)
	}
	failed := false
	for _, dir := range os.Args[1:] {
		if err := check(dir, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "mutate: %s: %v\n", dir, err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}

// check mutates the package in dir and compares the survivors with its list.
func check(dir string, out io.Writer) error {
	all, err := packageMutations(dir)
	if err != nil {
		return err
	}
	allowed, err := readList(filepath.Join(dir, "mutants.txt"))
	if err != nil {
		return err
	}
	// Without this, tests that always fail would seem to catch every change.
	if output, err := exec.Command("go", "test", "-count=1", "./"+filepath.ToSlash(dir)).CombinedOutput(); err != nil {
		return fmt.Errorf("the tests fail before any change: %w\n%s", err, output)
	}
	results, err := runAll(dir, all)
	if err != nil {
		return err
	}
	return report(dir, all, results, allowed, out)
}

func packageMutations(dir string) ([]mutation, error) {
	list := exec.Command("go", "list", "-json=GoFiles", "./"+filepath.ToSlash(dir))
	list.Stderr = os.Stderr
	output, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("listing the files of the package: %w", err)
	}
	var pkg struct{ GoFiles []string }
	if err := json.Unmarshal(output, &pkg); err != nil {
		return nil, fmt.Errorf("reading what go list said: %w", err)
	}
	var all []mutation
	for _, name := range pkg.GoFiles {
		path := filepath.Join(dir, name)
		source, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading a source file: %w", err)
		}
		found, err := mutations(filepath.ToSlash(path), source)
		if err != nil {
			return nil, err
		}
		all = append(all, found...)
	}
	if len(all) == 0 {
		return nil, errors.New("found nothing to change")
	}
	return all, nil
}

// readList returns the changes that may survive. Each needs its reason in the
// comment lines directly above it.
func readList(path string) ([]string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("opening the list: %w", err)
	}
	defer file.Close()
	var keys []string
	reason := false
	for lines := bufio.NewScanner(file); ; {
		if !lines.Scan() {
			return keys, lines.Err()
		}
		switch line := strings.TrimSpace(lines.Text()); {
		case strings.HasPrefix(line, "#"):
			reason = reason || strings.TrimSpace(strings.TrimLeft(line, "#")) != ""
		case line == "":
			reason = false
		case !reason:
			return nil, fmt.Errorf("%s: %q has no reason in a comment directly above it", path, line)
		default:
			keys = append(keys, line)
			reason = false
		}
	}
}

// runAll tries every change, a few at a time: the machines this runs on are shared.
func runAll(dir string, all []mutation) ([]int, error) {
	results := make([]int, len(all))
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
func try(dir string, m mutation) (int, error) {
	temp, err := os.MkdirTemp("", "mutate-")
	if err != nil {
		return 0, fmt.Errorf("making a folder for %q: %w", m.key, err)
	}
	defer os.RemoveAll(temp)
	original, err := filepath.Abs(m.path)
	if err != nil {
		return 0, fmt.Errorf("finding %s: %w", m.path, err)
	}
	changed := filepath.Join(temp, filepath.Base(m.path))
	overlay := filepath.Join(temp, "overlay.json")
	replace, err := json.Marshal(map[string]map[string]string{"Replace": {original: changed}})
	if err != nil {
		return 0, fmt.Errorf("writing the overlay for %q: %w", m.key, err)
	}
	if err := errors.Join(os.WriteFile(changed, m.source, 0o600), os.WriteFile(overlay, replace, 0o600)); err != nil {
		return 0, fmt.Errorf("writing the change %q: %w", m.key, err)
	}
	// Compile first, so that a change that does not build is not counted as caught.
	pkg := "./" + filepath.ToSlash(dir)
	builds, err := passes("test", "-overlay="+overlay, "-vet=off", "-c", "-o", os.DevNull, pkg)
	if err != nil || !builds {
		return notViable, err
	}
	// The time limit is for changes that make a loop run for ever.
	ok, err := passes("test", "-overlay="+overlay, "-vet=off", "-count=1", "-timeout=60s", pkg)
	if ok {
		return survived, err
	}
	return killed, err
}

// passes runs the go command. An error means that it could not be run at all.
func passes(args ...string) (bool, error) {
	err := exec.Command("go", args...).Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("running go %s: %w", strings.Join(args, " "), err)
	}
	return true, nil
}

// report prints the counts, and fails on a survivor without a reason or a
// reason without a survivor.
func report(dir string, all []mutation, results []int, allowed []string, out io.Writer) error {
	var count [3]int
	var unlisted []string
	for i, m := range all {
		count[results[i]]++
		if results[i] != survived {
			continue
		}
		if at := slices.Index(allowed, m.key); at >= 0 {
			allowed = slices.Delete(allowed, at, at+1)
		} else {
			unlisted = append(unlisted, m.key)
		}
	}
	fmt.Fprintf(out, "%s: %d changes: %d caught, %d survived, %d did not compile\n",
		dir, len(all), count[killed], count[survived], count[notViable])
	if count[killed]+count[survived] == 0 {
		return errors.New("no changed version compiled, so nothing was checked")
	}
	for _, key := range unlisted {
		fmt.Fprintf(out, "survived, and mutants.txt gives no reason:\n%s\n", key)
	}
	for _, key := range allowed {
		fmt.Fprintf(out, "in mutants.txt, but matches no surviving mutant:\n%s\n", key)
	}
	if len(unlisted)+len(allowed) > 0 {
		return fmt.Errorf("%d survivors without a reason, %d entries without a survivor", len(unlisted), len(allowed))
	}
	return nil
}
