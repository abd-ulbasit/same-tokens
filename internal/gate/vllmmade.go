package gate

// What the design fixes for a table of vLLM, asked of the file. The judge holds
// the rows to their rules. It does not know which command, files and format the
// design asks for.

import (
	"slices"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// vllmMade holds one table's file to all that is fixed in advance.
func vllmMade(r result, t vllmTable, p *problems) {
	h := r.head
	// A file that names no server would be judged by the rules for llama.cpp.
	if h.Speaks != "vllm" {
		p.add("%s: the server speaks %q, want \"vllm\"", r.path, h.Speaks)
	}
	if want := t.command(); !slices.Equal(h.Command, want) {
		p.add("%s: the command is\n    %s\n  and must be\n    %s", r.path, strings.Join(h.Command, " "), strings.Join(want, " "))
	}
	vllmFiles(r, p)
	if h.System != vllmSystem {
		p.add("%s: the system is %q, want %q", r.path, h.System, vllmSystem)
	}
	if h.Processor == "" {
		p.add("%s: the processor is not recorded", r.path)
	}
	if h.Features == "" {
		p.add("%s: the processor's features are not recorded", r.path)
	}
	askedQuestions(r.path, h, firstAsked(r), llamaAsks, p)
	if !slices.Equal(r.record.Cuts, vllmCuts) {
		p.add("%s: the cuts are %v, want %v", r.path, r.record.Cuts, vllmCuts)
	}
	vllmServers(r, t, p)
}

// vllmFiles wants the pinned files once each with their sha256, and the program
// once. Libraries beside the program may be there. Another wheel or another
// model may not: it could be what ran.
func vllmFiles(r result, p *problems) {
	sums := map[string][]string{}
	for _, f := range r.head.Files {
		sums[f.Name] = append(sums[f.Name], f.SHA256)
		pinned := slices.ContainsFunc(vllmPinned, func(want record.File) bool { return want.Name == f.Name })
		if !pinned && (strings.HasSuffix(f.Name, ".whl") || strings.HasSuffix(f.Name, ".safetensors")) {
			p.add("%s: the file %q is listed, and is not one of the pinned", r.path, f.Name)
		}
	}
	for _, want := range append(slices.Clone(vllmPinned), record.File{Name: vllmProgram}) {
		switch got := sums[want.Name]; {
		case len(got) != 1:
			p.add("%s: the list of files holds %q %d times, want once", r.path, want.Name, len(got))
		// The program comes with the machine: no sum of it is pinned.
		case want.SHA256 != "" && got[0] != want.SHA256:
			p.add("%s: %s has sha256 %q, the pinned one is %s", r.path, want.Name, got[0], want.SHA256)
		}
	}
}

// vllmServers holds every server to the version, the settings and the memory.
func vllmServers(r result, t vllmTable, p *problems) {
	if len(r.head.Servers) == 0 {
		p.add("%s: no server is listed", r.path)
	}
	for _, s := range r.head.Servers {
		if s.Build != vllmBuild || s.Info != t.info() {
			p.add("%s: a server says it is %q with %q, want %q with %q", r.path, s.Build, s.Info, vllmBuild, t.info())
			break
		}
	}
	low := ""
	for _, run := range r.record.Runs {
		if run.Situation == record.LowMemory {
			low = run.Before.Start
		}
	}
	for i, s := range r.head.Servers {
		want := vllmMemory
		if s.Start == low {
			want = vllmLowMemory
		}
		if s.Memory != want {
			p.add("%s: server %d has memory %d, want %d", r.path, i+1, s.Memory, want)
		}
	}
}
