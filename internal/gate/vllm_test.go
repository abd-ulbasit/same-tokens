package gate

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func TestVLLMPins(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("../../reference/tokens.json")
	if err != nil || !strings.Contains(string(text), `"commit": "`+vllmModelFolder+`"`) || vllmModelFolder != vllmSnapshot {
		t.Errorf("reference/tokens.json is not of the model's commit %s: %v", vllmModelFolder, err)
	}
	got := slices.Clone(vllmPinned)
	want := slices.DeleteFunc(vllmFilesListed(), func(f record.File) bool { return f.Name == "python" })
	byName := func(a, b record.File) int { return strings.Compare(a.Name, b.Name) }
	slices.SortFunc(got, byName)
	slices.SortFunc(want, byName)
	if !slices.Equal(got, want) {
		t.Errorf("the pinned files are\n%v\nwant\n%v", got, want)
	}
	if vllmMemory != 128 || vllmLowMemory != 29 {
		t.Errorf("the memory is %d and %d", vllmMemory, vllmLowMemory)
	}
}

// Point 4: it asks for no number and prints each.
func TestVLLMHonest(t *testing.T) {
	t.Parallel()
	for name, changed := range map[string]int{"float32": 1, "auto": 0} {
		var p problems
		r := honestVLLM(name)
		vllmMade(*r, vllmTableNamed(name), &p)
		notes := vllmRows(*r, &p)
		problemsAre(t, join(p), nil)
		first := fmt.Sprintf("vllm/%s.json: processor of %s: the row %q: 0 of 48", name, name, record.AloneAgain)
		together := fmt.Sprintf("vllm/%s.json: processor of %s: the row %q, run 1: %d of 48", name, name, record.Together, changed)
		killed := fmt.Sprintf("vllm/%s.json: processor of %s: the row %q, cut 96: 0 of 48", name, name, record.Killed)
		if len(notes) != 10 || notes[0] != first || notes[1] != together || notes[9] != killed {
			t.Errorf("notes: %q", notes)
		}
	}
}

// vllmCase spoils one table, float32 or auto, and names the problem it must give.
type vllmCase struct {
	name  string
	spoil func(r *result)
	want  string // behind the path, "" when it must pass
}

// spoiled runs each case on both tables. Only problems that hold the words are
// looked at: a plant often trips the judge too.
func spoiled(t *testing.T, judged bool, words string, cases []vllmCase) {
	t.Helper()
	for _, c := range cases {
		for _, name := range []string{"float32", "auto"} {
			t.Run(c.name+", "+name, func(t *testing.T) {
				t.Parallel()
				r := honestVLLM(name)
				c.spoil(r)
				r.record.Head = r.head
				var p, held problems
				vllmMade(*r, vllmTableNamed(name), &p)
				if judged {
					vllmRows(*r, &p)
				}
				for _, one := range p {
					if strings.Contains(one.Error(), words) {
						held = append(held, one)
					}
				}
				var want []string
				if c.want != "" {
					want = []string{r.path + ": " + c.want}
				}
				problemsAre(t, join(held), want)
			})
		}
	}
}

// Point 2: the command and the files.
func TestVLLMCommandAndFiles(t *testing.T) {
	t.Parallel()
	command := func(old, new string) func(*result) {
		return func(r *result) {
			r.head.Command = strings.Fields(strings.Replace(strings.Join(r.head.Command, " "), old, new, 1))
		}
	}
	spoiled(t, false, "the command is", []vllmCase{
		{"one block size", command("--block-size 32", "--block-size 16"), "the command is"},
		{"a flag less", command("--no-async-scheduling ", ""), "the command is"},
		{"a flag more", command("--seed 0", "--seed 0 --x"), "the command is"},
		{"another folder", command(vllmSnapshot, "model"), "the command is"},
	})
	// The first and the last of the list, and one more of each.
	for i, listed := range vllmFilesListed() {
		if listed.Name == "python" {
			continue
		}
		spoiled(t, false, listed.Name, []vllmCase{
			{listed.Name + " changed", func(r *result) { r.head.Files[i].SHA256 = strings.Repeat("0", 64) },
				fmt.Sprintf("%s has sha256", listed.Name)},
			{listed.Name + " missing", func(r *result) { r.head.Files = slices.Delete(r.head.Files, i, i+1) },
				fmt.Sprintf("the list of files holds %q 0 times", listed.Name)},
			{listed.Name + " twice", func(r *result) { r.head.Files = append(r.head.Files, listed) },
				fmt.Sprintf("the list of files holds %q 2 times", listed.Name)},
		})
	}
	spoiled(t, false, `"python"`, []vllmCase{
		{"no program", func(r *result) { r.head.Files = slices.Delete(r.head.Files, 1, 2) }, `the list of files holds "python" 0 times`},
		{"two programs", func(r *result) { r.head.Files = append(r.head.Files, r.head.Files[1]) }, `the list of files holds "python" 2 times`},
	})
	more := func(name string) func(*result) {
		return func(r *result) { r.head.Files = append(r.head.Files, record.File{Name: name, SHA256: "0"}) }
	}
	spoiled(t, false, "not one of the pinned", []vllmCase{
		{"another wheel", more("vllm-0.37.0.whl"), `the file "vllm-0.37.0.whl" is listed, and is not one of the pinned`},
		{"another model", more("other.safetensors"), `the file "other.safetensors" is listed`},
		{"a library beside the program", more("libpython3.12.so.1.0"), ""},
	})
}

// Point 2, the rest: questions, lengths, cuts and memory.
func TestVLLMSettings(t *testing.T) {
	t.Parallel()
	memory := func(server, to int) func(*result) {
		return func(r *result) { r.head.Servers[server].Memory = to }
	}
	last := 0
	for i := range honestVLLM("auto").head.Servers {
		last = i
	}
	spoiled(t, false, "has memory", []vllmCase{
		{"127", memory(0, 127), "server 1 has memory 127, want 128"},
		{"129", memory(last, 129), fmt.Sprintf("server %d has memory 129, want 128", last+1)},
		{"28", memory(iLow, 28), "server 5 has memory 28, want 29"},
		{"30", memory(iLow, 30), "server 5 has memory 30, want 29"},
		{"no run with little memory", func(r *result) { r.record.Runs = slices.Delete(r.record.Runs, iLow, iLow+1) },
			"server 5 has memory 29, want 128"},
	})
	spoiled(t, false, "the cuts", []vllmCase{
		{"one less", func(r *result) { r.record.Cuts = []int{32, 64} }, "the cuts are [32 64], want [32 64 96]"},
		{"another", func(r *result) { r.record.Cuts = []int{32, 64, 97} }, "the cuts are [32 64 97]"},
	})
	spoiled(t, false, "tokens per answer, want", []vllmCase{
		{"127", func(r *result) { r.head.Length = 127 }, "48 questions and 127 tokens per answer, want 48 and 128"},
		{"129", func(r *result) { r.head.Length = 129 }, "48 questions and 129"},
		{"47 questions", func(r *result) { r.head.Questions = 47 }, "47 questions"},
	})
	spoiled(t, false, "questions/48.json", []vllmCase{
		{"the sum", func(r *result) { r.head.QuestionsSHA256 = apartSum }, "the sha256 of the questions is"},
		{"what was sent", func(r *result) { r.record.Runs[iAlone].Answers[47].Sent = []int{1} }, "the tokens sent are not the questions"},
	})
}

// Point 3: who ran it, and in which format.
func TestVLLMMachine(t *testing.T) {
	t.Parallel()
	server := func(at int, plant func(s *record.Server)) func(*result) {
		return func(r *result) { plant(&r.head.Servers[at]) }
	}
	spoiled(t, false, "the server speaks", []vllmCase{
		{"as llama.cpp", func(r *result) { r.head.Speaks = "" }, `the server speaks "", want "vllm"`},
	})
	spoiled(t, false, "the system", []vllmCase{
		{"a Mac", func(r *result) { r.head.System = "darwin arm64" }, `the system is "darwin arm64", want "linux amd64"`},
	})
	spoiled(t, false, "processor", []vllmCase{
		{"no processor", func(r *result) { r.head.Processor = "" }, "the processor is not recorded"},
		{"no features", func(r *result) { r.head.Features = "" }, "the processor's features are not recorded"},
		{"another processor", func(r *result) { r.head.Processor = "another" }, ""},
	})
	spoiled(t, false, "a server says", []vllmCase{
		{"no server says its build", server(0, func(s *record.Server) { s.Build = "" }), "a server says it is"},
		{"another version", server(0, func(s *record.Server) { s.Build = "vLLM v0.36.1" }), "a server says it is"},
		{"the other format", func(r *result) {
			for i := range r.head.Servers {
				s := &r.head.Servers[i]
				other := strings.NewReplacer("torch.float32", "torch.bfloat16", "torch.bfloat16", "torch.float32")
				s.Info = other.Replace(s.Info)
			}
		}, "a server says it is"},
		{"a later server longer", server(3, func(s *record.Server) { s.Info = strings.Replace(s.Info, "256", "257", 1) }), "a server says it is"},
		{"a word less", server(1, func(s *record.Server) { s.Info = strings.Replace(s.Info, "seed=0 ", "", 1) }), "a server says it is"},
	})
	spoiled(t, false, "no server", []vllmCase{
		{"none listed", func(r *result) { r.head.Servers = nil }, "no server is listed"},
	})
}

// Every message with two values is held to its whole text, typed out here, so
// that the two cannot change places.
func TestVLLMWholeText(t *testing.T) {
	t.Parallel()
	const designed = "python -m vllm.entrypoints.cli.main serve 93efa2f097d58c2a74874c7e644dbc9b0cee75a2" +
		" --host 127.0.0.1 --port {port} --served-model-name m --dtype float32 --seed 0" +
		" --no-enable-prefix-caching --enable-logging-iteration-details --max-num-batched-tokens 2048" +
		" --no-async-scheduling --block-size 32 --max-model-len 256 --num-gpu-blocks-override {memory}"
	r := honestVLLM("float32")
	r.head.Command = append(r.head.Command, "--x")
	r.head.Files[0].SHA256 = "0123"
	r.head.Servers[0].Build, r.head.Servers[0].Info = "vLLM v0.36.1", "seed=1"
	var p problems
	vllmMade(*r, vllmTableNamed("float32"), &p)

	refused := honestVLLM("auto")
	refused.record.Kills[len(refused.record.Kills)-1].PortClosed = false
	vllmRows(*refused, &p)

	want := []string{
		"vllm/float32.json: the command is\n    " + designed + " --x\n  and must be\n    " + designed,
		`vllm/float32.json: model.safetensors has sha256 "0123", the pinned one is ` +
			"80521b40281d6ce74e35c9282c22539e75aa0ac8578892b2a59955ef78d55da1",
		`vllm/float32.json: a server says it is "vLLM v0.36.1" with "seed=1", want "vLLM v0.36.0" with ` +
			`"dtype=torch.float32 max_seq_len=256 seed=0 enable_prefix_caching=False speculative_config=None` +
			` max_num_batched_tokens=2048 async_scheduling=False"`,
		`vllm/auto.json: the row "killed", cut 96 is refused (still-answers): ` +
			"question 48: the port was not seen to close after the kill: something may still be serving there",
	}
	if got := errors.Join(p...).Error(); got != strings.Join(want, "\n") {
		t.Errorf("the problems are\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

// The two tables exchanged: each is then held to the other's command and format.
func TestVLLMExchanged(t *testing.T) {
	t.Parallel()
	for name, other := range map[string]string{"float32": "auto", "auto": "float32"} {
		var p problems
		r := honestVLLM(other)
		r.path = "vllm/" + name + ".json"
		vllmMade(*r, vllmTableNamed(name), &p)
		problemsAre(t, join(p), []string{r.path + ": the command is", r.path + ": a server says it is"})
	}
}

// A refused row, whichever, is caught.
func TestVLLMRefused(t *testing.T) {
	t.Parallel()
	refused := func(row string) string { return "the row " + row + " is refused" }
	spoiled(t, true, "is refused", []vllmCase{
		{"first run of together", func(r *result) { r.record.Runs[iFirst].Problem = "stopped" }, refused(`"together", run 1`)},
		{"little memory, nobody pushed out", func(r *result) { r.record.Runs[iLow].After.Pushed = r.record.Runs[iLow].Before.Pushed },
			refused(`"too little memory"`)},
		{"the last kill", func(r *result) { r.record.Kills[len(r.record.Kills)-1].PortClosed = false }, refused(`"killed", cut 96`)},
	})
}
