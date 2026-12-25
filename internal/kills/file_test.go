package kills

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// small is a record with every field filled, and texts that look like JSON.
func small() Run {
	answer := Answer{Question: 1, Temperature: 0.8, Seed: 9, Problem: "", Wait: 3,
		Lines: []wire.Token{{Position: 1, Token: 2, Fingerprint: "0123456789abcdef", Engine: "A"}}}
	lost := Answer{Question: 2, Lines: []wire.Token{}, Problem: `cut: null, "x" \ ,{ {`}
	return Run{
		Where: "pods", Length: 64,
		Alone: [2][]Answer{{answer}, {lost}},
		Kills: []Kill{{Victim: "A", Survivor: "B", Conditions: [2]string{"c", "d"}, Broken: "rule 1",
			Last: wire.State{Engine: "A", Waiting: 2}, Signal: 9, Pod: "u Failed 137 Error 0",
			Before: wire.State{Read: 1}, After: wire.State{Read: 2}, Next: "C",
			Answers: [4]Answer{answer, lost, answer, lost}}},
	}
}

func written(t testing.TB, r Run) string {
	t.Helper()
	var b bytes.Buffer
	if err := WriteRun(&b, r); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestWrittenAndReadBack(t *testing.T) {
	text := written(t, small())
	got, err := ReadRun(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	// A list that was nil comes back empty; the written text is the same.
	if written(t, got) != text {
		t.Errorf("written again it differs:\n%s", written(t, got))
	}
	if !reflect.DeepEqual(got.Kills[0].Answers[1], small().Kills[0].Answers[1]) {
		t.Errorf("got %+v", got.Kills[0].Answers[1])
	}
	if !strings.HasPrefix(text, `{"where":"pods","length":64,"alone":[[`+"\n"+`{"question":1,`) {
		t.Errorf("starts %.80q", text)
	}
}

// A nil list is written as [], so that null is no part of the form.
func TestNilListsAreEmpty(t *testing.T) {
	text := written(t, Run{})
	if strings.Contains(text, "null") || !strings.Contains(text, `"kills":[]`) {
		t.Errorf("written %s", text)
	}
}

func TestRefused(t *testing.T) {
	text := written(t, small())
	const differs = "where this file would have"
	for _, c := range []struct{ old, new, says string }{
		{text, ``, "unexpected end"},
		{`"where"`, `"Where"`, differs},
		{`"length":64,`, ``, differs},
		{`"length":64`, `"length":64,"length":64`, differs},
		{`"length":64`, `"length":64,"extra":1`, differs},
		{`"signal":9,`, ``, differs},
		{`"wait":3`, `"wait":3.0`, "cannot unmarshal"},
		{`"conditions":["c","d"]`, `"conditions":["c"]`, differs},
		{`"conditions":["c","d"]`, `"conditions":["c","d","e"]`, differs},
		{`"lines":[]`, `"lines":null`, differs},
		{`"next":"C"`, `"next": "C"`, differs},
		{text, text + " ", differs},
		{text, strings.TrimSuffix(text, "\n"), differs},
		{text, text + text, "after top-level value"},
	} {
		changed := strings.Replace(text, c.old, c.new, 1)
		if changed == text {
			t.Fatalf("%q is not in the text", c.old)
		}
		if _, err := ReadRun(strings.NewReader(changed)); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%.40q for %.40q: got %v, want one that says %q", c.new, c.old, err, c.says)
		}
	}
}

// The first place that differs is named by its line and byte.
func TestPlaceNamed(t *testing.T) {
	text := strings.Replace(written(t, small()), `"token":2`, `"token": 2`, 1)
	_, err := ReadRun(strings.NewReader(text))
	if err == nil || !strings.Contains(err.Error(), "line 3, byte 23:") {
		t.Errorf("got %v", err)
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error)  { return 0, errors.New("cut off") }
func (failing) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestReadAndWriteFail(t *testing.T) {
	if _, err := ReadRun(failing{}); err == nil || !strings.Contains(err.Error(), "cut off") {
		t.Errorf("got %v", err)
	}
	if err := WriteRun(failing{}, small()); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("got %v", err)
	}
}

// What would not read back, or cannot be JSON, is not written.
func TestNotWritten(t *testing.T) {
	bad := small()
	bad.Kills[0].Pod = "\xff"
	nan := small()
	zero := 0.0
	nan.Alone[0][0].Temperature = zero / zero
	for _, r := range []Run{bad, nan} {
		var b bytes.Buffer
		if err := WriteRun(&b, r); err == nil || b.Len() != 0 {
			t.Errorf("got %v and %d bytes", err, b.Len())
		}
	}
}

// Whatever is taken is written back byte for byte.
func FuzzReadRun(f *testing.F) {
	f.Add([]byte(written(f, small())))
	f.Add([]byte(written(f, Run{})))
	f.Add([]byte(`{"where":null}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := ReadRun(bytes.NewReader(data))
		if err != nil {
			return
		}
		if again := written(t, r); again != string(data) {
			t.Fatalf("taken %q, written %q", data, again)
		}
	})
}
