package gate

// Two files against each other: one experiment, on one machine.

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// Differs says what keeps two results files of one format from being about the
// same thing, such as a table and its speed file, or "" when nothing does.
func Differs(a, b record.Head) string {
	info := func(s record.Server) string { return s.Info }
	backend := func(s record.Server) string { return s.Backend }
	if what := differsInFolder(a, b); what != "" {
		return what
	}
	switch {
	case !slices.Equal(a.Files, b.Files):
		return "the model file"
	case !slices.Equal(a.Command, b.Command):
		return "the command"
	case a.QuestionsSHA256 != b.QuestionsSHA256 || a.Questions != b.Questions || a.Length != b.Length:
		return "the questions"
	case a.Processor != b.Processor:
		return "the processor"
	case !slices.Equal(said(a, info), said(b, info)):
		return "the system info line"
	case !slices.Equal(said(a, backend), said(b, backend)):
		return "the CPU library"
	}
	return ""
}

// differsInFolder is the part of Differs that holds across the two formats too.
// Their jobs on GitHub can get two processors, with their own info line and CPU
// library, so those are compared within a format only.
func differsInFolder(a, b record.Head) string {
	build := func(s record.Server) string { return s.Build }
	switch {
	case a.System != b.System:
		return "the system"
	case !slices.Equal(said(a, build), said(b, build)):
		return "the build line"
	case !slices.Equal(serverFiles(a), serverFiles(b)):
		return "the server file " + firstNotShared(serverFiles(a), serverFiles(b))
	}
	return ""
}

// said is every value that the servers of one file give, each once.
func said(h record.Head, value func(record.Server) string) []string {
	var all []string
	for _, s := range h.Servers {
		all = append(all, value(s))
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// modelName is what follows -m, or "" when nothing does.
func modelName(c []string) string {
	if i := slices.Index(c, "-m"); i >= 0 && i+1 < len(c) {
		return c[i+1]
	}
	return ""
}

// serverFiles are the program and its libraries: all files but the model.
func serverFiles(h record.Head) []record.File {
	model := modelName(h.Command)
	return slices.DeleteFunc(slices.Clone(h.Files), func(f record.File) bool { return f.Name == model })
}

func firstNotShared(a, b []record.File) string {
	for _, f := range slices.Concat(a, b) {
		if !slices.Contains(a, f) || !slices.Contains(b, f) {
			return f.Name
		}
	}
	return "list, which has the same entries another way"
}

// same holds each file to the first of its format, and the first of each format
// to the first file.
func same(results []result, p *problems) {
	firsts := map[string]result{}
	for _, r := range results {
		other, known := firsts[r.format]
		what := ""
		switch {
		case known:
			what = Differs(other.head, r.head)
		default: // the first file is so held to itself, and nothing differs
			other = results[0]
			what = differsInFolder(other.head, r.head)
		}
		if !known {
			firsts[r.format] = r
		}
		if what != "" {
			p.add("%s: not one experiment with %s: they differ in %s", r.path, other.path, what)
		}
	}
}
