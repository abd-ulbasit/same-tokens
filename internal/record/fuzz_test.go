package record

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// seeds are a good file, small ones, and the ways a file was found to be read
// as something it does not say.
func seeds(f *testing.F, full, empty []byte) {
	f.Add(full)
	f.Add(empty)
	for _, c := range [][2]string{
		{"\n}\n", "\n}\n "},            // space after the end
		{`"Format": 1`, `"format": 1`}, // key in another case
		{`"Format": 1`, `"Format": 1, "Format": 1`},
		{`[]`, `null`},
		{`""`, `"\ufffd"`},
		{`""`, "\"\xff\""},
		{`""`, `"\u0041"`},
		{`""`, `"\/"`},
		{`"Questions": 0`, `"Questions": -0`},
	} {
		f.Add([]byte(strings.Replace(string(empty), c[0], c[1], 1)))
	}
}

// Whatever Read accepts, Write gives back byte for byte.
func FuzzRead(f *testing.F) {
	seeds(f, written(f, fullRecord()), written(f, Record{Head: Head{Format: 1}}))
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := Read(bytes.NewReader(data))
		if err != nil {
			return
		}
		if again := written(t, r); !bytes.Equal(again, data) {
			t.Errorf("accepted %q, writes %q", data, again)
		}
	})
}

func FuzzReadSpeed(f *testing.F) {
	seeds(f, writtenSpeed(f, fullSpeed()), writtenSpeed(f, Speed{Head: Head{Format: 1}}))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := ReadSpeed(bytes.NewReader(data))
		if err != nil {
			return
		}
		if again := writtenSpeed(t, s); !bytes.Equal(again, data) {
			t.Errorf("accepted %q, writes %q", data, again)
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
