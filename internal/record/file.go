package record

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// format is the number both kinds of file carry. It goes up when the meaning of
// a file changes, so that an old file is not judged as a new one.
const format = 1

// Write writes r. It refuses, and writes nothing, when the file would hold
// something Read refuses or something that must not become public.
func Write(w io.Writer, r Record) error {
	if err := write(w, r, r.Format); err != nil {
		return fmt.Errorf("writing the results file: %w", err)
	}
	return nil
}

// WriteSpeed is Write for the file of the speed comparison.
func WriteSpeed(w io.Writer, s Speed) error {
	if err := write(w, s, s.Format); err != nil {
		return fmt.Errorf("writing the speed file: %w", err)
	}
	return nil
}

// Read reads a results file. It accepts exactly what Write writes, so an empty
// list comes back as nil.
func Read(rd io.Reader) (Record, error) {
	var r Record
	data, err := parse(rd, &r, false)
	if err == nil {
		r.nilWhenEmpty()
		err = same(data, r, r.Format)
	}
	if err != nil {
		return Record{}, fmt.Errorf("reading the results file: %w", err)
	}
	return r, nil
}

// ReadSpeed is Read for the file of the speed comparison.
func ReadSpeed(rd io.Reader) (Speed, error) {
	var s Speed
	data, err := parse(rd, &s, true)
	if err == nil {
		s.nilWhenEmpty()
		err = same(data, s, s.Format)
	}
	if err != nil {
		return Speed{}, fmt.Errorf("reading the speed file: %w", err)
	}
	return s, nil
}

func write(w io.Writer, file any, version int) error {
	text, err := encode(file, version)
	if err != nil {
		return err
	}
	_, err = w.Write(text)
	return err
}

// encode gives the one text a file has.
func encode(file any, version int) ([]byte, error) {
	if version != format {
		return nil, fmt.Errorf("Format is %d, want %d", version, format)
	}
	var compact bytes.Buffer
	encoder := json.NewEncoder(&compact)
	encoder.SetEscapeHTML(false) // log lines stay readable
	if err := encoder.Encode(file); err != nil {
		return nil, err
	}
	text, err := layout(bytes.TrimSuffix(compact.Bytes(), []byte("\n")))
	if err != nil {
		return nil, err
	}
	return text, check(text)
}

// parse fills file from all of rd. It is lenient on purpose: same is what refuses.
func parse(rd io.Reader, file any, speed bool) ([]byte, error) {
	data, err := io.ReadAll(rd)
	if err != nil {
		return nil, err
	}
	// Said first, or the answer would be a puzzling difference in some line.
	var kind struct{ Runs, Rounds json.RawMessage }
	err = json.Unmarshal(data, &kind)
	switch {
	case err != nil:
	case speed && kind.Runs != nil:
		return nil, errors.New("found Runs: this is not a speed file")
	case !speed && kind.Rounds != nil:
		return nil, errors.New("found Rounds: this is a speed file")
	default:
		err = json.Unmarshal(data, file)
	}
	return data, atLine(data, err)
}

// atLine adds the line to an error of encoding/json that knows its place.
func atLine(data []byte, err error) error {
	var syntax *json.SyntaxError
	var wrongType *json.UnmarshalTypeError
	var offset int64
	switch {
	case errors.As(err, &syntax):
		offset = syntax.Offset
	case errors.As(err, &wrongType):
		offset = wrongType.Offset
	default:
		return err
	}
	return fmt.Errorf("line %d: %w", 1+bytes.Count(data[:offset], []byte("\n")), err)
}

// same is what makes reading strict. encoding/json silently accepts keys in
// another case, the same key twice, unknown and missing keys, and null. Each of
// those, written again, gives other bytes than were read. So does a file that was
// only laid out another way: these files are written by the tool, not by hand.
func same(data []byte, file any, version int) error {
	want, err := encode(file, version)
	if err != nil || bytes.Equal(data, want) {
		return err
	}
	found, wanted := strings.SplitAfter(string(data), "\n"), strings.SplitAfter(string(want), "\n")
	i := 0
	for i < len(found) && i < len(wanted) && found[i] == wanted[i] {
		i++
	}
	at := 0
	for i < len(found) && i < len(wanted) && at < len(found[i]) && at < len(wanted[i]) && found[i][at] == wanted[i][at] {
		at++
	}
	return fmt.Errorf("line %d, byte %d: found %s where this file would have %s",
		i+1, at+1, excerpt(found, i, at), excerpt(wanted, i, at))
}

// excerpt quotes the part of a line around a place. An answer's line is long.
func excerpt(lines []string, i, at int) string {
	if i >= len(lines) || lines[i] == "" {
		return "nothing"
	}
	line := homePath.ReplaceAllString(strings.TrimSuffix(lines[i], "\n"), "(a home path)")
	from := max(0, min(at-40, len(line)))
	return fmt.Sprintf("%q", line[from:min(len(line), from+80)])
}

// nilWhenEmpty undoes what decoding [] does, so that a value read back equals
// the one written, which was built with nil lists.
func (h *Head) nilWhenEmpty() {
	h.Command, h.Files, h.Servers = orNil(h.Command), orNil(h.Files), orNil(h.Servers)
}

func (r *Record) nilWhenEmpty() {
	r.Head.nilWhenEmpty()
	r.Cuts, r.Runs, r.Kills = orNil(r.Cuts), orNil(r.Runs), orNil(r.Kills)
	for i := range r.Runs {
		r.Runs[i].nilWhenEmpty()
	}
	for i := range r.Kills {
		k := &r.Kills[i]
		k.Received, k.Counts = orNil(k.Received), orNil(k.Counts)
		k.Rest.nilWhenEmpty()
	}
}

func (s *Speed) nilWhenEmpty() {
	s.Head.nilWhenEmpty()
	s.Rounds = orNil(s.Rounds)
	for i := range s.Rounds {
		s.Rounds[i].Run.nilWhenEmpty()
	}
}

func (r *Run) nilWhenEmpty() {
	r.Answers = orNil(r.Answers)
	for i := range r.Answers {
		r.Answers[i].nilWhenEmpty()
	}
}

func (a *Answer) nilWhenEmpty() { a.Sent, a.Tokens = orNil(a.Sent), orNil(a.Tokens) }

func orNil[T any](list []T) []T {
	if len(list) == 0 {
		return nil
	}
	return list
}
