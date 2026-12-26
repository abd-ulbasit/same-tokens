package record

import (
	"bytes"
	"io"
	"math"
	"strings"
	"testing"
	"testing/iotest"
)

// changed is the full example with one piece of its text replaced.
func changed(t *testing.T, old, new string) string {
	t.Helper()
	text := string(written(t, fullRecord()))
	if !strings.Contains(text, old) {
		t.Fatalf("the example does not hold %q", old)
	}
	return strings.Replace(text, old, new, 1)
}

func TestReadRefuses(t *testing.T) {
	// Built from two parts so that this file holds no home path itself.
	home := "/" + "Users/someone/model.gguf"
	for _, c := range []struct{ name, old, new, want string }{
		{"unknown field", `"Cuts"`, `"Extra":1,"Cuts"`, `line 10: found "\"Extra\":1,\"Cuts\"`},
		{"unknown field in an answer", `"Cached":3}`, `"Cached":3,"Extra":1}`, `\"Extra\":1}`},
		{"an empty new field", `"Cuts"`, `"Speaks":"","Cuts"`, `\"Speaks\":\"\"`},
		{"an empty list of a new field", `"Cuts"`, `"Unsaid":[],"Cuts"`, `\"Unsaid\":[]`},
		{"a new field that is null", `"Drafts":7}`, `"Drafts":7,"Counted":null}`, `\"Counted\":null`},
		{"a new field in small letters", `"Cuts"`, `"speaks":"engine","Cuts"`, `would have "{\"Start`},
		{"a new field of another server", `"Cuts"`, `"speaks":"other","Cuts"`, `the file has Speaks`},
		{"missing field", `"Questions":2,`, ``, `\"Questions\":0`},
		{"missing field in an answer", `,"Cached":3}`, `}`, `\"Cached\":0}`},
		{"key in another case", `"Cached":3}`, `"cached":3}`, `\"cached\":3}`},
		{"duplicate key", `"Cached":3}`, `"Cached":4,"Cached":3}`, `\"Cached\":4`},
		{"null number", `"Cached":3}`, `"Cached":null}`, `\"Cached\":null`},
		{"null text", `"Problem":"time limit"`, `"Problem":null`, `\"Problem\":null`},
		{"not whole", `"Cached":3}`, `"Cached":3.5}`, `3.5`},
		{"whole with a point", `"Length":4`, `"Length":4.0`, `4.0`},
		{"float written another way", `"Load":1.25`, `"Load":125e-2`, `125e-2`},
		{"a number as text", `"Length":4`, `"Length":"4"`, `Length`},
		{"not a number", `"Load":1.25`, `"Load":NaN`, `invalid character`},
		{"infinite", `"Load":1.25`, `"Load":1e999`, `1e999`},
		{"negative count", `"Cached":3}`, `"Cached":-3}`, `Cached is negative`},
		{"negative seconds", `"Seconds":3.5`, `"Seconds":-3.5`, `Seconds is negative`},
		{"wrong format", `"Format":1`, `"Format":2`, `Format is 2, want 1`},
		{"no format", `"Format":1,`, ``, `Format is 0, want 1`},
		{"data after the end", "]}\n", "]}\n{}", `after top-level value`},
		{"space after the end", "]}\n", "]}\n\n", `would have ""`},
		{"no end of line", "]}\n", "]}", `would have`},
		{"cut short", "]}\n", "]\n", `unexpected`},
		{"other layout", `"Cuts":[2,3]`, `"Cuts":[2, 3]`, `[2, 3]`},
		{"folder in a file name", `"Name":"q8_0.gguf"`, `"Name":"models/q8_0.gguf"`, `Name holds a folder`},
		{"folder as a file name", `"Name":"q8_0.gguf"`, `"Name":".."`, `Name holds a folder`},
		{"home path", `"q8_0.gguf","--port"`, `"` + home + `","--port"`, `holds a home path`},
		{"not UTF-8", `time limit`, "time \xff limit", `time`},
	} {
		_, err := Read(strings.NewReader(changed(t, c.old, c.new)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), "someone") {
			t.Errorf("%s: the error repeats the home path", c.name)
		}
	}
}

// An error that quotes the file must not carry a path on into a log.
func TestErrorsHidePaths(t *testing.T) {
	for _, path := range []string{"/" + "Users/someone/model.gguf", "/opt/someone/model.gguf"} {
		text := changed(t, `"Cuts"`, `"Extra":"`+path+`","Cuts"`)
		_, err := Read(strings.NewReader(text))
		if err == nil || !strings.Contains(err.Error(), "(path)") || strings.Contains(err.Error(), "someone") {
			t.Errorf("got %v", err)
		}
	}
}

func TestWriteRefuses(t *testing.T) {
	// Built from two parts so that this file holds no home path itself.
	for _, path := range []string{"/" + "Users/a/x", "/" + "home/a/x", "--log=/" + "root/x", "~/x", "~a/x", `C:\` + `Users\a\x`, `c:\` + `users\a`,
		"/Volumes/a/x", "/private/var/folders/ab/x", "\n~a/x", "\t/root/x"} {
		r := fullRecord()
		r.Kills[0].Problem = "open " + path + ": no such file"
		if err := Write(io.Discard, r); err == nil || !strings.Contains(err.Error(), "holds a home path") {
			t.Errorf("%s: got %v", path, err)
		}
	}
	for name, c := range map[string]struct {
		spoil func(*Record)
		want  string
	}{
		"format":                 {func(r *Record) { r.Format = 0 }, "Format is 0, want 1"},
		"folder in a file name":  {func(r *Record) { r.Files[0].Name = `bin\llama-server` }, "Name holds a folder"},
		"home path in the head":  {func(r *Record) { r.Servers[0].Backend = "/" + "home/a/lib.so" }, "holds a home path"},
		"negative count":         {func(r *Record) { r.Runs[0].After.Lost = -1 }, "Lost is negative"},
		"not a number":           {func(r *Record) { r.Runs[0].Load = math.NaN() }, "NaN"},
		"infinite":               {func(r *Record) { r.Runs[0].Seconds = math.Inf(1) }, "+Inf"},
		"text that is not UTF-8": {func(r *Record) { r.Runs[0].Problem = "\xff" }, "not UTF-8"},
	} {
		r := fullRecord()
		c.spoil(&r)
		var b bytes.Buffer
		if err := Write(&b, r); err == nil || !strings.Contains(err.Error(), c.want) || b.Len() != 0 {
			t.Errorf("%s: got %v and %d bytes, want %q and none", name, err, b.Len(), c.want)
		}
	}
}

// A folder outside a home is left to the tool, which removes folders before.
func TestWriteLeavesOtherArguments(t *testing.T) {
	r := fullRecord()
	r.Command = []string{"server", "-hf", "org/model", "http://localhost/homes"}
	written(t, r)
}

func TestTheTwoKindsAreNotMistaken(t *testing.T) {
	if _, err := Read(bytes.NewReader(writtenSpeed(t, fullSpeed()))); err == nil {
		t.Error("Read took a speed file")
	}
	if _, err := ReadSpeed(bytes.NewReader(written(t, fullRecord()))); err == nil {
		t.Error("ReadSpeed took a record")
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, io.ErrShortWrite }

func TestFailingReaderAndWriter(t *testing.T) {
	if err := Write(fullDisk{}, fullRecord()); err == nil {
		t.Error("Write to a full disk gave no error")
	}
	if err := WriteSpeed(fullDisk{}, fullSpeed()); err == nil {
		t.Error("WriteSpeed to a full disk gave no error")
	}
	if _, err := Read(iotest.ErrReader(io.ErrClosedPipe)); err == nil {
		t.Error("Read of a failing reader gave no error")
	}
	if _, err := ReadSpeed(iotest.ErrReader(io.ErrClosedPipe)); err == nil {
		t.Error("ReadSpeed of a failing reader gave no error")
	}
}
