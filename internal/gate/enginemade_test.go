package gate

import (
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// Point 1: made as the design says, by one program.
func TestEngineMade(t *testing.T) {
	t.Parallel()
	cuts := func(name string, to ...int) func(engineResults) {
		return func(f engineResults) { f[name].record.Cuts = to }
	}
	memory := func(name string, server, to int) func(engineResults) {
		return inHead(func(h *record.Head) { h.Servers[server].Memory = to }, name)
	}
	length := func(name string, to int) func(engineResults) {
		return inHead(func(h *record.Head) { h.Length = to }, name)
	}
	safe := strings.Join(engineCommand, " ")
	runEngine(t, madeOnly, "the command is", []enginePlant{
		{"the switch in safe", "engine-mac", inHead(func(h *record.Head) { h.Command = append(h.Command, "-break-rule-1") }, "safe"),
			[]string{msafe + "the command is\n    " + safe + " -break-rule-1\n  and must be\n    " + safe}},
		{"fast without it", "engine-mac", inHead(func(h *record.Head) { h.Command = h.Command[:len(h.Command)-1] }, "fast"), []string{mfast}},
		{"other threads", "engine-mac", inHead(func(h *record.Head) {
			h.Command = append(slices.Clone(h.Command[:len(h.Command)-1]), "2")
		}, "price"), []string{mprice}},
	})
	runEngine(t, madeOnly, "the model has", []enginePlant{
		{"another model", "engine-mac", inHead(func(h *record.Head) {
			h.Files = []record.File{h.Files[0], {Name: "model.safetensors", SHA256: "0000"}}
		}, "safe", "fast", "price"), []string{msafe + `the model has sha256 "0000"`, mfast, mprice}},
	})
	runEngine(t, madeOnly, `holds "model.safetensors"`, []enginePlant{
		{"the model twice", "engine-mac", inHead(func(h *record.Head) { h.Files = append(h.Files, h.Files[1]) }, "safe", "fast", "price"),
			[]string{msafe + `the list of files holds "model.safetensors" 2 times`, mfast, mprice}},
	})
	runEngine(t, madeOnly, `holds "engine"`, []enginePlant{
		{"no program", "engine-mac", inHead(func(h *record.Head) { h.Files = h.Files[1:] }, "safe", "fast", "price"),
			[]string{msafe, mfast, mprice}},
	})
	runEngine(t, madeOnly, "2 times, want once", []enginePlant{
		{"the program twice", "engine-mac", inHead(func(h *record.Head) { h.Files = append(h.Files, h.Files[0]) }, "safe"),
			[]string{msafe + `the list of files holds "engine" 2 times`}},
	})
	runEngine(t, madeOnly, "tokens sent", []enginePlant{
		{"a price without rounds", "engine-mac", func(f engineResults) { f["price"].price.Rounds = nil },
			[]string{mprice + "the tokens sent are not"}},
	})
	runEngine(t, madeOnly, "questions", []enginePlant{
		{"the sum", "engine-mac", inHead(func(h *record.Head) { h.QuestionsSHA256 = designSum }, "safe"),
			[]string{msafe + "the sha256 of the questions is"}},
		{"what was sent", "engine-mac", func(f engineResults) { f["price"].price.Rounds[0].Run.Answers[8].Sent = []int{1} },
			[]string{mprice + "the tokens sent are not the questions of questions/48-apart.json"}},
		{"what was sent alone", "engine-mac", func(f engineResults) { f["fast"].record.Runs[0].Answers[8].Sent = []int{1} },
			[]string{mfast + "the tokens sent"}},
	})
	runEngine(t, madeOnly, "tokens per answer, want", []enginePlant{
		{"safe shorter", "engine-mac", length("safe", 127), []string{msafe + "48 questions and 127 tokens per answer, want 48 and 128"}},
		{"price longer", "engine-mac", length("price", 65), []string{mprice + "48 questions and 65"}},
	})
	runEngine(t, madeOnly, "the cuts", []enginePlant{
		{"safe", "engine-mac", cuts("safe", 32, 64), []string{msafe + "the cuts are [32 64], want [32 64 96]"}},
		{"fast", "engine-mac", cuts("fast", 32), []string{mfast + "the cuts are [32], want [64]"}},
	})
	runEngine(t, madeOnly, "has memory", []enginePlant{
		{"safe 255", "engine-mac", memory("safe", 0, 255), []string{msafe + "server 1 has memory 255, want 256"}},
		{"fast 257", "engine-mac", memory("fast", 1, 257), []string{mfast + "server 2 has memory 257, want 256"}},
		{"low 79", "engine-mac", memory("safe", 4, 79), []string{msafe + "server 5 has memory 79, want 80"}},
		{"low 81", "engine-mac", memory("fast", 4, 81), []string{mfast + "server 5 has memory 81, want 80"}},
		{"price 80", "engine-mac", memory("price", 15, 80), []string{mprice + "server 16 has memory 80, want 256"}},
	})
	build := func(to string) func(engineResults) {
		return everyServer(func(s *record.Server) {
			s.Info, s.Build = strings.ReplaceAll(s.Info, s.Build, to), to
		}, "safe", "fast", "price")
	}
	three := []string{msafe, mfast, mprice}
	runEngine(t, madeOnly, "build is", []enginePlant{
		{"no words of it", "engine-mac", build("model=1"), []string{
			msafe + `a server's build is "model=1", which is not the file listed: want program=aaaaaaaaaaaaaaaa system=darwin/arm64`, mfast, mprice}},
		{"no program=", "engine-mac", build("engine=aaaa system=darwin/arm64"), three},
		{"an empty program=", "engine-mac", build("program= system=darwin/arm64"), three},
		{"no system=", "engine-mac", build("program=aaaaaaaaaaaaaaaa darwin/arm64"), three},
		{"another system", "engine-mac", build("program=aaaaaaaaaaaaaaaa system=linux/amd64"), three},
		{"a word more", "engine-mac", build("program=aaaaaaaaaaaaaaaa system=darwin/arm64 x"), three},
	})
	model := func(to string) func(engineResults) {
		return everyServer(func(s *record.Server) { s.Info = strings.Replace(s.Info, "model=80521b40281d6ce7", to, 1) },
			"safe", "fast", "price")
	}
	of := func(name string) func(engineResults) {
		return everyServer(func(s *record.Server) {
			s.Info = strings.Replace(s.Info, "program=a", "program=c", 1)
			s.Build = strings.Replace(s.Build, "program=a", "program=c", 1)
		}, name)
	}
	runEngine(t, madeOnly, "which is not the file", []enginePlant{
		{"safe ran another program than listed", "engine-mac", of("safe"), []string{msafe}},
		{"fast ran another program than listed", "engine-mac", of("fast"), []string{mfast}},
		{"the price ran another program than listed", "engine-mac", of("price"), []string{mprice}},
	})
	runEngine(t, madeOnly, "conditions", []enginePlant{
		{"another model", "engine-mac", model("model=0000000000000000"), three},
		{"no model", "engine-mac", model("x"), three},
		{"a second model", "engine-mac", model("model=80521b40281d6ce7 model=0000000000000000"), three},
	})
	runEngine(t, madeOnly, "the system is", []enginePlant{
		{"the runner's files on the Mac", "engine-mac", func(f engineResults) {
			for name, r := range honestEngine("engine-runner") {
				*f[name] = *r
				f[name].path = "engine-mac/" + name + ".json"
			}
		}, []string{msafe + `the system is "linux amd64", the folder engine-mac wants "darwin arm64"`, mfast, mprice}},
	})
	runEngine(t, madeOnly, "the server speaks", []enginePlant{
		{"of llama.cpp", "engine-mac", inHead(func(h *record.Head) { h.Speaks = "" }, "safe"),
			[]string{msafe + `the server speaks "", want "engine"`}},
	})
	runEngine(t, madeOnly, "processor", []enginePlant{
		{"none", "engine-mac", inHead(func(h *record.Head) { h.Processor = "" }, "price"),
			[]string{mprice + "the processor is not recorded"}},
		{"safe and fast on two", "engine-mac", inHead(func(h *record.Head) { h.Processor = "other" }, "fast"),
			[]string{mfast + "not on the processor of engine-mac/safe.json"}},
	})
	runEngine(t, madeOnly, "not one program", []enginePlant{
		{"fast from another program", "engine-mac", inHead(func(h *record.Head) {
			h.Files = []record.File{{Name: "engine", SHA256: "cccc"}, h.Files[1]}
		}, "fast"), []string{mfast + "not one program with engine-mac/safe.json"}},
		{"the price from another", "engine-mac", inHead(func(h *record.Head) {
			h.Files = []record.File{{Name: "engine", SHA256: "cccc"}, h.Files[1]}
		}, "price"), []string{mprice + "not one program with engine-mac/safe.json"}},
		{"the honest words", "engine-mac", build("program=aaaaaaaaaaaaaaaa system=darwin/arm64"), nil},
		{"one server of another build", "engine-mac", inHead(func(h *record.Head) {
			h.Servers[3].Build = "program=cccc system=darwin/arm64"
		}, "fast"), []string{mfast + "not one program with"}},
		{"without a price, which the Mac may lack", "engine-mac", func(f engineResults) { delete(f, "price") }, nil},
		{"without safe, price is held to fast", "engine-mac", func(f engineResults) {
			delete(f, "safe")
			inHead(func(h *record.Head) { h.Files = h.Files[1:] }, "price")(f)
		}, []string{mprice + "not one program with engine-mac/fast.json"}},
	})
}

// What point 1 asks reaches the gate's answer.
func TestEngineMadeIsAsked(t *testing.T) {
	t.Parallel()
	runEngine(t, all5, "the command is", []enginePlant{
		{"the switch in safe", "engine-mac", inHead(func(h *record.Head) { h.Command = append(h.Command, "-break-rule-1") }, "safe"), []string{msafe}},
	})
	runEngine(t, all5, "not one program", []enginePlant{
		{"the price from another", "engine-mac", inHead(func(h *record.Head) {
			h.Files = []record.File{{Name: "engine", SHA256: "cccc"}, h.Files[1]}
		}, "price"), []string{mprice}},
	})
	runEngine(t, all5, "the reference", []enginePlant{
		{"a token", "engine-mac", func(f engineResults) { f["safe"].record.Runs[0].Answers[0].Tokens[0] = 1 }, []string{msafe}},
	})
}
