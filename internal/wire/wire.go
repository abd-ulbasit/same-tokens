// Package wire is what goes over HTTP: its types, how a question is read, and
// Strict, by which package listen reads the rest. The engine, the router and the
// program that kills share it, so that they agree. It opens no connection.
// If it were wrong, all three would be: a field that is not there would pass for
// 0, and an answer would change with no error.
package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Question asks for Length new tokens behind Tokens.
type Question struct {
	Tokens      []int   `json:"tokens"`
	Length      int     `json:"length"`
	Temperature float64 `json:"temperature"` // 0 or more
	Seed        uint64  `json:"seed"`
}

// Token is one line of an answer.
type Token struct {
	Position    int    `json:"position"` // from 0, the first token of the question
	Token       int    `json:"token"`
	Fingerprint string `json:"fingerprint"`
	Engine      string `json:"engine"` // the start mark of the engine that calculated it
}

// State is what an engine says about itself.
type State struct {
	Engine     string `json:"engine"`     // start mark: random, another one after every start
	Conditions string `json:"conditions"` // equal on two engines that must give the same bits
	Broken     string `json:"broken"`     // "", "rule 1" or "rule 4"
	Waiting    int    `json:"waiting"`    // requests that are not finished
	Questions  int    `json:"questions"`  // taken since the start
	Read       int    `json:"read"`       // tokens in them
	Written    int    `json:"written"`    // tokens chosen
	Steps      int    `json:"steps"`
	Rows       int    `json:"rows"`
	Pushed     int    `json:"pushed"`
}

// Conditions is the header with State.Conditions in it.
const Conditions = "Engine-Conditions"

// Limit is the most that is read of a question or a state.
const Limit = 128 * 1024

// ReadQuestion reads one question. What only a model can judge, its length and
// its tokens, is left to schedule.Fits.
func ReadQuestion(body io.Reader) (Question, error) {
	q := Question{Tokens: []int{}} // so that no error message proposes "tokens":null
	// One byte more than the limit, to tell a body that is too long from one that just fits.
	data, err := io.ReadAll(io.LimitReader(body, Limit+1))
	switch {
	case err != nil:
	case len(data) > Limit:
		err = fmt.Errorf("above %d bytes", Limit)
	default:
		err = Strict(data, &q)
	}
	// null and a negative number are written again as they came.
	switch {
	case err != nil:
	case q.Tokens == nil:
		err = errors.New(`"tokens" is null, want a list`)
	case q.Temperature < 0:
		err = fmt.Errorf("temperature %v, want 0 or more", q.Temperature)
	}
	if err != nil {
		return Question{}, fmt.Errorf("reading the question: %w", err)
	}
	return q, nil
}

// Strict takes data only when value, written again, gives the same bytes, as
// package report does. encoding/json alone would take a name in capitals, keep
// the last of two, and leave a missing field or a null at 0. So a sender writes
// as json.Marshal does: no spaces, no new line, and <, > and & in a text of a
// State as \u escapes. Conditions has none of the three.
func Strict(data []byte, value any) error {
	bad := json.Unmarshal(data, value)
	want, err := json.Marshal(value)
	switch {
	case err != nil:
		return err
	case bad != nil:
		return fmt.Errorf("not the JSON wanted: %.120s", bad) // it can repeat a number at any length
	case !bytes.Equal(data, want):
		// Short pieces from where the two part: a stranger can send 128 KiB.
		i := 0
		for i < min(len(data), len(want)) && data[i] == want[i] {
			i++
		}
		from := max(0, i-10)
		return fmt.Errorf("at byte %d: found %q where json.Marshal writes %q",
			i+1, data[from:min(len(data), from+30)], want[from:min(len(want), from+30)])
	}
	return nil
}
