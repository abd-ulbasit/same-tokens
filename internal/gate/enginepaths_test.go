package gate

import (
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// Points 2 to 4.
func TestEnginePaths(t *testing.T) {
	t.Parallel()
	score := func(name string, run int) func(engineResults) {
		return func(f engineResults) { f[name].record.Runs[run].Answers[20].Scores[100] = "00000000000000aa" }
	}
	broken := func(name, to string) func(engineResults) {
		return everyServer(func(s *record.Server) {
			s.Broken = to
			s.Info = strings.TrimSuffix(s.Info, " broken=1")
			if to != "" {
				s.Info += " broken=1"
			}
		}, name)
	}
	runEngine(t, all5, "safe path", []enginePlant{
		{"a score in a row", "engine-mac", score("safe", 2),
			[]string{msafe + `on the safe path nothing may change, the row "together" (cut 0, run 1) has 0 changed and 1 with other scores`}},
		{"a token in a row", "engine-mac", func(f engineResults) {
			a := &f["safe"].record.Runs[3].Answers[20]
			a.Tokens[100], a.Scores[100] = 1, "00000000000000aa"
		}, []string{msafe + `on the safe path nothing may change, the row "together" (cut 0, run 2) has 1 changed and 1`}},
		{"made on the fast path", "engine-mac", broken("safe", "rule 1"), []string{msafe + `the engine says it breaks "rule 1", a file of the safe path wants ""`}},
	})
	runEngine(t, all5, "file of the fast path", []enginePlant{
		{"made on the safe path", "engine-mac", broken("fast", ""), []string{mfast + `the engine says it breaks "", a file of the fast path wants "rule 1"`}},
		{"another rule", "engine-mac", everyServer(func(s *record.Server) { s.Broken = "rule 4" }, "fast"), []string{mfast}},
	})
	same := func(run int) func(engineResults) {
		return func(f engineResults) {
			f["fast"].record.Runs[run].Answers[4].Scores[9] = f["fast"].record.Runs[0].Answers[4].Scores[9]
		}
	}
	runEngine(t, all5, "no difference", []enginePlant{
		{"together, run 1", "engine-mac", same(2), []string{mfast + `the fast path shows no difference in the row "together", run 1`}},
		{"together, run 2", "engine-runner", same(3), []string{"engine-runner/fast.json: the fast path shows no difference in the row \"together\", run 2"}},
	})
	// Every row counts, and the price does.
	runEngine(t, all5, "refused", []enginePlant{
		{"a row of safe", "engine-mac", func(f engineResults) { f["safe"].record.Runs[4].After.Pushed = 0 },
			[]string{msafe + `the row "too little memory" (cut 0, run 0) is refused (not-pushed-out)`}},
		{"a row of fast", "engine-mac", func(f engineResults) { f["fast"].record.Kills[0].PortClosed = false },
			[]string{mfast + `the row "killed" (cut 64, run 0) is refused`}},
		{"the price on the Mac", "engine-mac", func(f engineResults) { f["price"].price.Rounds[0].Run.Load = 2 },
			[]string{mprice + "the price is refused (too-busy)"}},
		{"the price on the runner", "engine-runner", func(f engineResults) { f["price"].price.Rounds[0].Run.Load = 2 },
			[]string{"engine-runner/price.json: the price is refused (too-busy)"}},
	})
}

// Point 5: the reference's answers, and on the Mac its fingerprints.
func TestEngineOutside(t *testing.T) {
	t.Parallel()
	token := func(q, at int) func(engineResults) {
		return func(f engineResults) { f["safe"].record.Runs[0].Answers[q-1].Tokens[at] = 1 }
	}
	print := func(q, at int) func(engineResults) {
		return func(f engineResults) { f["safe"].record.Runs[0].Answers[q-1].Scores[at] = "00000000000000aa" }
	}
	runEngine(t, outsideOnly, "reference", []enginePlant{
		{"the first token", "engine-mac", token(1, 0), []string{msafe + "question 1: alone, the first 64 tokens are not those of the reference"}},
		{"the 64th", "engine-runner", token(8, 63), []string{"engine-runner/safe.json: question 8: alone, the first 64 tokens"}},
		{"the 65th is not asked", "engine-mac", token(8, 64), nil},
		{"question 4 is not asked", "engine-mac", token(4, 0), nil},
		{"a short answer", "engine-mac", func(f engineResults) {
			a := &f["safe"].record.Runs[0].Answers[1]
			a.Tokens = a.Tokens[:63]
		}, []string{msafe + "question 2: alone, the first 64 tokens"}},
		{"a fingerprint", "engine-mac", print(7, 63), []string{msafe + "question 7: alone, the first 64 fingerprints are not those of the reference"}},
		{"the 65th fingerprint", "engine-mac", print(7, 64), nil},
		{"on another processor", "engine-runner", print(7, 0), nil},
		{"no alone", "engine-mac", func(f engineResults) { f["safe"].record.Runs = f["safe"].record.Runs[1:] },
			[]string{msafe + "the reference has 7 questions to hold against alone, the file has 0 of them"}},
	})
}

