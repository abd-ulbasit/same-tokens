package fake

// The state folder holds what one process of the server leaves for the next.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

const (
	startsFile = "starts"    // how often a server has started here
	markFile   = "answering" // there while an answer is in progress
)

// countStart adds one start and returns how many there were, this one included.
func countStart(folder string) (int, error) {
	path := filepath.Join(folder, startsFile)
	starts := 0
	switch text, err := os.ReadFile(path); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return 0, fmt.Errorf("reading the number of starts: %w", err)
	default:
		if starts, err = strconv.Atoi(string(text)); err != nil {
			return 0, fmt.Errorf("reading the number of starts from %s: %w", path, err)
		}
	}
	starts++
	if err := os.WriteFile(path, []byte(strconv.Itoa(starts)), 0o600); err != nil {
		return 0, fmt.Errorf("writing the number of starts: %w", err)
	}
	return starts, nil
}

// setMark writes or removes the mark.
func setMark(folder string, answering bool) error {
	path := filepath.Join(folder, markFile)
	if answering {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			return fmt.Errorf("writing the mark for an answer in progress: %w", err)
		}
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing the mark for an answer in progress: %w", err)
	}
	return nil
}
