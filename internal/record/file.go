package record

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

// format is the number every kind of file carries. It goes up when the meaning of
// a file changes, so that an old file is not judged as a new one.
const format = 1

// Write writes r. It refuses, and writes nothing, when the file would hold
// something that must not become public or would not read back as it was.
func Write(w io.Writer, r Record) error {
	if err := write(w, r, r.Head); err != nil {
		return fmt.Errorf("writing the results file: %w", err)
	}
	return nil
}

// WriteSpeed is Write for the file of the speed comparison.
func WriteSpeed(w io.Writer, s Speed) error {
	if err := write(w, s, s.Head); err != nil {
		return fmt.Errorf("writing the speed file: %w", err)
	}
	return nil
}

// Read reads a results file. It accepts exactly what Write writes.
func Read(rd io.Reader) (Record, error) {
	var r Record
	if err := read(rd, &r, &r.Head); err != nil {
		return Record{}, fmt.Errorf("reading the results file: %w", err)
	}
	return r, nil
}

// ReadSpeed is Read for the file of the speed comparison.
func ReadSpeed(rd io.Reader) (Speed, error) {
	var s Speed
	if err := read(rd, &s, &s.Head); err != nil {
		return Speed{}, fmt.Errorf("reading the speed file: %w", err)
	}
	return s, nil
}

func write(w io.Writer, file any, head Head) error {
	text, err := encode(file, head)
	if err != nil {
		return err
	}
	_, err = w.Write(text)
	return err
}

// A new line starts before each of these keys, and before each object in a list,
// which is told by its first key. A text cannot match: its quotes are escaped.
var (
	ownLine   = []string{"System", "Command", "Files", "QuestionsSHA256", "Servers", "Cuts", "Runs", "Kills", "Switch", "Rounds", "Answers", "Rest"}
	listFirst = []string{"Name", "Start", "Situation", "Question", "Limit", "Fast"}

	negative = regexp.MustCompile(`"(\w+)":-`) // a number on its own, not in a list
)

// encode gives the one text a file has, when it may be a file at all.
func encode(file any, head Head) ([]byte, error) {
	if name := newField(file); name != "" {
		return nil, fmt.Errorf("the file has %s, a field that only a table or a price of our engine may have: the judge has no rules for it here", name)
	}
	return layout(file, head)
}

// layout is the text of a file, whichever fields it has.
func layout(file any, head Head) ([]byte, error) {
	if head.Format != format {
		return nil, fmt.Errorf("Format is %d, want %d", head.Format, format)
	}
	for _, f := range head.Files {
		if strings.ContainsAny(f.Name, `/\`) || f.Name == "." || f.Name == ".." {
			return nil, fmt.Errorf("a file's Name holds a folder: %q", Clean(f.Name))
		}
	}
	// JSON would replace such bytes without a word. Printing keeps them, in
	// every field there is.
	if !utf8.ValidString(fmt.Sprint(file)) {
		return nil, errors.New("a text holds bytes that are not UTF-8")
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false) // log lines stay readable
	if err := encoder.Encode(file); err != nil {
		return nil, err
	}
	text := out.String()
	for _, key := range ownLine {
		text = strings.ReplaceAll(text, `"`+key+`":`, "\n"+`"`+key+`":`)
	}
	for _, key := range listFirst {
		for _, before := range []string{"[", ","} {
			text = strings.ReplaceAll(text, before+`{"`+key+`":`, before+"\n"+`{"`+key+`":`)
		}
	}
	return []byte(text), publishable(text)
}

// publishable is the last guard before a text becomes a public file.
func publishable(text string) error {
	for i, line := range strings.Split(text, "\n") {
		if homePath.MatchString(line) {
			// The line is not repeated: errors end up in public logs.
			return fmt.Errorf("line %d holds a home path", i+1)
		}
		for _, found := range negative.FindAllStringSubmatch(line, -1) {
			if found[1] != "Signal" { // how a process ended, not a count
				return fmt.Errorf("line %d: %s is negative", i+1, found[1])
			}
		}
	}
	return nil
}

// read is strict by writing again. encoding/json silently accepts keys in another
// case, the same key twice, and unknown and missing keys. Each of those, written
// again, gives other bytes than were read.
func read(rd io.Reader, file any, head *Head) error {
	data, err := io.ReadAll(rd)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, file); err != nil {
		return err
	}
	want, err := encode(file, *head)
	if err != nil || bytes.Equal(data, want) {
		return err
	}
	// The empty line stands for the end, so that the shorter text has one too.
	found := append(strings.SplitAfter(string(data), "\n"), "")
	wanted := append(strings.SplitAfter(string(want), "\n"), "")
	i := 0
	for i < min(len(found), len(wanted))-1 && found[i] == wanted[i] {
		i++
	}
	return fmt.Errorf("line %d: found %q where this file would have %q",
		i+1, Clean(found[i]), Clean(wanted[i]))
}
