package record

import (
	"bytes"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// seeds are a good file, small ones, and the ways a file was found to be read
// as something it does not say.
func seeds(f *testing.F, full, empty []byte) {
	f.Add(full)
	f.Add(empty)
	for _, c := range [][2]string{
		{"}\n", "}\n "},              // space after the end
		{`"Format":1`, `"format":1`}, // key in another case
		{`"Format":1`, `"Format":1,"Format":1`},
		{`null`, `[]`},
		{`""`, `"\ufffd"`},
		{`""`, "\"\xff\""},
		{`""`, `"\u0041"`},
		{`""`, `"\/"`},
		{`"Questions":0`, `"Questions":-0`},
	} {
		f.Add([]byte(strings.Replace(string(empty), c[0], c[1], 1)))
	}
}

// closedSeeds are good files with one new field each, as a later writer would
// write them.
func closedSeeds(f *testing.F) {
	for _, c := range closed {
		r := fullRecord()
		c.table(&r)
		text, err := layout(r, r.Head)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(text)
		if c.speed != nil {
			s := fullSpeed()
			c.speed(&s)
			if text, err = layout(s, s.Head); err != nil {
				f.Fatal(err)
			}
			f.Add(text)
		}
	}
}

// hasNewKey says that a text has the key of a new field. Inside a text the
// quotes are escaped, so none of these can match there. Start is left out: a
// server has that key too.
var newKey = regexp.MustCompile(`"(?i:Speaks|Unsaid|Broken|Counted|Scores|Marked|Features|Steps|First)":`)

// ourKey is a new field that a table of vLLM may not have.
var ourKey = regexp.MustCompile(`"(?i:Broken|Counted|Scores|Marked)":`)

// Whatever Read accepts, Write gives back byte for byte, and only a table of our
// engine or of vLLM has a new field, each none of the other's.
func FuzzRead(f *testing.F) {
	seeds(f, written(f, fullRecord()), written(f, Record{Head: Head{Format: 1}}))
	closedSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := Read(bytes.NewReader(data))
		if err != nil {
			return
		}
		if again := written(t, r); !bytes.Equal(again, data) {
			t.Errorf("accepted %q, writes %q", data, again)
		}
		switch r.Speaks {
		case "engine":
		case "vllm":
			if ourKey.Match(data) {
				t.Errorf("accepted a field of our engine: %q", data)
			}
		default:
			if newKey.Match(data) {
				t.Errorf("accepted a new field: %q", data)
			}
		}
	})
}

func FuzzReadSpeed(f *testing.F) {
	seeds(f, writtenSpeed(f, fullSpeed()), writtenSpeed(f, Speed{Head: Head{Format: 1}}))
	closedSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := ReadSpeed(bytes.NewReader(data))
		if err != nil {
			return
		}
		if again := writtenSpeed(t, s); !bytes.Equal(again, data) {
			t.Errorf("accepted %q, writes %q", data, again)
		}
		if newKey.Match(data) || s.Speaks != "" {
			t.Errorf("accepted a new field: %q", data)
		}
	})
}

// The other way round: whatever Write accepts, Read gives back. Text from a
// server's log or an error is the part we do not choose.
func FuzzWriteText(f *testing.F) {
	for _, s := range []string{"", "plain", "\xff", `\ufffd`, "\ufffd", "\u2028<&>\x00\r\t\b\f", `"Answers": [{`, `null \`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r := Record{Head: Head{Format: 1, System: s}, Runs: []Run{{Problem: s, Answers: []Answer{{}}}}}
		var b bytes.Buffer
		if Write(&b, r) != nil {
			return
		}
		got, err := Read(&b)
		if err != nil || !reflect.DeepEqual(got, r) {
			t.Errorf("%q: read back %+v, %v", s, got, err)
		}
	})
}
