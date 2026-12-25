package report

import (
	"bytes"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

type broken struct{ name, old, new, want string }

// refuses changes one place of a good file and wants an error that says what is
// wrong, and where, if the file is well formed.
func refuses(t *testing.T, good []byte, read func(string) error, cases []broken) {
	t.Helper()
	for _, c := range cases {
		if !strings.Contains(string(good), c.old) {
			t.Fatalf("%s: the example does not hold %q", c.name, c.old)
		}
		err := read(strings.Replace(string(good), c.old, c.new, 1))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
}

func TestReadRunRefuses(t *testing.T) {
	read := func(s string) error { _, err := ReadRun(strings.NewReader(s)); return err }
	refuses(t, writtenRun(t, fullRun()), read, []broken{
		{"unknown key", `"load"`, `"extra":1,"load"`, "line 4, byte 2"},
		{"missing number", `"threads":4,`, ``, "line 2, byte"},
		{"missing list", `,"fingerprints":["858aadf5f0978ed9"]`, ``, "line 7, byte"},
		{"missing text", `"sha256":"` + sha + `",`, ``, `sha256 is "", want 64`},
		{"null list", `"tokens":[3]`, `"tokens":null`, "line 7, byte 11"},
		{"null number", `"threads":4`, `"threads":null`, "line 2, byte 11"},
		{"key twice", `"threads":4`, `"threads":3,"threads":4`, "line 2, byte 11"},
		{"key in another case", `"threads"`, `"Threads"`, "line 2, byte 2"},
		{"two values", "]}\n", "]}\n{}\n", "invalid character '{' after top-level value"},
		{"space after the end", "]}\n", "]}\n\n", "line 11, byte 1"},
		{"cut short", "]}\n", "]\n", "unexpected end of JSON input"},
		{"other layout", `"tokens":[9,0]`, `"tokens":[9, 0]`, "line 6, byte 14"},
		{"not whole", `"threads":4`, `"threads":4.5`, "cannot unmarshal number 4.5 into"},
		{"too large a whole number", `"threads":4`, `"threads":1e30`, "threads"},
		{"too large for float32", `"largest":2`, `"largest":1e39`, "cannot unmarshal number 1e39 into"},
		{"too large for float64", `"load":1.25`, `"load":1e999`, "load"},
		{"more digits than a float32 has", `[-2,0.5]`, `[-2,0.50000000001]`, "line 9, byte"},
		{"not a number", `"load":1.25`, `"load":NaN`, "invalid character 'N'"},
		{"without end", `"load":1.25`, `"load":Infinity`, "invalid character 'I'"},
		{"short fingerprint", print1, print1[1:], `answers[0].fingerprints[0] is "58aadf5f0978ed9"`},
		{"long fingerprint", print1, print1 + "0", `answers[0].fingerprints[0]`},
		{"upper case fingerprint", print1, strings.ToUpper(print1), `answers[0].fingerprints[0]`},
		{"not hex", `"0000000000000000"`, `"000000000000000g"`, `answers[0].fingerprints[1]`},
		{"short sha256", sha, sha[2:], `sha256 is`},
		{"unknown part", `"part":"layer"`, `"part":"Layer"`, `values[1].part is "Layer"`},
	})
}

func TestReadAskRefuses(t *testing.T) {
	read := func(s string) error { _, err := ReadAsk(strings.NewReader(s)); return err }
	refuses(t, writtenAsk(t, fullAsk()), read, []broken{
		{"unknown key", `"watch"`, `"answers":[],"watch"`, "line 5, byte"},
		{"missing key", `"length":64,`, ``, "line 1, byte"},
		{"missing key in a place", `,"position":0`, ``, "line 6, byte 14"},
		{"null question", `[19556]`, `null`, "line 3, byte 1"},
		{"null token", `[19556]`, `[null]`, "line 3, byte 2"},
		{"key in another case", `"length"`, `"LENGTH"`, "line 1, byte 3"},
		{"two values", "]}\n", "]}\n[]", "invalid character '[' after top-level value"},
		{"text for a number", `[19556]`, `["19556"]`, "cannot unmarshal string into"},
	})
}

// An engine that is killed leaves the run file cut off at any byte, or empty.
func TestACutOffRunIsRefused(t *testing.T) {
	for _, r := range []Run{fullRun(), togetherRun()} {
		whole := writtenRun(t, r)
		for n := range len(whole) {
			if _, err := ReadRun(bytes.NewReader(whole[:n])); err == nil {
				t.Errorf("taken when cut off after %d of %d bytes: %q", n, len(whole), whole[:n])
			}
		}
	}
}

// Nothing of a file that is refused may be used.
func TestNothingIsReturnedWithAnError(t *testing.T) {
	run, ask := string(writtenRun(t, fullRun())), string(writtenAsk(t, fullAsk()))
	for _, text := range []string{
		strings.Replace(run, print1, "x", 1),       // a bad text
		strings.Replace(run, `[9,0]`, `[9, 0]`, 1), // another layout
		strings.Replace(run, `"load":1.25`, `"load":"x"`, 1),
	} {
		if r, err := ReadRun(strings.NewReader(text)); err == nil || !reflect.DeepEqual(r, Run{}) {
			t.Errorf("got %+v, %v", r, err)
		}
	}
	for _, text := range []string{
		strings.Replace(ask, `[19556]`, `[19556 ]`, 1),
		strings.Replace(ask, `"watch":[`, `"watch":1,[`, 1),
		strings.Replace(ask, `[1,2]`, `[1,"2"]`, 1),
	} {
		if a, err := ReadAsk(strings.NewReader(text)); err == nil || !reflect.DeepEqual(a, Ask{}) {
			t.Errorf("got %+v, %v", a, err)
		}
	}
}

// A long line is not repeated whole in the error.
func TestErrorStaysShort(t *testing.T) {
	r := fullRun()
	r.Values[0].Numbers = make([]float32, 1000)
	text := strings.Replace(string(writtenRun(t, r)), `0,0]`, `0,0 ]`, 1)
	_, err := ReadRun(strings.NewReader(text))
	if err == nil || len(err.Error()) > 200 {
		t.Errorf("got %v", err)
	}
}

func TestWriteRefuses(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(-1))
	for name, c := range map[string]struct {
		want  string
		spoil func(*Run)
	}{
		"load":        {"unsupported value: NaN", func(r *Run) { r.Load = math.NaN() }},
		"first":       {"unsupported value: +Inf", func(r *Run) { r.Answers[1].First = math.Inf(1) }},
		"last":        {"unsupported value: -Inf", func(r *Run) { r.Answers[1].Last = math.Inf(-1) }},
		"largest":     {"unsupported value: NaN", func(r *Run) { r.Values[1].Largest = nan }},
		"numbers":     {"unsupported value: -Inf", func(r *Run) { r.Values[0].Numbers = []float32{0, inf} }},
		"fingerprint": {`answers[1].fingerprints[0]`, func(r *Run) { r.Answers[1].Fingerprints = []string{"null"} }},
		"part":        {`values[0].part is "null"`, func(r *Run) { r.Values[0].Part = "null" }},
		"sha256":      {`sha256 is ""`, func(r *Run) { r.SHA256 = "" }},
	} {
		r := fullRun()
		c.spoil(&r)
		var b bytes.Buffer
		err := WriteRun(&b, r)
		if err == nil || !strings.Contains(err.Error(), c.want) || b.Len() != 0 {
			t.Errorf("%s: got %v and %d bytes, want %q and none", name, err, b.Len(), c.want)
		}
	}
}

func TestFailingReader(t *testing.T) {
	if _, err := ReadRun(iotest.ErrReader(io.ErrClosedPipe)); err == nil || !strings.Contains(err.Error(), "reading the run file") {
		t.Errorf("run: %v", err)
	}
	if _, err := ReadAsk(iotest.ErrReader(io.ErrClosedPipe)); err == nil || !strings.Contains(err.Error(), "reading the ask file") {
		t.Errorf("ask: %v", err)
	}
}
