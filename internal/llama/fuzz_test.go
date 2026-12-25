package llama

import (
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/client"
)

func FuzzReadEvents(f *testing.F) {
	f.Add(saved(f, "stream-emoji.txt"))
	f.Add(partial + ":\n\n" + final)
	f.Fuzz(func(t *testing.T, stream string) {
		var events []client.Event
		err := readEvents(strings.NewReader(stream), func(e client.Event) { events = append(events, e) })
		for i, e := range events {
			if e.Count < 0 || e.Cached < 0 || slices.ContainsFunc(e.Tokens, negative) || e.Final && i != len(events)-1 {
				t.Errorf("event %d of %d: %+v", i+1, len(events), e)
			}
		}
		if err == nil && (len(events) == 0 || !events[len(events)-1].Final) {
			t.Errorf("no error without a final event: %q", stream)
		}
	})
}

func FuzzParseCounters(f *testing.F) {
	f.Add(saved(f, "metrics-after.txt"))
	f.Fuzz(func(t *testing.T, text string) {
		c, err := parseCounters("s", text)
		if err == nil && min(c.Calls, c.Read, c.Cached, c.Written, c.Pushed, c.Lost, c.Drafts) < 0 {
			t.Errorf("a negative counter from %q: %+v", text, c)
		}
	})
}

func FuzzReadLog(f *testing.F) {
	f.Add(saved(f, "server-sep.log"))
	f.Add(backend)
	f.Fuzz(func(t *testing.T, log string) {
		s, _, err := ReadLog(strings.NewReader(log))
		if err == nil && (s.LargestStep < 0 || s.Streams < 0 || strings.ContainsAny(s.Backend, "/\\\n")) {
			t.Errorf("from %q: %+v", log, s)
		}
	})
}
