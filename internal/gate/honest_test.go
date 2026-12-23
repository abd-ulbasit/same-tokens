package gate

// Small honest results, with the design's 48 questions and 128 tokens, written
// into a folder as the tool would. A test changes what it wants before writing.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/table"
)

// The numbers are small so that the files are, and the tests stay quick.
// The tests write the design's numbers and command out again, and do not take
// them from the gate: a wrong one there must fail here.
const designSum = "90a1473880e8244310b4f7798eaea0d298b786625a621e6344581637272e600a"

func designCommand(model string) []string {
	return strings.Fields("llama-server -lv 4 -m " + model + " --device none -ngl 0 -t 4 -np 8 -kvu " +
		"-ub {limit} --metrics --port {port} -c {memory}")
}

func sent(q int) []int { return []int{q} }

func tokens(q int) []int {
	all := make([]int, 128)
	for i := range all {
		all[i] = (q + i) % 10
	}
	return all
}

func honestHead(format string) record.Head {
	model := format + ".gguf"
	sum := map[string]string{"q8_0": "aaaa", "f16": "bbbb"}[format]
	return record.Head{Format: 1, System: "darwin arm64", Processor: "Apple M1 Pro", Command: designCommand(model),
		Files: []record.File{{Name: "libggml-cpu.dylib", SHA256: "cccc"}, {Name: "libllama.dylib", SHA256: "dddd"},
			{Name: "llama-server", SHA256: "eeee"}, {Name: model, SHA256: sum}},
		QuestionsSHA256: designSum, Questions: 48, Length: 128}
}

// addServer adds a server and gives its start mark.
func addServer(h *record.Head, limit, mem int) string {
	start := fmt.Sprintf("s%d", len(h.Servers))
	h.Servers = append(h.Servers, record.Server{Start: start, Memory: mem, Limit: limit, Build: "build : b13647",
		Info: "system_info: x", LargestStep: limit, SharedMemory: true, Streams: 1})
	return start
}

// counted is what a server that did only this work, one call for each token
// written, would report. It had answered the warm-up questions before.
func counted(start string, answers []record.Answer) (before, after record.Counters) {
	before = record.Counters{Start: start, Calls: 100, Read: 100, Written: 100}
	after = before
	for _, a := range answers {
		after.Read += int64(len(a.Sent))
		after.Written += int64(len(a.Tokens))
		after.Calls += int64(len(a.Tokens))
	}
	return before, after
}

func honestRun(h *record.Head, limit, mem int, situation string, cut int) record.Run {
	run := record.Run{Situation: situation, Cut: cut}
	for q := 1; q <= 48; q++ {
		run.Answers = append(run.Answers, record.Answer{Question: q,
			Sent: slices.Concat(sent(q), tokens(q)[:cut]), Tokens: tokens(q)[cut:]})
	}
	run.Before, run.After = counted(addServer(h, limit, mem), run.Answers)
	if situation == record.Together {
		run.After.Calls = run.Before.Calls + 800 // about eight at a time
	}
	return run
}

func honestKill(h *record.Head, limit, q, cut int) record.Kill {
	killed, second := addServer(h, limit, 4096), addServer(h, limit, 4096)
	k := record.Kill{Question: q, Cut: cut, Start: killed, Received: tokens(q)[:cut], Signal: 9, PortClosed: true,
		Rest: record.Answer{Question: q, Sent: slices.Concat(sent(q), tokens(q)[:cut]), Tokens: tokens(q)[cut:]}}
	for i := range k.Received {
		k.Counts = append(k.Counts, i+1)
	}
	k.Before, k.After = counted(second, []record.Answer{k.Rest})
	return k
}

// honestRecord changes nothing anywhere, but for one token of the 8-bit file
// when together with the normal setting, as the PRD expects.
func honestRecord(format string, limit int, cuts []int) *record.Record {
	r := &record.Record{Head: honestHead(format), Cuts: slices.Clone(cuts)}
	h := &r.Head
	r.Runs = []record.Run{honestRun(h, limit, 4096, record.Alone, 0), honestRun(h, limit, 4096, record.AloneAgain, 0),
		honestRun(h, limit, 4096, record.Together, 0), honestRun(h, limit, 4096, record.Together, 0),
		honestRun(h, limit, 768, record.LowMemory, 0)}
	r.Runs[4].After.Pushed, r.Runs[4].After.Lost = 1, 500
	for _, cut := range cuts {
		r.Runs = append(r.Runs, honestRun(h, limit, 4096, record.Finished, cut))
		for q := 1; q <= 48; q++ {
			r.Kills = append(r.Kills, honestKill(h, limit, q, cut))
		}
	}
	if format == "q8_0" && limit == 512 {
		change(r, iFirst)
		change(r, iSecond)
	}
	return r
}

// Where the runs are in an honest record.
const (
	iFirst, iSecond, iLow = 2, 3, 4
)

// change makes one answer of a run differ.
func change(r *record.Record, run int) {
	answer := &r.Runs[run].Answers[6]
	answer.Tokens = slices.Clone(answer.Tokens)
	answer.Tokens[len(answer.Tokens)-1]++
}

func honestSpeed(format string) *record.Speed {
	s := &record.Speed{Head: honestHead(format)}
	for i, limit := range []int{512, 1, 1, 512, 512, 1, 1, 512} {
		run := honestRun(&s.Head, limit, 4096, record.Together, 0)
		run.Seconds = 1
		if limit == 1 {
			run.Seconds = 2 + float64(i)/100
		}
		s.Rounds = append(s.Rounds, record.Round{Limit: limit, Run: run})
	}
	return s
}

// results are the files of the folder as the gate has them once it has read
// them, for the rules that need no disk.
func (s *set) results() []result {
	var all []result
	for _, stem := range layouts[s.name].stems() {
		r := result{stem: stem, path: filepath.Join(s.name, stem.name+".json")}
		if rec := s.records[stem.name]; rec != nil {
			r.record, r.head = *rec, rec.Head
		}
		if sp := s.speeds[stem.name]; sp != nil {
			r.speed, r.head = *sp, sp.Head
		}
		all = append(all, r)
	}
	return all
}

// asRead is what the gate says of each file and of the files together, without
// the judge: its refusals would hide whether a rule of the gate works.
func asRead(s *set) error {
	var p problems
	results := s.results()
	for _, r := range results {
		madeAsDesigned(r, layouts[s.name].cuts, &p)
	}
	same(results, &p)
	return errors.Join(p...)
}

// set is the content of a folder. A test takes files out, changes them, or
// changes the text of a table after it was made.
type set struct {
	name    string
	records map[string]*record.Record
	speeds  map[string]*record.Speed
	edit    map[string]func(string) string // of a table's text
	without []string                       // files not written
}

func honest(name string) *set {
	s := &set{name: name, records: map[string]*record.Record{}, speeds: map[string]*record.Speed{},
		edit: map[string]func(string) string{}}
	l := layouts[name]
	for _, stem := range l.stems() {
		switch stem.kind {
		case speed:
			s.speeds[stem.name] = honestSpeed(stem.format)
		case one:
			s.records[stem.name] = honestRecord(stem.format, 1, l.cuts)
		default:
			s.records[stem.name] = honestRecord(stem.format, 512, l.cuts)
		}
	}
	if name == "larger" {
		large := s.records["q8_0-normal"]
		large.Command = designCommand("large.gguf")
		large.Files[3] = record.File{Name: "large.gguf", SHA256: "ffff"}
	}
	return s
}

// write makes the folder below parent and gives its path.
func (s *set) write(t *testing.T, parent string) string {
	t.Helper()
	dir := filepath.Join(parent, s.name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	put := func(name string, data []byte) {
		if slices.Contains(s.without, name) {
			return
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, speed := range s.speeds {
		put(name+".json", bytesOf(t, func(w io.Writer) error { return record.WriteSpeed(w, *speed) }))
	}
	// Most plants leave most files as they are. Those are made once.
	untouched := made(s.name)
	for name, r := range s.records {
		if reflect.DeepEqual(r, untouched.records[name]) {
			put(name+".json", untouched.json[name])
		} else {
			put(name+".json", bytesOf(t, func(w io.Writer) error { return record.Write(w, *r) }))
		}
		if reflect.DeepEqual(r, untouched.records[name]) && s.edit[name] == nil &&
			reflect.DeepEqual(s.speeds, untouched.speeds) {
			put(name+".txt", untouched.txt[name])
		} else {
			put(name+".txt", bytesOf(t, func(w io.Writer) error { return s.table(w, name, *r) }))
		}
	}
	return dir
}

func bytesOf(t testing.TB, write func(io.Writer) error) []byte {
	var out bytes.Buffer
	if err := write(&out); err != nil {
		t.Error(err)
	}
	return out.Bytes()
}

type files struct {
	*set
	json, txt map[string][]byte
}

var (
	madeLock sync.Mutex
	madeSets = map[string]files{}
)

// made gives the files of an honest folder.
func made(name string) files {
	madeLock.Lock()
	defer madeLock.Unlock()
	if f, ok := madeSets[name]; ok {
		return f
	}
	f := files{honest(name), map[string][]byte{}, map[string][]byte{}}
	for file, r := range f.records {
		var out, text bytes.Buffer
		if err := errors.Join(record.Write(&out, *r), f.table(&text, file, *r)); err != nil {
			panic(err)
		}
		f.json[file], f.txt[file] = out.Bytes(), text.Bytes()
	}
	madeSets[name] = f
	return f
}

// table prints the table as the tool does.
func (s *set) table(w io.Writer, name string, r record.Record) error {
	var price *judge.Price
	if speed, ok := s.speeds[name[:len(name)-len("-one")]+"-speed"]; ok && r.Servers[0].Limit == 1 && r.Servers[0].LargestStep == 1 {
		p := judge.Speed(*speed)
		price = &p
	}
	var out bytes.Buffer
	if err := table.Print(&out, r.Head, judge.Table(r), price); err != nil {
		return err
	}
	text := out.String()
	if edit := s.edit[name]; edit != nil {
		text = edit(text)
	}
	_, err := io.WriteString(w, text)
	return err
}
