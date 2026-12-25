package wire

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

// written writes what was taken, and checks that the JSON taken had the same
// fields, each spelled the same. So nothing was made up for a missing one.
func written(t *testing.T, taken []byte, value any) []byte {
	text, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("writing %+v: %v", value, err)
	}
	var before, after map[string]any
	if err := json.Unmarshal(taken, &before); err != nil {
		t.Fatalf("taken %q: %v", taken, err)
	}
	if err := json.Unmarshal(text, &after); err != nil {
		t.Fatal(err)
	}
	if len(before) != len(after) {
		t.Fatalf("taken %q, written %s", taken, text)
	}
	for name := range after {
		if before[name] == nil {
			t.Fatalf("taken %q without %q", taken, name)
		}
	}
	// One object and nothing behind it, no null in it, and no name twice: the
	// pieces are the two braces, and a name and a value for each field.
	d := json.NewDecoder(bytes.NewReader(taken))
	pieces, depth := 0, 0
	for pieces == 0 || depth > 0 {
		next, err := d.Token()
		if err != nil || next == nil {
			t.Fatalf("taken %q: %v, %v", taken, next, err)
		}
		switch next {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
		pieces++
	}
	if rest := bytes.TrimSpace(taken[d.InputOffset():]); len(rest) != 0 {
		t.Fatalf("taken with %q behind it", rest)
	}
	want := 2 + 2*len(after)
	if list, ok := after["tokens"].([]any); ok {
		want += len(list) + 1 // a list is its two brackets and what is in it
	}
	if pieces != want {
		t.Fatalf("a field twice: %q", taken)
	}
	return text
}

func FuzzReadQuestion(f *testing.F) {
	for _, s := range []string{question, question + "{}", `{"seed":1,"seed":1}`, `{"tokens":[null]}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		q, err := ReadQuestion(bytes.NewReader(data))
		if err != nil {
			return
		}
		if len(data) > Limit || q.Tokens == nil {
			t.Fatalf("taken %q", data)
		}
		if at := q.Temperature; !(at >= 0) || math.IsInf(at, 0) {
			t.Fatalf("temperature %v", at)
		}
		again, err := ReadQuestion(bytes.NewReader(written(t, data, q)))
		if err != nil || !reflect.DeepEqual(q, again) {
			t.Fatalf("read again %+v, %v, want %+v", again, err, q)
		}
	})
}
