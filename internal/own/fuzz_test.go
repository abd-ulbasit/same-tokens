package own

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// Whatever is read without an error is the whole answer and nothing else: the
// lines written again from the events are the bytes that came.
func FuzzReadLines(f *testing.F) {
	one, two := line(3, 7, "A"), line(4, 8, "A")
	for _, seed := range []string{one + two, one, "", one + one, one + line(4, 8, "B"), one + two + two, one + two[:9]} {
		f.Add(seed, 2)
		f.Add(seed, -1)
	}
	f.Fuzz(func(t *testing.T, answer string, length int) {
		var again strings.Builder
		events, mark := 0, ""
		err := readLines(strings.NewReader(answer), 3, length, func(e client.Event) {
			data, err := json.Marshal(wire.Token{Position: 3 + events, Token: e.Tokens[0], Fingerprint: e.Scores[0], Engine: e.Start})
			if err != nil {
				t.Fatal(err)
			}
			again.Write(append(data, '\n'))
			if events++; events == 1 {
				mark = e.Start
			}
			if e.Start != mark || e.Count != events || e.Final != (events == length) {
				t.Errorf("event %d of %d: %+v, the first mark %q", events, length, e, mark)
			}
		})
		if err == nil && (events != length || again.String() != answer) {
			t.Errorf("%q: %d of %d lines taken, written again %q", answer, events, length, again.String())
		}
	})
}
