package gate

import (
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// What the gate holds as fixed, worked out again from the files that fix it.
func TestPins(t *testing.T) {
	data, err := os.ReadFile("../../questions/48.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != questionsSHA256 {
		t.Errorf("questions/48.json has sha256 %s, the gate expects %s", got, questionsSHA256)
	}
	var asked []record.Answer
	for q, tokens := range realQuestions() {
		asked = append(asked, record.Answer{Question: q + 1, Sent: tokens})
	}
	slices.Reverse(asked) // the order in a file does not matter
	if got := sentSum(asked); len(asked) != 48 || got != sentSHA256 {
		t.Errorf("the %d questions as sent have sum %s, the gate expects %s", len(asked), got, sentSHA256)
	}
	script, err := os.ReadFile("../../scripts/get-llama.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"Q8_SUM=" + q8SHA256, "F16_SUM=" + f16SHA256, "LARGE_SUM=" + largeSHA256, "TAG=b13647"} {
		if !strings.Contains(string(script), "\n"+line+"\n") {
			t.Errorf("scripts/get-llama.sh has no line %s", line)
		}
	}
}

// perFile is what is said of each file on its own, without the judge: its
// refusals would hide whether a rule of the gate works.
func perFile(s *set) error {
	var p problems
	for _, r := range s.results() {
		madeAsDesigned(r, s.name, layouts[s.name].cuts, &p)
	}
	return join(p)
}

type planted struct {
	name, folder string
	plant        func(*set)
	want         []string
}

func run(t *testing.T, check func(*set) error, cases []planted) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := honest(c.folder)
			c.plant(s)
			problemsAre(t, check(s), c.want)
		})
	}
}

// all is one line for each file of a mac folder.
func all(text string) []string {
	var lines []string
	for _, s := range full.stems() {
		lines = append(lines, "mac/"+s.name+".json: "+text)
	}
	return lines
}

const (
	q8   = "mac/q8_0-normal.json: "
	f16  = "mac/f16-one.json: "
	fsp  = "mac/f16-speed.json: "
	larg = "larger/q8_0-normal.json: "
)

func commandProblem(file, got, model string) string {
	return file + "the command is\n    " + got + "\n  and must be\n    " + strings.Replace(strings.Join(designCommand("MODEL"), " "), "MODEL", model, 1)
}

func TestHonestFiles(t *testing.T) {
	for _, folder := range []string{"mac", "runner", "larger"} {
		var p problems
		decide(honest(folder).results(), folder, layouts[folder].cuts, &p)
		problemsAre(t, join(p), nil)
	}
}

// One plant for each thing decide asks, so that none of them can be left out.
func TestDecide(t *testing.T) {
	decided := func(s *set) error {
		var p problems
		decide(s.results(), s.name, layouts[s.name].cuts, &p)
		return join(p)
	}
	run(t, decided, []planted{
		{"the design", "larger", heads("", func(h *record.Head) { h.Processor = "" }),
			[]string{larg + "the processor is not recorded"}},
		{"the judge", "larger", inRecord("q8_0-normal", func(r *record.Record) { r.Runs[iLow].After.Pushed = r.Runs[iLow].Before.Pushed }),
			[]string{larg + `the row "too little memory"`}},
		{"one experiment", "mac", inRecord("q8_0-one", func(r *record.Record) { r.Files[1].SHA256 = "0000" }),
			[]string{"mac/q8_0-one.json: not one experiment with mac/q8_0-normal.json"}},
	})
}

func dropKVU(h *record.Head) {
	h.Command = slices.DeleteFunc(slices.Clone(h.Command), func(a string) bool { return a == "-kvu" })
}

func TestCommandAndFiles(t *testing.T) {
	dropped := strings.Replace(strings.Join(designCommand("f16.gguf"), " "), " -kvu", "", 1)
	added := strings.Join(designCommand("f16.gguf"), " ") + " -fa"
	other := strings.Join(designCommand("q8_0.gguf"), " ")
	run(t, perFile, []planted{
		{"a flag dropped", "mac", inRecord("f16-one", func(r *record.Record) { dropKVU(&r.Head) }),
			[]string{commandProblem(f16, dropped, "f16.gguf")}},
		{"a flag added", "mac", inSpeed("f16-speed", func(s *record.Speed) { s.Command = append(slices.Clone(s.Command), "-fa") }),
			[]string{commandProblem(fsp, added, "f16.gguf")}},
		{"the other model named", "mac", inRecord("f16-one", func(r *record.Record) { r.Command = designCommand("q8_0.gguf") }),
			[]string{commandProblem(f16, other, "f16.gguf")}},
		{"no -m in the larger", "larger", inRecord("q8_0-normal", func(r *record.Record) { r.Command = []string{"llama-server"} }),
			[]string{commandProblem(larg, "llama-server", "large.gguf")}},
		{"-m last in the larger", "larger", inRecord("q8_0-normal", func(r *record.Record) { r.Command = []string{"-m"} }),
			[]string{commandProblem(larg, "-m", "large.gguf")}},
		{"another name for the larger", "larger", inRecord("q8_0-normal", func(r *record.Record) { r.Command, r.Files[3].Name = designCommand("q8_0.gguf"), "q8_0.gguf" }),
			[]string{commandProblem(larg, other, "large.gguf"), larg + `the list of files holds the model "large.gguf" 0 times, want once`}},
		{"another model", "mac", heads("q8_0", func(h *record.Head) { h.Files[3].SHA256 = "1234" }),
			[]string{q8 + `the model has sha256 "1234", scripts/get-llama.sh makes ` + q8Sum,
				`mac/q8_0-one.json: the model has sha256 "1234"`, `mac/q8_0-speed.json: the model has sha256 "1234"`}},
		{"a small model as the larger", "larger", heads("q8_0", func(h *record.Head) { h.Files[3].SHA256 = q8Sum }),
			[]string{larg + `the model has sha256 "` + q8Sum + `", scripts/get-llama.sh makes ` + largeSum}},
		{"one digit of the larger's sum", "larger", heads("q8_0", func(h *record.Head) { h.Files[3].SHA256 = "a" + largeSum[1:] }),
			[]string{larg + "the model has sha256"}},
		{"the larger without a sum", "larger", heads("q8_0", func(h *record.Head) { h.Files[3].SHA256 = "" }),
			[]string{larg + `the model has sha256 ""`}},
		{"model not listed", "mac", inRecord("f16-one", func(r *record.Record) { r.Files = r.Files[:3] }),
			[]string{f16 + `the list of files holds the model "f16.gguf" 0 times, want once`}},
		{"model listed twice", "mac", inRecord("f16-one", func(r *record.Record) { r.Files = append(r.Files, r.Files[3]) }),
			[]string{f16 + `the list of files holds the model "f16.gguf" 2 times`}},
		{"no program", "mac", heads("", func(h *record.Head) { h.Files = slices.Delete(h.Files, 2, 3) }),
			all("the list of files does not hold llama-server")},
	})
}

func TestMachine(t *testing.T) {
	var copied []string
	for _, line := range all(`the system is "darwin arm64", the folder runner wants "linux amd64"`) {
		copied = append(copied, "runner/"+strings.TrimPrefix(line, "mac/"))
	}
	run(t, perFile, []planted{
		{"a copy of mac as runner", "mac", func(s *set) { s.name = "runner" }, copied},
		{"linux in mac", "mac", inRecord("f16-one", func(r *record.Record) { r.System = "linux amd64" }),
			[]string{f16 + `the system is "linux amd64", the folder mac wants "darwin arm64"`, f16 + "a server's CPU library"}},
		{"another Linux as runner", "runner", inRecord("f16-one", func(r *record.Record) { r.System = "linux arm64" }),
			[]string{`runner/f16-one.json: the system is "linux arm64", the folder runner wants "linux amd64"`}},
		{"no processor", "mac", heads("", func(h *record.Head) { h.Processor = "" }), all("the processor is not recorded")},
		{"no info line", "mac", servers("", func(s *record.Server) { s.Info = "" }), all("a server's system info is not recorded")},
		{"no CPU library on Linux", "runner", servers("f16-one", func(s *record.Server) { s.Backend = "" }),
			[]string{"runner/f16-one.json: a server's CPU library is not recorded"}},
		{"another build", "mac", servers("f16-one", func(s *record.Server) { s.Build = "build 13648 (x)" }),
			[]string{f16 + `a server's build is "build 13648 (x)", want one that begins "build 13647 ("`}},
		{"one server among many", "mac", inRecord("f16-one", func(r *record.Record) { r.Servers[len(r.Servers)-1].Info = "" }),
			[]string{f16 + "a server's system info is not recorded"}},
		{"no server", "mac", inRecord("f16-one", func(r *record.Record) { r.Servers = nil }),
			[]string{f16 + "no server is listed, so its build is not known"}},
		{"the larger on Linux", "larger", func(s *set) {
			s.records["q8_0-normal"] = honestRecord("runner", "q8_0", 512, []int{64})
			h := &s.records["q8_0-normal"].Head
			h.Command, h.Files[3] = designCommand("large.gguf"), record.File{Name: "large.gguf", SHA256: largeSum}
		}, nil},
	})
}

func TestAsked(t *testing.T) {
	other := f16 + "the tokens sent are not the questions of questions/48.json"
	run(t, perFile, []planted{
		{"questions sum", "mac", heads("", func(h *record.Head) { h.QuestionsSHA256 = "00" }),
			all(`the sha256 of the questions is "00", that of questions/48.json is ` + designSum)},
		{"47 questions", "mac", inRecord("f16-one", func(r *record.Record) { r.Questions = 47 }),
			[]string{f16 + "47 questions and 128 tokens per answer, want 48 and 128"}},
		{"a shorter length", "mac", inRecord("f16-one", func(r *record.Record) { r.Length = 127 }),
			[]string{f16 + "48 questions and 127 tokens per answer"}},
		{"another token sent", "mac", inRecord("f16-one", func(r *record.Record) {
			r.Runs[iAlone].Answers[0].Sent = []int{999}
		}), []string{other}},
		{"another token in round 1", "mac", inSpeed("f16-speed", func(s *record.Speed) {
			s.Rounds[0].Run.Answers[0].Sent = []int{999}
		}), []string{fsp + "the tokens sent are not the questions"}},
		{"alone is not the run at the head", "mac", inRecord("f16-one", func(r *record.Record) {
			r.Runs[iAlone], r.Runs[iLow] = r.Runs[iLow], r.Runs[iAlone]
		}), nil},
		{"no alone", "mac", inRecord("f16-one", func(r *record.Record) { r.Runs = r.Runs[1:] }), []string{other}},
		{"no rounds", "mac", inSpeed("f16-speed", func(s *record.Speed) { s.Rounds = nil }),
			[]string{fsp + "the tokens sent are not the questions"}},
	})
}

func TestSettings(t *testing.T) {
	// A server that no run used: the judge says nothing about it.
	spare := func(plant func(*record.Server)) func(*set) {
		return inRecord("f16-one", func(r *record.Record) {
			server := r.Servers[0]
			server.Start = "spare"
			plant(&server)
			r.Servers = append(r.Servers, server)
		})
	}
	// 5 runs, 3 finished runs and 144 kills of two servers come before it.
	const last = f16 + "server 297 "
	run(t, perFile, []planted{
		{"cuts", "mac", inRecord("f16-one", func(r *record.Record) { r.Cuts = []int{32, 64} }),
			[]string{f16 + "the cuts are [32 64], want [32 64 96]"}},
		{"cuts of the larger", "larger", inRecord("q8_0-normal", func(r *record.Record) { r.Cuts = []int{32} }),
			[]string{larg + "the cuts are [32], want [64]"}},
		{"a limit", "mac", spare(func(s *record.Server) { s.Limit = 2 }),
			[]string{last + "has limit 2 and largest step 1, want 1 for both"}},
		{"a largest step", "mac", spare(func(s *record.Server) { s.LargestStep = 2 }),
			[]string{last + "has limit 1 and largest step 2, want 1 for both"}},
		{"memory", "mac", spare(func(s *record.Server) { s.Memory = 768 }), []string{last + "has memory 768, want 4096"}},
		{"low memory", "mac", inRecord("f16-one", func(r *record.Record) { r.Servers[4].Memory = 900 }),
			[]string{f16 + "server 5 has memory 900, want 768"}},
		{"normal limit of the speed", "mac", inSpeed("f16-speed", func(s *record.Speed) { s.Rounds[0].Limit = 256 }),
			[]string{fsp + "the normal limit is 256, want 512"}},
		{"one round with another limit", "mac", inSpeed("f16-speed", func(s *record.Speed) {
			s.Rounds = s.Rounds[:1]
			s.Rounds[0].Limit = 256
		}), []string{fsp + "the normal limit is 256, want 512"}},
		{"a limit of the speed", "mac", inSpeed("f16-speed", func(s *record.Speed) { s.Servers[3].Limit = 256 }),
			[]string{fsp + "server 4 has limit 256 and memory 4096, want limit 512 or 1 and memory 4096"}},
		{"memory of the speed", "mac", inSpeed("f16-speed", func(s *record.Speed) { s.Servers[1].Memory = 2048 }),
			[]string{fsp + "server 2 has limit 1 and memory 2048"}},
	})
}

func TestModelName(t *testing.T) {
	for _, c := range []struct{ command, want string }{
		{"", ""}, {"llama-server -lv 4", ""}, {"llama-server -m", ""}, {"-m a.gguf", "a.gguf"}, {"llama-server -m a.gguf -c 1", "a.gguf"},
	} {
		if got := modelName(strings.Fields(c.command)); got != c.want {
			t.Errorf("the model of %q is %q, want %q", c.command, got, c.want)
		}
	}
}
