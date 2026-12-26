package record

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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

	{"Features", "Features", func(r *Record) { r.Features = "avx2" }, func(s *Speed) { s.Features = "avx2" }},
	{"Steps before a run", "Steps", func(r *Record) { r.Runs[0].Before.Steps = &Steps{} },
		func(s *Speed) { s.Rounds[1].Run.Before.Steps = &Steps{} }},
	{"Steps after a run", "Steps", func(r *Record) { r.Runs[1].After.Steps = &Steps{Lines: 1} },
		func(s *Speed) { s.Rounds[0].Run.After.Steps = &Steps{Odd: 1} }},
	{"Steps before a rest", "Steps", func(r *Record) { r.Kills[1].Before.Steps = &Steps{} }, nil},
	{"Steps after a rest", "Steps", func(r *Record) { r.Kills[0].After.Steps = &Steps{} }, nil},
	{"First", "First", func(r *Record) { r.Kills[1].First = &FirstHalf{} }, nil},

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
	who := "a field that only a table or a price of our engine may have"
	switch field {
	case "Features", "Steps", "First":
		who = "a field that only a table of vLLM may have"
	case "Speaks", "Unsaid":
		who = "a field that only a table of vLLM, or a table or a price of our engine, may have"
	}
	want := "the file has " + field + ", " + who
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

func refusedTable(t *testing.T, name, field string, r Record) {
	t.Helper()
	refused(t, "table with "+name, field, r, r.Head,
		func(b *bytes.Buffer) error { return Write(b, r) },
		func(b *bytes.Buffer) error { _, err := Read(b); return err })
}

func refusedSpeed(t *testing.T, name, field string, s Speed) {
	t.Helper()
	refused(t, "speed file with "+name, field, s, s.Head,
		func(b *bytes.Buffer) error { return WriteSpeed(b, s) },
		func(b *bytes.Buffer) error { _, err := ReadSpeed(b); return err })
}

// ofVLLMTable says that a table of vLLM may hold the field.
func ofVLLMTable(field string) bool {
	return slices.Contains([]string{"Speaks", "Unsaid", "Features", "Steps", "First"}, field)
}

// A file of llama.cpp and a speed file hold none of them.
func TestNewFieldsAreClosed(t *testing.T) {
	for _, c := range closed {
		r := fullRecord()
		c.table(&r)
		if r.Speaks != "engine" && r.Speaks != "vllm" && !ofVLLMTable(c.field) {
			refusedTable(t, c.name, c.field, r)
		} else if r.Speaks == "" && ofVLLMTable(c.field) {
			refusedTable(t, c.name, c.field, r)
		}
		if c.speed == nil {
			continue
		}
		s := fullSpeed()
		c.speed(&s)
		refusedSpeed(t, c.name, c.field, s)
		// Also under our engine's name: nobody has rules for its speed file.
		s.Speaks = "engine"
		refusedSpeed(t, c.name+" of our engine", "Speaks", s)
	}
}

// A table of vLLM is written and read with each of its own.
func TestVLLMsTableHoldsItsFields(t *testing.T) {
	seen := 0
	for _, c := range closed {
		r := fullRecord()
		r.Speaks = "vllm"
		c.table(&r)
		if r.Speaks != "vllm" || !ofVLLMTable(c.field) {
			continue
		}
		seen++
		got, err := Read(bytes.NewReader(written(t, r)))
		if err != nil || !reflect.DeepEqual(got, r) {
			t.Errorf("%s: read back %+v, %v", c.name, got, err)
		}
	}
	if seen != 8 {
		t.Errorf("%d fields tried, want the 8 places of vLLM's", seen)
	}
}

// Our engine's fields it may not hold, in any of their places.
func TestVLLMsTableHoldsNoneOfOurEngines(t *testing.T) {
	seen := 0
	for _, c := range closed {
		r := fullRecord()
		r.Speaks = "vllm"
		c.table(&r)
		if r.Speaks != "vllm" || ofVLLMTable(c.field) {
			continue
		}
		seen++
		refusedTable(t, c.name+" of vLLM", c.field, r)
	}
	if seen != 15 {
		t.Errorf("%d fields tried, want the 15 places of our engine's", seen)
	}
}

// A name nobody knows never will have rules: such a file holds nothing, not even
// its name. A speed file of vLLM has none either.
func TestNewFieldsOfOtherServers(t *testing.T) {
	s := fullSpeed()
	s.Speaks = "vllm"
	refusedSpeed(t, "vllm", "Speaks", s)
	for _, speaks := range []string{"Engine", "engine ", "vllm ", "VLLM", "llama.cpp"} {
		r := fullRecord()
		r.Speaks = speaks
		refusedTable(t, speaks, "Speaks", r)
		s := fullSpeed()
		s.Speaks = speaks
		refusedSpeed(t, speaks, "Speaks", s)
	}
}

// Our engine's table is written and read with every one of its own.
func TestOurEnginesTableHoldsThem(t *testing.T) {
	for _, c := range closed {
		r := fullRecord()
		r.Speaks = "engine"
		c.table(&r)
		if r.Speaks != "engine" || slices.Contains([]string{"Features", "Steps", "First"}, c.field) {
			continue
		}
		got, err := Read(bytes.NewReader(written(t, r)))
		if err != nil || !reflect.DeepEqual(got, r) {
			t.Errorf("%s: read back %+v, %v", c.name, got, err)
		}
	}
}

// Our engine's table has none of those of vLLM alone, in the first place or in
// the last.
func TestOurEnginesTableHasNoneOfThoseOfVLLM(t *testing.T) {
	last := func(r *Record) (*Run, *Kill) { return &r.Runs[len(r.Runs)-1], &r.Kills[len(r.Kills)-1] }
	for name, c := range map[string]struct {
		field string
		put   func(*Record)
	}{
		"Features":              {"Features", func(r *Record) { r.Features = "avx2" }},
		"before the first run":  {"Steps", func(r *Record) { r.Runs[0].Before.Steps = &Steps{} }},
		"after the first run":   {"Steps", func(r *Record) { r.Runs[0].After.Steps = &Steps{} }},
		"before the last run":   {"Steps", func(r *Record) { run, _ := last(r); run.Before.Steps = &Steps{} }},
		"after the last run":    {"Steps", func(r *Record) { run, _ := last(r); run.After.Steps = &Steps{} }},
		"before the first rest": {"Steps", func(r *Record) { r.Kills[0].Before.Steps = &Steps{} }},
		"after the first rest":  {"Steps", func(r *Record) { r.Kills[0].After.Steps = &Steps{} }},
		"before the last rest":  {"Steps", func(r *Record) { _, k := last(r); k.Before.Steps = &Steps{} }},
		"after the last rest":   {"Steps", func(r *Record) { _, k := last(r); k.After.Steps = &Steps{} }},
		"of the first kill":     {"First", func(r *Record) { r.Kills[0].First = &FirstHalf{} }},
		"of the last kill":      {"First", func(r *Record) { _, k := last(r); k.First = &FirstHalf{} }},
	} {
		r := fullRecord()
		r.Speaks = "engine"
		c.put(&r)
		refusedTable(t, name+" of our engine", c.field, r)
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

// A price is of our engine and may have its fields. Those of vLLM alone it may
// not have: nobody may use them in any file.
func TestAPriceHasNoneOfThoseOfVLLM(t *testing.T) {
	for name, c := range map[string]struct {
		field string
		put   func(*Price)
	}{
		"Features": {"Features", func(p *Price) { p.Features = "avx2" }},
		"before":   {"Steps", func(p *Price) { p.Rounds[1].Run.Before.Steps = &Steps{} }},
		"after":    {"Steps", func(p *Price) { p.Rounds[0].Run.After.Steps = &Steps{} }},
	} {
		p := fullPrice()
		c.put(&p)
		refused(t, "price with "+name, c.field, p, p.Head,
			func(b *bytes.Buffer) error { return WritePrice(b, p) },
			func(b *bytes.Buffer) error { _, err := ReadPrice(b); return err })
	}
}
