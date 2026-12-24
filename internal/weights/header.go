package weights

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"
)

// entry is what the header says about one tensor. Its bytes are begin up to, not
// including, end, counted from the first byte after the header.
type entry struct {
	shape      []int
	begin, end int
}

// readHeader reads and checks the header of a file that has size bytes of numbers.
//
// It reads token by token, not into a struct: a struct keeps the last of two
// equal names and also takes "DTYPE" for "dtype". internal/record and
// internal/report instead write what they read again and compare the bytes,
// which cannot work here: another program wrote this header, in its own layout.
func readHeader(header []byte, size int) (map[string]entry, error) {
	// The decoder would replace bad bytes in a name without saying so.
	if !utf8.Valid(header) {
		return nil, errors.New("it is not valid UTF-8")
	}
	// The format says so, and the decoder would pass over spaces before it.
	if len(header) > 0 && header[0] != '{' {
		return nil, fmt.Errorf("it begins with %q, want {", header[0])
	}
	d := json.NewDecoder(bytes.NewReader(header))
	d.UseNumber()
	entries := map[string]entry{}
	err := object(d, func(name string) error {
		if name == "__metadata__" {
			return metadata(d)
		}
		e, err := tensor(d, size)
		if err != nil {
			return fmt.Errorf("tensor %q: %w", short(name), err)
		}
		entries[name] = e
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rest := header[d.InputOffset():]; len(bytes.TrimLeft(rest, " ")) > 0 {
		return nil, fmt.Errorf("there is more than spaces after its last bracket, %d bytes", len(rest))
	}
	return entries, allUsedOnce(entries, size)
}

// allUsedOnce checks that the tensors, in the order of their bytes, follow one
// another from the first byte of the numbers to the last.
func allUsedOnce(entries map[string]entry, size int) error {
	// Names are sorted first so that the same file always gives the same error.
	names := slices.Sorted(maps.Keys(entries))
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(entries[a].begin, entries[b].begin) })
	next := 0
	for _, name := range names {
		e := entries[name]
		if e.begin < next {
			return fmt.Errorf("tensor %q: begins at byte %d, expected %d: overlap with the tensor before", short(name), e.begin, next)
		}
		if e.begin > next {
			return fmt.Errorf("tensor %q: begins at byte %d, expected %d: a hole before it", short(name), e.begin, next)
		}
		next = e.end
	}
	if next != size {
		return fmt.Errorf("%d bytes of numbers after the last tensor, expected none", size-next)
	}
	return nil
}
