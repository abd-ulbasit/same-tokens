package gate

// What is asked of each file of our engine, beside what the judge asks.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// engineMade holds one file to all that is fixed in advance.
func engineMade(f *engineResult, d engineFileDesign, folder engineFolder, p *problems) {
	h := f.head
	// A file that names no server is judged by the rules for llama.cpp, which
	// ask for no fingerprint: "nothing changed" would be true of anything.
	if h.Speaks != "engine" {
		p.add("%s: the server speaks %q, want \"engine\"", f.path, h.Speaks)
	}
	if want := slices.Concat(engineCommand, d.more); !slices.Equal(h.Command, want) {
		p.add("%s: the command is\n    %s\n  and must be\n    %s", f.path, strings.Join(h.Command, " "), strings.Join(want, " "))
	}
	program, model := engineFiles(f, p)
	if h.System != folder.system {
		p.add("%s: the system is %q, the folder %s wants %q", f.path, h.System, folder.name, folder.system)
	}
	if h.Processor == "" {
		p.add("%s: the processor is not recorded", f.path)
	}
	engineBuild(f, folder, program, p)
	engineModelRan(f, model, p)
	asks := engineAsks
	asks.length = d.length
	askedQuestions(f.path, h, engineAnswers(f, d), asks, p)
	// The price has no cuts, in the design as in its empty record.
	if !slices.Equal(f.record.Cuts, d.cuts) {
		p.add("%s: the cuts are %v, want %v", f.path, f.record.Cuts, d.cuts)
	}
	engineServers(f, d, p)
}

// engineFiles wants the program and the model once each, and gives their sha256.
func engineFiles(f *engineResult, p *problems) (programSum, modelSum string) {
	var program, model []string
	for _, file := range f.head.Files {
		switch file.Name {
		case "engine":
			program = append(program, file.SHA256)
		case "model.safetensors":
			model = append(model, file.SHA256)
		}
	}
	if len(program) != 1 {
		p.add("%s: the list of files holds \"engine\" %d times, want once", f.path, len(program))
	}
	switch {
	case len(model) != 1:
		p.add("%s: the list of files holds \"model.safetensors\" %d times, want once", f.path, len(model))
	case model[0] != engineModelSHA256:
		p.add("%s: the model has sha256 %q, the pinned one is %s", f.path, model[0], engineModelSHA256)
	}
	return strings.Join(program, ""), strings.Join(model, "")
}

// engineBuild wants the two words by which an engine says which program it is
// and what it was built for. The judge takes any word. The program is named by
// the first 16 digits of its sha256, as cmd/engine says it: without that, the
// list of files could be of another program than the one that answered.
func engineBuild(f *engineResult, folder engineFolder, sum string, p *problems) {
	system := "system=" + strings.ReplaceAll(folder.system, " ", "/")
	program := fmt.Sprintf("program=%.16s", sum)
	for _, s := range f.head.Servers {
		words := strings.Fields(s.Build)
		if len(words) != 2 || words[0] != program || words[1] != system {
			p.add("%s: a server's build is %q, which is not the file listed: want %s %s", f.path, s.Build, program, system)
			return
		}
	}
}

// engineModelRan wants each engine to have loaded the listed model, by the one
// word of its conditions.
func engineModelRan(f *engineResult, sum string, p *problems) {
	want := []string{fmt.Sprintf("model=%.16s", sum)}
	for _, s := range f.head.Servers {
		said := slices.DeleteFunc(strings.Fields(s.Info), func(word string) bool { return !strings.HasPrefix(word, "model=") })
		if !slices.Equal(said, want) {
			p.add("%s: a server's conditions say %q, which is not the file listed: want %q", f.path, said, want)
			return
		}
	}
}

// engineAnswers are those of "alone", or in the price of round 1.
func engineAnswers(f *engineResult, d engineFileDesign) []record.Answer {
	if d.price {
		if len(f.price.Rounds) == 0 {
			return nil
		}
		return f.price.Rounds[0].Run.Answers
	}
	return firstAsked(result{record: f.record})
}

// engineServers holds every engine to the memory of the design, and in the two
// tables to the path of the file. The judge sees that Broken and the word in the
// conditions agree, not which path a file should be of.
func engineServers(f *engineResult, d engineFileDesign, p *problems) {
	low := ""
	for _, run := range f.record.Runs {
		if run.Situation == record.LowMemory {
			low = run.Before.Start
		}
	}
	path := "safe"
	if d.broken != "" {
		path = "fast"
	}
	for i, s := range f.head.Servers {
		want := engineMemory
		if s.Start == low {
			want = engineLowMemory
		}
		if s.Memory != want {
			p.add("%s: server %d has memory %d, want %d", f.path, i+1, s.Memory, want)
		}
	}
	for _, s := range f.head.Servers {
		if !d.price && s.Broken != d.broken {
			p.add("%s: the engine says it breaks %q, a file of the %s path wants %q", f.path, s.Broken, path, d.broken)
			return
		}
	}
}

// oneProgram holds the files of a folder to one program. Their system is fixed
// by the folder. The two tables ran on one processor too; the price may come
// from a later job.
func oneProgram(files engineResults, p *problems) {
	build := func(s record.Server) string { return s.Build }
	var first *engineResult
	for _, d := range engineDesign {
		f := files[d.name]
		switch {
		case f == nil: // it is not there or could not be read, and that is said already
		case first == nil:
			first = f
		case !slices.Equal(f.head.Files, first.head.Files) || !slices.Equal(said(f.head, build), said(first.head, build)):
			p.add("%s: not one program with %s: the files or the build words differ", f.path, first.path)
		}
	}
	safe, fast := files["safe"], files["fast"]
	if safe != nil && fast != nil && safe.head.Processor != fast.head.Processor {
		p.add("%s: not on the processor of %s", fast.path, safe.path)
	}
}
