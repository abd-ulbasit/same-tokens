package gate

// The files of a folder against each other: one experiment, on one machine.

import (
	"slices"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func same(results []result, p *problems) {
	sameMachine(results, p)
	sameBuild(results, p)
	models(results, p)
}

// splitModel gives the model's entry in the list of files, and all the others:
// the program and its libraries. A file without exactly one gives a zero entry.
func splitModel(h record.Head) (model record.File, others []record.File) {
	name, found := modelName(h.Command), 0
	for _, f := range h.Files {
		if f.Name == name {
			model, found = f, found+1
		} else {
			others = append(others, f)
		}
	}
	if found != 1 {
		return record.File{}, others
	}
	return model, others
}

// sameMachine holds every file to the server files, processor and system of the
// first one.
func sameMachine(results []result, p *problems) {
	if len(results) == 0 {
		return
	}
	first := results[0]
	_, want := splitModel(first.head)
	for _, r := range results[1:] {
		if _, got := splitModel(r.head); !slices.Equal(got, want) {
			p.add("%s: the server's files are not those of %s: %s", r.path, first.path, differingFiles(got, want))
		}
		if r.head.Processor != first.head.Processor {
			p.add("%s: the processor is %q, in %s it is %q", r.path, r.head.Processor, first.path, first.head.Processor)
		}
		if r.head.System != first.head.System {
			p.add("%s: the system is %q, in %s it is %q", r.path, r.head.System, first.path, first.head.System)
		}
	}
}

// differingFiles names the entries that only one of the two lists has.
func differingFiles(got, want []record.File) string {
	var names []string
	for _, pair := range [][2][]record.File{{got, want}, {want, got}} {
		for _, f := range pair[0] {
			if !slices.Contains(pair[1], f) && !slices.Contains(names, f.Name) {
				names = append(names, f.Name)
			}
		}
	}
	if len(names) == 0 {
		return "the same entries, listed another way"
	}
	return "differing: " + strings.Join(names, ", ")
}

// build is what a server's log says it is. Not all of it is in the list of files.
type build struct{ version, info, backend string }

// sameBuild holds every server of every file to the first. The judge compares
// the servers within one file only.
func sameBuild(results []result, p *problems) {
	var want build
	var from string
	for _, r := range results {
		if len(r.head.Servers) == 0 {
			p.add("%s: no server is listed, so its build is not known", r.path)
		}
		for _, s := range r.head.Servers {
			got := build{s.Build, s.Info, s.Backend}
			if s.Build == "" {
				p.add("%s: a server's build is not recorded", r.path)
				break
			}
			if from == "" {
				want, from = got, r.path
			}
			if got != want {
				p.add("%s: a server says %+v, one of %s says %+v: not one build", r.path, got, from, want)
				break
			}
		}
	}
}

// models wants one model file for each format, and another one for the other.
func models(results []result, p *problems) {
	first := map[string]result{}
	for _, r := range results {
		model, _ := splitModel(r.head)
		if model.SHA256 == "" {
			p.add("%s: the list of files does not hold the model once", r.path)
			continue
		}
		for format, other := range first {
			sum, _ := splitModel(other.head)
			switch {
			case format == r.format && sum.SHA256 != model.SHA256:
				p.add("%s: the model's sha256 is not that in %s", r.path, other.path)
			case format != r.format && sum.SHA256 == model.SHA256:
				p.add("%s: the model has the sha256 of the other format's, in %s", r.path, other.path)
			}
		}
		if _, seen := first[r.format]; !seen {
			first[r.format] = r
		}
	}
}
