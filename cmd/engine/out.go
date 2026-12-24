package main

// The run file on disk: a file that exists is not replaced, also not one that
// another engine writes at the same moment, and no half written file passes for
// a run.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// canWrite finds out before a long run that path is not there and that its
// folder takes a file. It leaves nothing behind, also when the run is stopped.
func canWrite(path string) error {
	if err := absent(path); err != nil {
		return err
	}
	probe, err := temporary(path)
	if err != nil {
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	return errors.Join(probe.Close(), os.Remove(probe.Name()))
}

func absent(path string) error {
	switch _, err := os.Lstat(path); {
	case err == nil:
		return fmt.Errorf("%s exists already: remove it first, or give -out another name", path)
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	return nil
}

func temporary(path string) (*os.File, error) {
	return os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
}

// keep writes r beside path and then gives it the name. When writing fails,
// nothing stays. When only the name cannot be given, the whole run stays in the
// temporary file and the error says where.
//
// The name is given with a link, which fails when path is there. A rename would
// replace it, and a look before the rename can be out of date.
func keep(path string, r report.Run) error {
	temp, err := temporary(path)
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	// CreateTemp lets only the owner read, and runs are public files.
	err = errors.Join(report.WriteRun(temp, r), temp.Chmod(0o644), temp.Close())
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, errors.Join(err, os.Remove(temp.Name())))
	}
	if err := os.Link(temp.Name(), path); err != nil {
		return fmt.Errorf("giving the run the name %s: %w. The run is in %s", path, err, temp.Name())
	}
	if err := os.Remove(temp.Name()); err != nil {
		return fmt.Errorf("the run is in %s, but its temporary file stays: %w", path, err)
	}
	return nil
}
