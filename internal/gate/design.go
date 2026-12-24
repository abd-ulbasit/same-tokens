package gate

// What the design fixes for every results file.

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

const (
	// Both are worked out from questions/48.json by a test: the sum of the
	// file, and that of the questions as they are sent, in their order.
	questionsSHA256 = "3b6b835e88d97eaaaed643534f3b2eb4666ecd68f4782d9acc28e9b978b6d79d"
	sentSHA256      = "443357626598a2e34f993aad379c623a47552d0595f748bdc4b3f6a4ea6e6867"

	// The model files, as scripts/get-llama.sh pins them.
	q8SHA256  = "d10e0fc0c7a6a36f6014b27b31a254d84ca2bfc5ce47d1714f55c939c6ef1809"
	f16SHA256 = "cc9da17fe7f77d4a5dcab73ac30e07cf2ee5cfa26da83fac1edcd2db4470e2bd"

	questions = 48
	length    = 128

	normalLimit = 512
	memory      = 4096
	lowMemory   = 768 // for the situation "too little memory"

	buildPrefix = "build 13647 ("
	program     = "llama-server"
)

var (
	modelSums = map[string]string{"q8_0": q8SHA256, "f16": f16SHA256}
	// The larger model's folder may come from either.
	systems = map[string]string{"mac": "darwin arm64", "runner": "linux amd64"}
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

// madeAsDesigned holds one file of a folder to all that is fixed in advance.
func madeAsDesigned(r result, folder string, cuts []int, p *problems) {
	madeWith(r, folder, p)
	madeOn(r, folder, p)
	askedQuestions(r, p)
	if r.kind == speed {
		speedSettings(r, p)
		return
	}
	if !slices.Equal(r.record.Cuts, cuts) {
		p.add("%s: the cuts are %v, want %v", r.path, r.record.Cuts, cuts)
	}
	recordSettings(r, p)
}

// madeWith is the command and the files. Only the larger model may have a name
// of its own, and it must be neither of the small ones.
func madeWith(r result, folder string, p *problems) {
	model, sum := r.format+".gguf", modelSums[r.format]
	if folder == "larger" {
		model, sum = modelName(r.head.Command), ""
	}
	if want := command(model); !slices.Equal(r.head.Command, want) {
		p.add("%s: the command is\n    %s\n  and must be\n    %s", r.path,
			strings.Join(r.head.Command, " "), strings.Join(want, " "))
	}
	var sums []string
	programs := 0
	for _, f := range r.head.Files {
		if f.Name == model {
			sums = append(sums, f.SHA256)
		}
		if f.Name == program {
			programs++
		}
	}
	switch {
	case len(sums) != 1:
		p.add("%s: the list of files holds the model %q %d times, want once", r.path, model, len(sums))
	case sum != "" && sums[0] != sum:
		p.add("%s: the model has sha256 %q, scripts/get-llama.sh makes %s", r.path, sums[0], sum)
	case sum == "" && (sums[0] == "" || sums[0] == q8SHA256 || sums[0] == f16SHA256):
		p.add("%s: the larger model has sha256 %q, which is empty or that of a small model", r.path, sums[0])
	}
	if programs == 0 {
		p.add("%s: the list of files does not hold %s", r.path, program)
	}
}

// madeOn is the system, the processor and what each server's log said it is.
func madeOn(r result, folder string, p *problems) {
	h := r.head
	if want, fixed := systems[folder]; fixed && h.System != want {
		p.add("%s: the system is %q, the folder %s wants %q", r.path, h.System, folder, want)
	}
	if h.Processor == "" {
		p.add("%s: the processor is not recorded", r.path)
	}
	if len(h.Servers) == 0 {
		p.add("%s: no server is listed, so its build is not known", r.path)
	}
	// One line for each file is enough: the servers of one run are alike.
	for _, s := range h.Servers {
		switch {
		case !strings.HasPrefix(s.Build, buildPrefix):
			p.add("%s: a server's build is %q, want one that begins %q", r.path, s.Build, buildPrefix)
		case s.Info == "":
			p.add("%s: a server's system info is not recorded", r.path)
		// llama.cpp names the library it loaded on Linux only.
		case s.Backend == "" && strings.HasPrefix(h.System, "linux"):
			p.add("%s: a server's CPU library is not recorded", r.path)
		default:
			continue
		}
		return
	}
}

// askedQuestions holds the file to the questions of questions/48.json.
func askedQuestions(r result, p *problems) {
	h := r.head
	if h.QuestionsSHA256 != questionsSHA256 {
		p.add("%s: the sha256 of the questions is %q, that of questions/48.json is %s", r.path, h.QuestionsSHA256, questionsSHA256)
	}
	if h.Questions != questions || h.Length != length {
		p.add("%s: %d questions and %d tokens per answer, want %d and %d", r.path, h.Questions, h.Length, questions, length)
	}
	if got := sentSum(firstAsked(r)); got != sentSHA256 {
		p.add("%s: the tokens sent are not the questions of questions/48.json", r.path)
	}
}

// firstAsked gives the answers that every other run is held to by the judge:
// those of "alone", or in a speed file of round 1.
func firstAsked(r result) []record.Answer {
	if r.kind == speed {
		if len(r.speed.Rounds) == 0 {
			return nil
		}
		return r.speed.Rounds[0].Run.Answers
	}
	for _, run := range r.record.Runs {
		if run.Situation == record.Alone {
			return run.Answers
		}
	}
	return nil
}

func sentSum(answers []record.Answer) string {
	sorted := slices.SortedStableFunc(slices.Values(answers), func(a, b record.Answer) int { return a.Question - b.Question })
	sum := sha256.New()
	for _, a := range sorted {
		fmt.Fprintln(sum, a.Question, a.Sent)
	}
	return fmt.Sprintf("%x", sum.Sum(nil))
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
