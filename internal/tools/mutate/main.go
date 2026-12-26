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
// limits and reasons for refusal, so numbers, texts, named constants and whole
// statements have to be changed too.
//
// With -part K/N it runs one of N parts of the changes, so that N machines can
// share a long run. The list in mutants.txt is still held against all changes of
// the package: an entry that matches none of them fails every part.
//
// The source files are never written to: each change is given to the go command
// with -overlay.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usage = "usage: mutate [-part K/N] PACKAGE-FOLDER"

func run(args []string, out, problems io.Writer) int {
	var p part
	if len(args) == 3 && args[0] == "-part" {
		var err error
		if p, err = parsePart(args[1]); err != nil {
			fmt.Fprintf(problems, "mutate: %v\n%s\n", err, usage)
			return 2
		}
		args = args[2:]
	}
	if len(args) != 1 {
		fmt.Fprintln(problems, usage)
		return 2
	}
	if err := check(args[0], p, out); err != nil {
		fmt.Fprintf(problems, "mutate: %s: %v\n", args[0], err)
		return 1
	}
	return 0
}

// check mutates the package in dir, or one part of its changes, and compares the
// survivors with its list.
func check(dir string, p part, out io.Writer) error {
	all, err := packageMutations(dir)
	if err != nil {
		return err
	}
	allowed, err := readList(filepath.Join(dir, "mutants.txt"))
	if err != nil {
		return err
	}
	mine := p.of(all)
	if len(mine) == 0 {
		return fmt.Errorf("part %d of %d holds none of the %d changes", p.k, p.n, len(all))
	}
	// Without this, tests that always fail, or are too slow for the limit,
	// would seem to catch every change.
	output, ok, err := goCommand(testArgs(dir)...)
	if err != nil || !ok {
		return errors.Join(err, fmt.Errorf("the tests do not pass within %s before any change:\n%s", timeLimit, output))
	}
	results, err := runAll(dir, mine)
	if err != nil {
		return err
	}
	title := fmt.Sprintf("%s: %d changes", dir, len(all))
	if p.n > 0 {
		title = fmt.Sprintf("%s: part %d of %d: %d of %d changes", dir, p.k, p.n, len(mine), len(all))
	}
	return report(title, mine, results, entriesFor(allowed, all, mine), out)
}

func packageMutations(dir string) ([]mutation, error) {
	list := exec.Command("go", "list", "-f", `{{range .GoFiles}}{{.}}{{"\n"}}{{end}}`, "./"+filepath.ToSlash(dir))
	list.Stderr = os.Stderr
	output, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("listing the files of the package: %w", err)
	}
	var paths []string
	var sources [][]byte
	for _, name := range strings.Fields(string(output)) {
		path := filepath.Join(dir, name)
		source, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading a source file: %w", err)
		}
		paths, sources = append(paths, filepath.ToSlash(path)), append(sources, source)
	}
	all, err := mutationsOf(paths, sources)
	if err == nil && len(all) == 0 {
		err = errors.New("found nothing to change")
	}
	return all, err
}

// readList returns the changes that may survive. The list is pairs of lines: a
// reason that starts with "# ", then the change as this command prints it.
func readList(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) || err == nil && len(data) == 0 {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the list: %w", err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	var keys []string
	for i := 0; i < len(lines); i += 2 {
		reason, isReason := strings.CutPrefix(lines[i], "# ")
		if !isReason || strings.TrimSpace(reason) == "" || i+1 == len(lines) ||
			lines[i+1] == "" || strings.HasPrefix(lines[i+1], "#") {
			return nil, fmt.Errorf("%s line %d: needs a line \"# reason\" and then the entry", path, i+1)
		}
		keys = append(keys, lines[i+1])
	}
	return keys, nil
}

// report prints title with the counts, and the changes that did not compile. It fails on
// a change that needs a reason and has none, or a reason that nothing needs.
func report(title string, all []mutation, results []verdict, allowed []string, out io.Writer) error {
	count := map[verdict]int{}
	for _, result := range results {
		count[result]++
	}
	fmt.Fprintf(out, "%s: %d caught, %d survived, %d ran into the time limit, %d did not compile\n",
		title, count[caught], count[survived], count[timedOut], count[notCompiled])
	unlisted := 0
	for i, m := range all {
		if results[i] == notCompiled {
			fmt.Fprintf(out, "did not compile:\n%s\n", m.key)
		}
		if results[i] != survived && results[i] != timedOut {
			continue
		}
		if at := slices.Index(allowed, m.key); at >= 0 {
			allowed = slices.Delete(allowed, at, at+1)
			continue
		}
		what := "survived"
		if results[i] == timedOut {
			what = "ran into the time limit"
		}
		fmt.Fprintf(out, "%s, and mutants.txt gives no reason:\n%s\n", what, m.key)
		unlisted++
	}
	if count[caught]+count[survived]+count[timedOut] == 0 {
		return errors.New("no changed version compiled, so nothing was checked")
	}
	for _, key := range allowed {
		fmt.Fprintf(out, "in mutants.txt, but matches no surviving mutant:\n%s\n", key)
	}
	if unlisted+len(allowed) > 0 {
		return fmt.Errorf("%d changes without a reason, %d entries without a change", unlisted, len(allowed))
	}
	return nil
}
