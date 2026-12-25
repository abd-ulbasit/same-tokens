// Package listen reads what an engine says: the lines of an answer and its state.
// The router and the program that kills use it. The engine never reads what it
// writes itself, so this is no part of its program.
// If it were wrong, half a token would pass for a token, or a field that is not
// there for 0, and an answer would change with no error.
package listen

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// ReadToken reads one line of an answer and leaves its bytes as they are. A line
// without its new line was cut off, also when what is there is whole JSON.
func ReadToken(line []byte) (wire.Token, error) {
	var t wire.Token
	var err error
	if data, whole := bytes.CutSuffix(line, []byte("\n")); whole {
		err = wire.Strict(data, &t)
	} else {
		err = errors.New("no new line at its end: it was cut off")
	}
	switch {
	case err != nil:
	case t.Position < 0 || t.Token < 0:
		err = fmt.Errorf("position %d and token %d, want 0 or more", t.Position, t.Token)
	case len(t.Fingerprint) != 16 || strings.Trim(t.Fingerprint, "0123456789abcdef") != "":
		err = fmt.Errorf("fingerprint %.40q, want 16 small hex digits", t.Fingerprint)
	case t.Engine == "":
		err = errors.New("an empty engine mark")
	}
	if err != nil {
		return wire.Token{}, fmt.Errorf("reading the line of a token %.200q: %w", line, err)
	}
	return t, nil
}

// ReadState reads a state.
func ReadState(body io.Reader) (wire.State, error) {
	var s wire.State
	// One byte more than the limit, to tell a body that is too long from one that just fits.
	data, err := io.ReadAll(io.LimitReader(body, wire.Limit+1))
	switch {
	case err != nil:
	case len(data) > wire.Limit:
		err = fmt.Errorf("above %d bytes", wire.Limit)
	default:
		err = wire.Strict(data, &s)
	}
	if err != nil {
		return wire.State{}, fmt.Errorf("reading the state of an engine: %w", err)
	}
	return s, nil
}
