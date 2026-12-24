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
	givenFile  = "startmark" // the start mark given last, for the lie that repeats it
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

// repeatStartMark gives the mark a server is to show: after a kill in the middle
// of an answer that of the killed server, else its own. It writes it down for
// the next one.
func repeatStartMark(folder, own string, afterKill bool) (string, error) {
	path := filepath.Join(folder, givenFile)
	if afterKill {
		switch last, err := os.ReadFile(path); {
		case err == nil:
			own = string(last)
		case !errors.Is(err, fs.ErrNotExist): // none: no server here has given one
			return "", fmt.Errorf("reading the start mark given last: %w", err)
		}
	}
	if err := os.WriteFile(path, []byte(own), 0o600); err != nil {
		return "", fmt.Errorf("writing the start mark: %w", err)
	}
	return own, nil
}

// Answering says whether the server on this state folder is in the middle of an
// answer, or ended there. cmd/fakeserver asks it for the lie survives.
func Answering(folder string) (bool, error) {
	_, err := os.Stat(filepath.Join(folder, markFile))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("looking for the mark of an answer in progress: %w", err)
	}
	return true, nil
}

// takeMark says whether a mark was left behind, and removes it.
func takeMark(folder string) (bool, error) {
	answering, err := Answering(folder)
	if err != nil || !answering {
		return false, err
	}
	return true, setMark(folder, false)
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
