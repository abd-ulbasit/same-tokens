package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// WriteRun writes r, one answer, one row of values and one step per line. It writes
// nothing when r holds something that would not read back.
func WriteRun(w io.Writer, r Run) error {
	text, err := encodeRun(r)
	if err := write(w, text, err); err != nil {
		return fmt.Errorf("writing the run file: %w", err)
	}
	return nil
}

// ReadRun reads what WriteRun writes, and nothing else.
func ReadRun(rd io.Reader) (Run, error) {
	var r Run
	err := read(rd, &r, func() ([]byte, error) { return encodeRun(r) })
	if err != nil {
		return Run{}, fmt.Errorf("reading the run file: %w", err)
	}
	return r, nil
}

// WriteAsk writes a, one question and one watched place per line.
func WriteAsk(w io.Writer, a Ask) error {
	text, err := encode(a, nil)
	if err := write(w, text, err); err != nil {
		return fmt.Errorf("writing the ask file: %w", err)
	}
	return nil
}

// ReadAsk reads what WriteAsk writes, and nothing else.
func ReadAsk(rd io.Reader) (Ask, error) {
	var a Ask
	err := read(rd, &a, func() ([]byte, error) { return encode(a, nil) })
	if err != nil {
		return Ask{}, fmt.Errorf("reading the ask file: %w", err)
	}
	return a, nil
}

func write(w io.Writer, text []byte, err error) error {
	if err != nil {
		return err
	}
	_, err = w.Write(text)
	return err
}

// A new line starts before each key of a run or an ask that holds more than one
// value, and before each entry of their lists. No text in a file can match: the
// checks allow no quote, comma or bracket in one.
var lines = strings.NewReplacer(
	`,"threads":`, ",\n"+`"threads":`,
	`,"largest_step":`, ",\n"+`"largest_step":`,
	`,"load":`, ",\n"+`"load":`,
	`,"answers":`, ",\n"+`"answers":`,
	`,"values":`, ",\n"+`"values":`,
	`,"questions":`, ",\n"+`"questions":`,
	`,"watch":`, ",\n"+`"watch":`,
	`,"arrives":`, ",\n"+`"arrives":`,
	`,"broken":`, ",\n"+`"broken":`,
	`,"together":`, ",\n"+`"together":`,
	`,"blocks":`, ",\n"+`"blocks":`,
	`,"counted":`, ",\n"+`"counted":`,
	`[{`, "[\n{", `},{`, "},\n{", // answers, values, places
	`[[`, "[\n[", `],[`, "],\n[", // questions
)

// encode gives the one text a file has. bad is what the check of file found.
func encode(file any, bad error) ([]byte, error) {
	if bad != nil {
		return nil, bad
	}
	text, err := json.Marshal(file)
	if err != nil {
		return nil, err
	}
	// A nil list is an empty one, and null is not part of the form. The checks
	// have seen that no text holds the word.
	whole := strings.ReplaceAll(string(text), "null", "[]")
	return []byte(lines.Replace(whole) + "\n"), nil
}

// encodeRun is encode, and then the steps, one on a line. lines cannot do that:
// it would start a new line after every request inside a step.
func encodeRun(r Run) ([]byte, error) {
	steps := r.Steps
	r.Steps = nil // r is a copy
	text, err := encode(r, checkRun(r))
	if err != nil || len(steps) == 0 {
		return text, err
	}
	// Steps is the last key, so it goes where the file closes.
	text = append(bytes.TrimSuffix(text, []byte("}\n")), ",\n\"steps\":["...)
	for i, step := range steps {
		one, err := json.Marshal(step)
		if err != nil {
			return nil, err
		}
		if step == nil {
			one = []byte("[]") // not null, which is not part of the form
		}
		if i > 0 {
			text = append(text, ',')
		}
		text = append(append(text, '\n'), one...)
	}
	return append(text, "]}\n"...), nil
}

// read is strict by writing again, as package record does. encoding/json
// silently accepts keys in another case, the same key twice, null, and unknown
// and missing keys. Each of those, written again, gives other bytes.
func read(rd io.Reader, file any, again func() ([]byte, error)) error {
	data, err := io.ReadAll(rd)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, file); err != nil {
		return atLine(data, err)
	}
	want, err := again()
	if err != nil || bytes.Equal(data, want) {
		return err
	}
	return difference(data, want)
}

// atLine adds the line to an error of encoding/json, which only counts bytes.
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
	// The offset counts the byte that was wrong, which may be an end of line.
	before := data[:max(offset-1, 0)]
	return fmt.Errorf("line %d: %w", bytes.Count(before, []byte("\n"))+1, err)
}

// difference says where two texts part. Lines can be thousands of bytes long, so
// it shows only what is around that place.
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
