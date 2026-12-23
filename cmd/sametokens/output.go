package main

// The results file on disk. A run takes long, so whether the file can be written
// is found out before it, and no half written or old file may pass for a result.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// newFile is a results file that is not there yet: a temporary file beside it
// holds its place until keep gives it the name.
type newFile struct {
	path string
	temp *os.File // nil once kept or dropped
}

// reserve makes sure that path does not exist and can be written.
func reserve(path string) (*newFile, error) {
	if err := absent(path); err != nil {
		return nil, err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return nil, fmt.Errorf("cannot write %s: %w", path, err)
	}
	return &newFile{path, temp}, nil
}

func absent(path string) error {
	switch _, err := os.Lstat(path); {
	case err == nil:
		return fmt.Errorf("%s exists already: remove it first, or give -o another name", path)
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	return nil
}

// keep writes the file and gives it its name. A run must not be lost: when
// writing fails, for example on a full disk, the file goes to the folder logs,
// and when only the last step fails, the temporary file stays. The error says
// where.
func (f *newFile) keep(write func(io.Writer) error, logs string) error {
	defer f.drop()
	// CreateTemp lets only the owner read, and results are public files.
	err := errors.Join(write(f.temp), f.temp.Chmod(0o644), f.temp.Close())
	if err != nil {
		err = fmt.Errorf("writing %s: %w", f.path, err)
		other, second := spare(logs, filepath.Base(f.path), write)
		if second != nil {
			return fmt.Errorf("%w. Writing it to the logs folder failed too: %w", err, second)
		}
		return fmt.Errorf("%w. The results are in %s", err, other)
	}
	temp := f.temp.Name()
	f.temp = nil
	err = absent(f.path) // it may have appeared during the run
	if err == nil {
		err = os.Rename(temp, f.path)
	}
	if err != nil {
		return fmt.Errorf("%w. The results are in %s", err, temp)
	}
	return nil
}

// spare writes a new file in folder, whose name ends in name.
func spare(folder, name string, write func(io.Writer) error) (string, error) {
	file, err := os.CreateTemp(folder, "*-"+name)
	if err != nil {
		return "", err
	}
	if err := errors.Join(write(file), file.Close()); err != nil {
		_ = os.Remove(file.Name()) // a part of a result must not pass for one
		return "", err
	}
	return file.Name(), nil
}

// drop removes the temporary file, when it is still there.
func (f *newFile) drop() {
	if f.temp == nil {
		return
	}
	// Closed already when writing failed, which is no news.
	_ = f.temp.Close()
	_ = os.Remove(f.temp.Name())
	f.temp = nil
}
