package record

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every place a new field can be, each alone. speed is nil where a speed file
// has no such place.
var closed = []struct {
	name, field string
	table       func(*Record)
	speed       func(*Speed)
}{
	{"Speaks engine", "Speaks", func(r *Record) { r.Speaks = "engine" }, func(s *Speed) { s.Speaks = "engine" }},
	{"Speaks vllm", "Speaks", func(r *Record) { r.Speaks = "vllm" }, func(s *Speed) { s.Speaks = "vllm" }},
	{"Unsaid", "Unsaid", func(r *Record) { r.Unsaid = []string{"Cached"} }, func(s *Speed) { s.Unsaid = []string{"Cached"} }},
	{"Broken", "Broken", func(r *Record) { r.Servers[0].Broken = "rule 1" }, func(s *Speed) { s.Servers[0].Broken = "rule 1" }},
	{"Counted before a run", "Counted", func(r *Record) { r.Runs[0].Before.Counted = &Counted{} },
		func(s *Speed) { s.Rounds[1].Run.Before.Counted = &Counted{} }},
	{"Counted after a run", "Counted", func(r *Record) { r.Runs[1].After.Counted = &Counted{Asked: 1, Rows: 2} },
		func(s *Speed) { s.Rounds[0].Run.After.Counted = &Counted{Asked: 1} }},
	{"Scores of an answer", "Scores", func(r *Record) { r.Runs[1].Answers[0].Scores = []string{"00"} },
		func(s *Speed) { s.Rounds[1].Run.Answers[0].Scores = []string{"00"} }},
	{"Start of an answer", "Start", func(r *Record) { r.Runs[0].Answers[1].Start = "a" },
		func(s *Speed) { s.Rounds[0].Run.Answers[0].Start = "a" }},
	{"Scores of a kill", "Scores", func(r *Record) { r.Kills[1].Scores = []string{"00"} }, nil},
	{"Marked", "Marked", func(r *Record) { r.Kills[1].Marked = "a" }, nil},
	{"Counted before a rest", "Counted", func(r *Record) { r.Kills[1].Before.Counted = &Counted{} }, nil},
	{"Counted after a rest", "Counted", func(r *Record) { r.Kills[1].After.Counted = &Counted{} }, nil},
	{"Scores of a rest", "Scores", func(r *Record) { r.Kills[0].Rest.Scores = []string{"00"} }, nil},
	{"Start of a rest", "Start", func(r *Record) { r.Kills[0].Rest.Start = "a" }, nil},

	// Third in each list: a look at only the first one or two would pass it over.
	{"Broken of a third server", "Broken",
		func(r *Record) { r.Servers = third(r.Servers, Server{Broken: "rule 1"}) },
		func(s *Speed) { s.Servers = third(s.Servers, Server{Broken: "rule 1"}) }},
	{"a third run", "Counted",
		func(r *Record) { r.Runs = third(r.Runs, Run{Before: Counters{Counted: &Counted{}}}) },
		func(s *Speed) { s.Rounds = third(s.Rounds, Round{Run: Run{Before: Counters{Counted: &Counted{}}}}) }},
	{"a third answer", "Start",
		func(r *Record) { r.Runs[0].Answers = third(r.Runs[0].Answers, Answer{Start: "a"}) },
		func(s *Speed) { s.Rounds[1].Run.Answers = third(s.Rounds[1].Run.Answers, Answer{Start: "a"}) }},
	{"a third kill", "Marked", func(r *Record) { r.Kills = third(r.Kills, Kill{Marked: "a"}) }, nil},
}

// third is list made longer until last is the third entry or a later one, and
// its last.
func third[T any](list []T, last T) []T {
	var empty T
	for len(list) < 2 {
		list = append(list, empty)
	}
	return append(list, last)
}

// refused checks that file, which has the field, is neither written nor read.
// The text to read is the one a later writer would write, so that only the field
// can be the reason.
func refused(t *testing.T, name, field string, file any, head Head, write, read func(*bytes.Buffer) error) {
	t.Helper()
	want := "the file has " + field + ", a field that no file may have yet"
	var out bytes.Buffer
	if err := write(&out); err == nil || !strings.Contains(err.Error(), want) || out.Len() != 0 {
		t.Errorf("%s: writing gave %v and %d bytes, want %q and none", name, err, out.Len(), want)
	}
	text, err := layout(file, head)
	if err != nil || !bytes.Contains(text, []byte(`"`+field+`":`)) {
		t.Fatalf("%s: the text to read does not have the field: %v\n%s", name, err, text)
	}
	if err := read(bytes.NewBuffer(text)); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s: reading gave %v, want %q", name, err, want)
	}
}

func TestNewFieldsAreClosed(t *testing.T) {
	for _, c := range closed {
		r := fullRecord()
		c.table(&r)
		refused(t, "table with "+c.name, c.field, r, r.Head,
			func(b *bytes.Buffer) error { return Write(b, r) },
			func(b *bytes.Buffer) error { _, err := Read(b); return err })
		if c.speed == nil {
			continue
		}
		s := fullSpeed()
		c.speed(&s)
		refused(t, "speed file with "+c.name, c.field, s, s.Head,
			func(b *bytes.Buffer) error { return WriteSpeed(b, s) },
			func(b *bytes.Buffer) error { _, err := ReadSpeed(b); return err })
	}
}

// The new fields are left out when empty: the files in results/ were made before
// them, and must keep every byte.
func TestCommittedFilesKeepTheirBytes(t *testing.T) {
	seen := 0
	err := filepath.WalkDir("../../results", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".json" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var again bytes.Buffer
		if strings.HasSuffix(path, "-speed.json") {
			var s Speed
			if s, err = ReadSpeed(bytes.NewReader(data)); err == nil {
				err = WriteSpeed(&again, s)
			}
		} else {
			var r Record
			if r, err = Read(bytes.NewReader(data)); err == nil {
				err = Write(&again, r)
			}
		}
		if err != nil || !bytes.Equal(again.Bytes(), data) {
			t.Errorf("%s: written again it differs: %v", path, err)
		}
		seen++
		return nil
	})
	// 13 were there when the fields came; fewer would mean the walk missed some.
	if err != nil || seen < 13 {
		t.Errorf("%d files read, %v; want the 13 of results/ or more", seen, err)
	}
}
