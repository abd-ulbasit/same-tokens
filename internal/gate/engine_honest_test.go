package gate

// Honest results of the two folders of our engine, built in code with the
// questions of 48-apart.json. The answers to the seven questions that the
// reference has are the reference's, because the gate holds them against it.
// Everything else is made up.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/report"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// The design's own numbers again, not taken from the gate.
const (
	apartSum    = "3f3b503c015b7c62b415f17d2294037a55cfdfb1a0c1d3a5d74047d686e689b7"
	engineSum   = "80521b40281d6ce74e35c9282c22539e75aa0ac8578892b2a59955ef78d55da1"
	sharedWords = "engine -serve 127.0.0.1:{port} -model model.safetensors -sizes smollm2 -together 8 -blocks {memory} -threads 4"
)

var apartQuestions = sync.OnceValue(func() [][]int { return questionsOf("../../questions/48-apart.json") })

// kept is the reference: by question number, its answer and its fingerprints.
type kept struct {
	tokens []int
	prints []string
}

var reference = sync.OnceValue(func() map[int]kept {
	tokens, err1 := os.Open("../../reference/tokens.json")
	values, err2 := os.Open("../../reference/values.json")
	prints, err3 := os.Open("../../reference/fingerprints.json")
	if err := errors.Join(err1, err2, err3); err != nil {
		panic(err)
	}
	defer tokens.Close()
	defer values.Close()
	defer prints.Close()
	want, err1 := verdict.Read(tokens, values)
	run, err2 := report.ReadRun(prints)
	if err := errors.Join(err1, err2); err != nil {
		panic(err)
	}
	all := map[int]kept{}
	for _, q := range []int{1, 2, 3, 5, 6, 7, 8} {
		for i, asked := range want.Questions {
			if slices.Equal(asked.Prompt, apartQuestions()[q-1]) {
				all[q] = kept{asked.Answer, run.Answers[i].Fingerprints}
			}
		}
	}
	return all
})

// engineMaker makes the files of one folder.
type engineMaker struct {
	mac      bool
	length   int
	salt     int // of the fingerprints: the other path's are others
	broken   string
	head     record.Head
	starting int
}

func maker(folder, broken string, length int) *engineMaker {
	m := &engineMaker{mac: folder == "engine-mac", length: length, broken: broken}
	words := strings.Fields(sharedWords)
	system, program := "linux amd64", "bbbb"
	if m.mac {
		system, program = "darwin arm64", "aaaa"
	}
	if broken != "" {
		words, m.salt = append(words, "-break-rule-1"), 1
	}
	m.head = record.Head{Format: 1, System: system, Processor: "processor of " + folder, Command: words,
		Files:           []record.File{{Name: "engine", SHA256: program}, {Name: "model.safetensors", SHA256: engineSum}},
		QuestionsSHA256: apartSum, Questions: 48, Length: length, Speaks: "engine",
		Unsaid: []string{"Cached", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"}}
	return m
}

func (m *engineMaker) server(memory int) string {
	start := fmt.Sprintf("e%d", m.starting)
	m.starting++
	build := fmt.Sprintf("program=%s system=%s", m.head.Files[0].SHA256, strings.ReplaceAll(m.head.System, " ", "/"))
	info := "model=80521b40281d6ce7 " + build
	if m.broken != "" {
		info += " broken=1"
	}
	m.head.Servers = append(m.head.Servers, record.Server{Start: start, Memory: memory, Build: build, Info: info, Broken: m.broken})
	return start
}

// whole is the answer to question q and its fingerprints, in slices of the
// caller's own: a case may spoil what it gets.
func (m *engineMaker) whole(q int) (tokens []int, prints []string) {
	key := answerKey{m.mac, m.salt, m.length, q}
	known, found := wholeAnswers.Load(key)
	if !found {
		known, _ = wholeAnswers.LoadOrStore(key, key.make())
	}
	a := known.(madeAnswer)
	return slices.Clone(a.tokens), slices.Clone(a.prints)
}

// Writing out the fingerprints takes most of the time of making a folder, so
// each answer is made once. Nobody changes what is kept here.
var wholeAnswers sync.Map

type answerKey struct {
	mac                     bool
	salt, length, questions int
}

type madeAnswer struct {
	tokens []int
	prints []string
}

func (k answerKey) make() (a madeAnswer) {
	for i := range k.length {
		token := 1000*k.questions + i
		print := fmt.Sprintf("%08x%08x", k.salt, token)
		if ref, found := reference()[k.questions]; found && i < len(ref.tokens) {
			token = ref.tokens[i]
			if k.mac && k.salt == 0 {
				print = ref.prints[i]
			}
		}
		a.tokens, a.prints = append(a.tokens, token), append(a.prints, print)
	}
	return a
}

func (m *engineMaker) answered(q, cut int, start string) record.Answer {
	tokens, prints := m.whole(q)
	return record.Answer{Question: q, Sent: slices.Concat(apartQuestions()[q-1], tokens[:cut]), Tokens: tokens[cut:],
		Scores: prints[cut:], Start: start}
}

// engineCounted are the counters around these answers, after a warm-up of warm
// questions, when the engine took steps steps.
func engineCounted(start string, warm, steps int64, answers []record.Answer) (before, after record.Counters) {
	before = record.Counters{Start: start, Calls: 9 * warm, Read: 10 * warm, Written: 3 * warm,
		Counted: &record.Counted{Asked: warm, Rows: 12 * warm}}
	after = before
	counted := *before.Counted
	after.Calls += steps
	for _, a := range answers {
		after.Read += int64(len(a.Sent))
		after.Written += int64(len(a.Tokens))
		counted.Asked++
		counted.Rows += int64(len(a.Sent) + len(a.Tokens) - 1)
	}
	after.Counted = &counted
	return before, after
}

func (m *engineMaker) run(situation string, cut int) record.Run {
	start := m.server(256)
	if situation == record.LowMemory {
		m.head.Servers[len(m.head.Servers)-1].Memory = 80
	}
	run := record.Run{Situation: situation, Cut: cut}
	for q := 1; q <= 48; q++ {
		run.Answers = append(run.Answers, m.answered(q, cut, start))
	}
	steps := int64(48 * (m.length - cut))
	if situation == record.Together {
		steps /= 7
	}
	run.Before, run.After = engineCounted(start, 0, steps, run.Answers)
	if situation == record.LowMemory {
		run.After.Pushed, run.After.Counted.Rows = 2, run.After.Counted.Rows+200
	}
	return run
}

// kills go as the tool makes them: an engine answers one second half and is then
// the next one killed.
func (m *engineMaker) kills(cuts []int) []record.Kill {
	var all []record.Kill
	killed := m.server(256)
	for _, cut := range cuts {
		for q := 1; q <= 48; q++ {
			second := m.server(256)
			tokens, prints := m.whole(q)
			k := record.Kill{Question: q, Cut: cut, Start: killed, Marked: killed, Signal: 9, PortClosed: true,
				Received: tokens[:cut], Scores: prints[:cut], Rest: m.answered(q, cut, second)}
			for i := range k.Received {
				k.Counts = append(k.Counts, i+1)
			}
			k.Before, k.After = engineCounted(second, 0, int64(m.length-cut), []record.Answer{k.Rest})
			all, killed = append(all, k), second
		}
	}
	return all
}

// engineRecord is safe.json, or with broken fast.json. In "together" of the fast
// path one fingerprint is another than alone.
func engineRecord(folder, broken string, cuts []int) record.Record {
	m := maker(folder, broken, 128)
	r := record.Record{Cuts: cuts}
	alone, again := m.run(record.Alone, 0), m.run(record.AloneAgain, 0)
	first, second := m.run(record.Together, 0), m.run(record.Together, 0)
	if broken != "" {
		first.Answers[4].Scores[9] = "00000000000000ff"
		second.Answers[4].Scores[9] = "00000000000000ff"
	}
	r.Runs = []record.Run{alone, again, first, second, m.run(record.LowMemory, 0)}
	for _, cut := range cuts {
		r.Runs = append(r.Runs, m.run(record.Finished, cut))
	}
	r.Kills = m.kills(cuts)
	r.Head = m.head
	return r
}

func enginePrice(folder string) record.Price {
	m := maker(folder, "", 64)
	p := record.Price{Switch: "-break-rule-1"}
	for i := range 16 {
		fast := i%4 == 1 || i%4 == 2
		m.broken, m.salt = "", 0
		if fast {
			m.broken, m.salt = "rule 1", 1
		}
		start := m.server(256)
		run := record.Run{Situation: record.Together, Load: 1, Seconds: 6}
		for q := 1; q <= 48; q++ {
			run.Answers = append(run.Answers, m.answered(q, 0, start))
		}
		run.Before, run.After = engineCounted(start, 8, 400, run.Answers)
		p.Rounds = append(p.Rounds, record.PriceRound{Fast: fast, Run: run})
	}
	p.Head = m.head
	p.Processor = "another processor, for the price"
	return p
}

// standIn are words for a price until package table has them here.
func standIn(w io.Writer, p record.Price, paths judge.Paths) error {
	_, err := fmt.Fprintf(w, "price on %s: %q %.2f\n", p.Processor, paths.Code, paths.Ratio.Middle)
	return err
}
