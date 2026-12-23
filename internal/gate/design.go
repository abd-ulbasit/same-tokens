package gate

// What the design fixes for every results file.

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

const (
	// questionsSHA256 is that of questions/48.json. A test compares the two.
	questionsSHA256 = "90a1473880e8244310b4f7798eaea0d298b786625a621e6344581637272e600a"
	questions       = 48
	length          = 128

	normalLimit = 512
	memory      = 4096
	lowMemory   = 768 // for the situation "too little memory"

	macSystem = "darwin arm64"
	program   = "llama-server"
)

// command is the design's command of the server as a results file has it: no
// folders, and what the tool fills in still in braces.
func command(model string) []string {
	return []string{program, "-lv", "4", "-m", model, "--device", "none", "-ngl", "0", "-t", "4",
		"-np", "8", "-kvu", "-ub", "{limit}", "--metrics", "--port", "{port}", "-c", "{memory}"}
}

// modelName is what follows -m, or "" when nothing does.
func modelName(c []string) string {
	if i := slices.Index(c, "-m"); i >= 0 && i+1 < len(c) {
		return c[i+1]
	}
	return ""
}

func madeAsDesigned(r result, cuts []int, p *problems) {
	madeWithCommand(r, p)
	h := r.head
	if h.QuestionsSHA256 != questionsSHA256 {
		p.add("%s: the sha256 of the questions is %q, that of questions/48.json is %s", r.path, h.QuestionsSHA256, questionsSHA256)
	}
	if h.Questions != questions || h.Length != length {
		p.add("%s: %d questions and %d tokens per answer, want %d and %d", r.path, h.Questions, h.Length, questions, length)
	}
	switch r.kind {
	case speed:
		speedSettings(r, p)
	default:
		if !slices.Equal(r.record.Cuts, cuts) {
			p.add("%s: the cuts are %v, want %v", r.path, r.record.Cuts, cuts)
		}
		recordSettings(r, p)
	}
}

// madeWithCommand also holds the model to the name of the format, so that the
// files of one format cannot pass for those of the other.
func madeWithCommand(r result, p *problems) {
	model := modelName(r.head.Command)
	if want := command(model); !slices.Equal(r.head.Command, want) {
		p.add("%s: the command is\n    %s\n  and must be\n    %s", r.path,
			strings.Join(r.head.Command, " "), strings.Join(want, " "))
	}
	// The larger model has no fixed name.
	if folderName(filepath.Dir(r.path)) != "larger" && model != r.format+".gguf" {
		p.add("%s: the model file is %q, want %s.gguf", r.path, model, r.format)
	}
	if !slices.ContainsFunc(r.head.Files, func(f record.File) bool { return f.Name == program }) {
		p.add("%s: the list of files does not hold %s", r.path, program)
	}
}

// recordSettings holds every server to the limit of the table and to the memory
// of the design. The log must show the same largest step: the judge would take a
// server that lowered it for one with another setting, not for a mistake.
func recordSettings(r result, p *problems) {
	limit := normalLimit
	if r.kind == one {
		limit = 1
	}
	low := ""
	for _, run := range r.record.Runs {
		if run.Situation == record.LowMemory {
			low = run.Before.Start
		}
	}
	for i, s := range r.head.Servers {
		if s.Limit != limit || s.LargestStep != limit {
			p.add("%s: server %d has limit %d and largest step %d, want %d for both", r.path, i+1, s.Limit, s.LargestStep, limit)
		}
		want := memory
		if s.Start == low {
			want = lowMemory
		}
		if s.Memory != want {
			p.add("%s: server %d has memory %d, want %d", r.path, i+1, s.Memory, want)
		}
	}
}

// speedSettings: the judge holds the rounds to their order and to one normal
// limit, but any limit above 1 would do for it.
func speedSettings(r result, p *problems) {
	if len(r.speed.Rounds) > 0 && r.speed.Rounds[0].Limit != normalLimit {
		p.add("%s: the normal limit is %d, want %d", r.path, r.speed.Rounds[0].Limit, normalLimit)
	}
	for i, s := range r.head.Servers {
		if s.Limit != normalLimit && s.Limit != 1 || s.Memory != memory {
			p.add("%s: server %d has limit %d and memory %d, want limit %d or 1 and memory %d",
				r.path, i+1, s.Limit, s.Memory, normalLimit, memory)
		}
	}
}
