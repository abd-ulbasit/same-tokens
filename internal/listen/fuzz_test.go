package listen

import (
	"bytes"
	"encoding/json"
	"strings"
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
	if pieces != want {
		t.Fatalf("a field twice: %q", taken)
	}
	return text
}

func FuzzReadToken(f *testing.F) {
	for _, s := range []string{token + "\n", token, token + "{}\n"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, line []byte) {
		before := bytes.Clone(line)
		got, err := ReadToken(line)
		if !bytes.Equal(line, before) {
			t.Fatalf("changed %q to %q", before, line)
		}
		if err != nil {
			return
		}
		if bytes.IndexByte(line, '\n') != len(line)-1 {
			t.Fatalf("not one whole line: %q", line)
		}
		if got.Position < 0 || got.Token < 0 || got.Engine == "" ||
			len(got.Fingerprint) != 16 || strings.Trim(got.Fingerprint, "0123456789abcdef") != "" {
			t.Fatalf("taken %+v", got)
		}
		again, err := ReadToken(append(written(t, line, got), '\n'))
		if err != nil || again != got {
			t.Fatalf("read again %+v, %v, want %+v", again, err, got)
		}
	})
}

func FuzzReadState(f *testing.F) {
	f.Add([]byte(state))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := ReadState(bytes.NewReader(data))
		if err != nil {
			return
		}
		again, err := ReadState(bytes.NewReader(written(t, data, got)))
		if err != nil || again != got {
			t.Fatalf("read again %+v, %v, want %+v", again, err, got)
		}
	})
}
