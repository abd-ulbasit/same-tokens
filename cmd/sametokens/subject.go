package main

// Whether two results files are about the same thing. internal/gate asks the
// same before it puts a price under a table.

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// otherSubject names what two heads do not share, or "".
func otherSubject(a, b record.Head) string {
	switch {
	case !slices.Equal(builds(a), builds(b)):
		return "build"
	case !slices.Equal(a.Files, b.Files):
		return "model or server file"
	case a.QuestionsSHA256 != b.QuestionsSHA256 || a.Questions != b.Questions || a.Length != b.Length:
		return "question set"
	case !slices.Equal(a.Command, b.Command):
		return "command"
	case a.Processor != b.Processor || a.System != b.System:
		return "processor or system"
	}
	return ""
}

// builds are the builds that the servers of one file say they are.
func builds(h record.Head) []string {
	all := make([]string, len(h.Servers))
	for i, s := range h.Servers {
		all[i] = s.Build
	}
	slices.Sort(all)
	return slices.Compact(all)
}
