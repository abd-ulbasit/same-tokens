package gate

import (
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The same plants, through the files: what the gate reads is what it checks.
func TestPlantedOnDisk(t *testing.T) {
	run(t, "mac", onDisk(Evidence), []planted{
		{"a flag dropped", inRecord("f16-one", func(r *record.Record) { dropFlag(&r.Head) }), 1,
			[]string{"f16-one.json: the command is"}},
		{"one library", inRecord("f16-one", func(r *record.Record) { r.Files[1].SHA256 = "0000" }), 1,
			[]string{"differing: libllama.dylib"}},
		{"cuts", inRecord("f16-one", func(r *record.Record) {
			r.Cuts = r.Cuts[:2]
			r.Runs, r.Kills = r.Runs[:len(r.Runs)-1], r.Kills[:2*48]
		}), 1, []string{"the cuts are [32 64], want [32 64 96]"}},
	})
}

func TestDesign(t *testing.T) {
	run(t, "mac", inMemory, []planted{
		{"a flag dropped from one file", inRecord("f16-one", func(r *record.Record) { dropFlag(&r.Head) }), 1,
			[]string{"f16-one.json: the command is"}},
		{"a flag dropped everywhere", everyHead(dropFlag), 6, []string{"the command is"}},
		{"a flag added", inSpeed("f16-speed", func(s *record.Speed) { s.Command = append(slices.Clone(s.Command), "-fa") }), 1,
			[]string{"f16-speed.json: the command is"}},
		{"the other format's model", inRecord("f16-one", func(r *record.Record) {
			r.Command, r.Files[3] = designCommand("q8_0.gguf"), record.File{Name: "q8_0.gguf", SHA256: "aaaa"}
		}), 3, []string{`the model file is "q8_0.gguf", want f16.gguf`, "the sha256 of the other format's"}},
		{"no program", everyHead(func(h *record.Head) { h.Files = slices.Delete(h.Files, 2, 3) }), 6,
			[]string{"does not hold llama-server"}},
		{"questions sum", everyHead(func(h *record.Head) { h.QuestionsSHA256 = "00" }), 6,
			[]string{`the sha256 of the questions is "00", that of questions/48.json is ` + designSum}},
		// Without a model name no entry of the files is the model, so its sum
		// cannot be compared either.
		{"no -m", inRecord("f16-one", func(r *record.Record) {
			r.Command = slices.Delete(slices.Clone(r.Command), 3, 5)
		}), 4, []string{"the command is", `the model file is "", want f16.gguf`, "does not hold the model once", "differing: f16.gguf"}},
		{"-m last", inRecord("f16-one", func(r *record.Record) {
			r.Command = []string{"llama-server", "-m"}
		}), 4, []string{`the model file is "", want f16.gguf`}},
		{"limit of a normal table", inRecord("f16-normal", func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Limit, r.Servers[i].LargestStep = 256, 256
			}
		}), 296, []string{"server 1 has limit 256 and largest step 256, want 512 for both"}},
		// A server that no run used: the judge says nothing, the gate does.
		{"a limit alone", spare("f16-one", func(s *record.Server) { s.Limit = 2 }), 1,
			[]string{"limit 2 and largest step 1, want 1 for both"}},
		{"a largest step alone", spare("f16-normal", func(s *record.Server) { s.LargestStep = 2 }), 1,
			[]string{"limit 512 and largest step 2, want 512 for both"}},
		{"memory of a server no run used", spare("f16-normal", func(s *record.Server) { s.Memory = 768 }), 1,
			[]string{"has memory 768, want 4096"}},
		{"memory", inRecord("f16-one", func(r *record.Record) { r.Servers[0].Memory = 8192 }), 1,
			[]string{"server 1 has memory 8192, want 4096"}},
		{"low memory", inRecord("f16-one", func(r *record.Record) { r.Servers[4].Memory = 900 }), 1,
			[]string{"server 5 has memory 900, want 768"}},
		{"cuts", inRecord("f16-one", func(r *record.Record) { r.Cuts = []int{32, 64} }), 1,
			[]string{"f16-one.json: the cuts are [32 64], want [32 64 96]"}},
		{"normal limit of the speed", inSpeed("f16-speed", func(s *record.Speed) {
			for i := range s.Rounds {
				if s.Rounds[i].Limit != 1 {
					s.Rounds[i].Limit, s.Servers[i].Limit, s.Servers[i].LargestStep = 256, 256, 256
				}
			}
		}), 5, []string{"the normal limit is 256, want 512", "server 1 has limit 256"}},
		{"memory of the speed", everySpeed(func(s *record.Speed) {
			for i := range s.Servers {
				s.Servers[i].Memory = 2048
			}
		}), 16, []string{"memory 2048, want limit 512 or 1 and memory 4096"}},
	})
}

// spare plants in a copy of the first server, added to the list and used by none.
func spare(name string, plant func(*record.Server)) func(*set) {
	return inRecord(name, func(r *record.Record) {
		server := r.Servers[0]
		server.Start = "spare"
		plant(&server)
		r.Servers = append(r.Servers, server)
	})
}

func everySpeed(plant func(*record.Speed)) func(*set) {
	return func(s *set) {
		for _, sp := range s.speeds {
			plant(sp)
		}
	}
}

// Fewer questions or shorter answers would pass the judge, which takes both
// numbers from the file.
func TestSmallerExperiment(t *testing.T) {
	run(t, "mac", inMemory, []planted{
		{"47 questions", inRecord("f16-one", func(r *record.Record) {
			r.Questions = 47
			for i := range r.Runs {
				r.Runs[i].Answers = r.Runs[i].Answers[:r.Questions]
				before, after := counted(r.Runs[i].Before.Start, r.Runs[i].Answers)
				if i == iFirst || i == iSecond {
					after.Calls = before.Calls + 800
				}
				after.Pushed, after.Lost = r.Runs[i].After.Pushed, r.Runs[i].After.Lost
				r.Runs[i].Before, r.Runs[i].After = before, after
			}
			r.Kills = slices.DeleteFunc(r.Kills, func(k record.Kill) bool { return k.Question == 48 })
		}), 1, []string{"47 questions and 128 tokens per answer, want 48 and 128"}},
		{"a shorter length", everyHead(func(h *record.Head) { h.Length = 127 }), -1,
			[]string{"48 questions and 127 tokens per answer"}},
	})
}

// A file that lists no server has no build to compare.
func TestNoServer(t *testing.T) {
	run(t, "mac", inMemory, []planted{
		{"none listed", inRecord("f16-one", func(r *record.Record) { r.Servers = nil }), 1,
			[]string{"f16-one.json: no server is listed, so its build is not known"}},
	})
}
