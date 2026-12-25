package kills

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// WriteRun writes r, one object on a line. It writes nothing when r holds
// something that would not read back, such as a text that is not UTF-8.
func WriteRun(w io.Writer, r Run) error {
	text, err := encode(r)
	if err == nil {
		_, err = decode(text)
	}
	if err == nil {
		_, err = w.Write(text)
	}
	if err != nil {
		return fmt.Errorf("writing the record of the kills: %w", err)
	}
	return nil
}

// ReadRun reads what WriteRun writes, and nothing else.
func ReadRun(rd io.Reader) (Run, error) {
	data, err := io.ReadAll(rd)
	var r Run
	if err == nil {
		r, err = decode(data)
	}
	if err != nil {
		return Run{}, fmt.Errorf("reading the record of the kills: %w", err)
	}
	return r, nil
}

// decode is strict by writing again, as package report is. encoding/json
// silently accepts keys in another case, the same key twice, null, unknown and
// missing keys, and lists that are longer or shorter than an array. Each of
// those, written again, gives other bytes.
func decode(data []byte) (Run, error) {
	var r Run
	if err := json.Unmarshal(data, &r); err != nil {
		return Run{}, err
	}
	want, err := encode(r)
	if err != nil {
		return Run{}, err
	}
	if !bytes.Equal(data, want) {
		return Run{}, difference(data, want)
	}
	return r, nil
}

// encode gives the one text a record has: the JSON with a new line before every
// object, and [] for a list that is nil, so that null is no part of the form.
// Only outside strings: a Problem can hold any text.
func encode(r Run) ([]byte, error) {
	compact, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	text := make([]byte, 0, len(compact)+len(compact)/16)
	inString := false
	for i := 0; i < len(compact); i++ {
		c := compact[i]
		switch {
		case inString && c == '\\':
			text = append(text, c)
			i++
			c = compact[i]
		case c == '"':
			inString = !inString
		case !inString && c == '{' && i > 0:
			text = append(text, '\n')
		case !inString && bytes.HasPrefix(compact[i:], []byte("null")):
			text = append(text, "[]"...)
			i += len("null") - 1
			continue
		}
		text = append(text, c)
	}
	return append(text, '\n'), nil
}

// difference says where two texts part, with only what is around that place.
func difference(found, want []byte) error {
	i := 0
	for i < min(len(found), len(want)) && found[i] == want[i] {
		i++
	}
	start := bytes.LastIndexByte(found[:i], '\n') + 1
	around := func(text []byte) []byte {
		from := max(start, i-20)
		return text[from:min(from+40, len(text))]
	}
	return fmt.Errorf("line %d, byte %d: found %q where this file would have %q",
		bytes.Count(found[:i], []byte("\n"))+1, i-start+1, around(found), around(want))
}
