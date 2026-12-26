// Package gate decides whether a folder of results may be published: every file
// that should be there, all from one build and one set of questions, made with
// the command of the design, no row and no price refused, and every table the
// one its results file gives. For the Mac it also holds the numbers the PRD
// asks of milestone 1. For our engine (milestone 5) it also asks which path a
// file is of, and holds the safe one against the outside reference. For vLLM it
// wants both tables, made as pinned, and asks for no number.
//
// It exists because a table can look complete when a file is missing, comes from
// another build or was edited by hand. If it were wrong, such a folder would be
// published as the result of one experiment. It judges no row and works out no
// number itself: it asks packages judge and table.
//
// It does not know who made a file. A results file edited by hand so that it
// still reads, with its table made again, passes.
package gate

import (
	"errors"
	"fmt"
	"path/filepath"
)

// Evidence checks that dir, a folder mac, runner or larger, holds everything
// milestone 1 wants of it and that all of it counts. The error lists every
// problem, one on each line.
func Evidence(dir string) error {
	var p problems
	evidence(dir, &p)
	return errors.Join(p...)
}

// Milestone1 is Evidence and the numbers that the PRD asks for on the Mac.
func Milestone1(dir string) error {
	var p problems
	if name := folderName(dir); name != "mac" {
		p.add("%s: milestone 1 asks its numbers of the folder mac, not of %q", dir, name)
	}
	numbers(evidence(dir, &p), &p)
	return errors.Join(p...)
}

// problems collects, so that one run shows all there is to repair.
type problems []error

func (p *problems) add(format string, args ...any) {
	*p = append(*p, fmt.Errorf(format, args...))
}

func folderName(dir string) string {
	// Abs fails only when the working folder is gone. It then gives "", whose
	// name is ".", which is no folder of results: the check fails.
	full, _ := filepath.Abs(dir)
	return filepath.Base(full)
}
