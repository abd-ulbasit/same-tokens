package main

import (
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func TestOtherSubject(t *testing.T) {
	head := func() record.Head {
		return record.Head{
			System: "s", Processor: "p", Command: []string{"server"}, Files: []record.File{{Name: "m", SHA256: "1"}},
			QuestionsSHA256: "q", Questions: 6, Length: 32, Servers: []record.Server{{Build: "b"}, {Build: "b"}},
		}
	}
	for name, c := range map[string]struct {
		change func(*record.Head)
		want   string
	}{
		"the same":           {func(h *record.Head) { h.Servers = h.Servers[:1] }, ""},
		"build":              {func(h *record.Head) { h.Servers[1].Build = "c" }, "build"},
		"model":              {func(h *record.Head) { h.Files[0].SHA256 = "2" }, "model or server file"},
		"questions":          {func(h *record.Head) { h.QuestionsSHA256 = "r" }, "question set"},
		"how many questions": {func(h *record.Head) { h.Questions = 5 }, "question set"},
		"length":             {func(h *record.Head) { h.Length = 16 }, "question set"},
		"command":            {func(h *record.Head) { h.Command = []string{"other"} }, "command"},
		"processor":          {func(h *record.Head) { h.Processor = "o" }, "processor or system"},
		"system":             {func(h *record.Head) { h.System = "o" }, "processor or system"},
	} {
		other := head()
		c.change(&other)
		if got := otherSubject(head(), other); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
