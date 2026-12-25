package gate

// Honest results of the three folders, with the real questions and the design's
// numbers, held in memory. A test changes what it wants and then asks the gate,
// or writes the folder to disk first.

import (
	"bytes"
	"encoding/json"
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

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The tests write the design's numbers and command out again, and do not take
// them from the gate: a wrong one there must fail here.
const (
	designSum = "3b6b835e88d97eaaaed643534f3b2eb4666ecd68f4782d9acc28e9b978b6d79d"
	q8Sum     = "d10e0fc0c7a6a36f6014b27b31a254d84ca2bfc5ce47d1714f55c939c6ef1809"
	f16Sum    = "cc9da17fe7f77d4a5dcab73ac30e07cf2ee5cfa26da83fac1edcd2db4470e2bd"
	largeSum  = "b19cac80a78022eb7a563c4b2a1ad4ada57f7f49fae94109b8759d649e63e742"
)

func designCommand(model string) []string {
	return strings.Fields("llama-server -lv 4 -m " + model + " --device none -ngl 0 -t 4 -np 8 -kvu " +
		"-ub {limit} --metrics --port {port} -c {memory}")
}

var realQuestions = sync.OnceValue(func() [][]int { return questionsOf("../../questions/48.json") })

func questionsOf(path string) [][]int {
	var file struct{ Questions []struct{ Tokens []int } }
	data, err := os.ReadFile(path)
	if err := errors.Join(err, json.Unmarshal(data, &file)); err != nil {
		panic(err)
	}
	var all [][]int
	for _, q := range file.Questions {
		all = append(all, q.Tokens)
	}
	return all
}

func sent(q int) []int { return realQuestions()[q-1] }

func tokens(q int) []int {
	all := make([]int, 128)
	for i := range all {
		all[i] = (q + i) % 10
	}
	return all
}

// honestHead: the runner is linux, and its two formats ran on two processors.
func honestHead(folder, format string) record.Head {
	model := format + ".gguf"
	sum := map[string]string{"q8_0": q8Sum, "f16": f16Sum, "large": largeSum}
	if folder == "larger" {
		model = "large.gguf"
	}
	h := record.Head{Format: 1, System: "darwin arm64", Processor: "Apple M1 Pro", Command: designCommand(model),
		QuestionsSHA256: designSum, Questions: 48, Length: 128}
	ending := ".dylib"
	if folder == "runner" {
		h.System, h.Processor, ending = "linux amd64", "processor of "+format, ".so"
	}
	h.Files = []record.File{{Name: "libggml-cpu" + ending, SHA256: "cccc"}, {Name: "libllama" + ending, SHA256: "dddd"},
		{Name: "llama-server", SHA256: "eeee"}, {Name: model, SHA256: sum[strings.TrimSuffix(model, ".gguf")]}}
	return h
}

// addServer adds a server and gives its start mark. What it says of the machine
// goes with the head, as on a real one.
func addServer(h *record.Head, limit, mem int) string {
	start := fmt.Sprintf("s%d", len(h.Servers))
	s := record.Server{Start: start, Memory: mem, Limit: limit, Build: "build 13647 (00756dea4) with a compiler",
		Info: "system_info: " + h.Processor, LargestStep: limit, SharedMemory: true, Streams: 1}
	if h.System == "linux amd64" {
		s.Backend = "cpu library for " + h.Processor
	}
	h.Servers = append(h.Servers, s)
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
func honestRecord(folder, format string, limit int, cuts []int) *record.Record {
	r := &record.Record{Head: honestHead(folder, format), Cuts: slices.Clone(cuts)}
	h := &r.Head
	r.Runs = []record.Run{honestRun(h, limit, 4096, record.Alone, 0), honestRun(h, limit, 4096, record.AloneAgain, 0),
		honestRun(h, limit, 4096, record.Together, 0), honestRun(h, limit, 4096, record.Together, 0),
		honestRun(h, limit, 768, record.LowMemory, 0)}
	r.Runs[iLow].After.Pushed, r.Runs[iLow].After.Lost = 1, 500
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
	iAlone, iFirst, iSecond, iLow = 0, 2, 3, 4
)

// change makes one answer of a run differ.
func change(r *record.Record, run int) {
	answer := &r.Runs[run].Answers[6]
	answer.Tokens = slices.Clone(answer.Tokens)
	answer.Tokens[len(answer.Tokens)-1]++
}

func honestSpeed(folder, format string) *record.Speed {
	s := &record.Speed{Head: honestHead(folder, format)}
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
			s.speeds[stem.name] = honestSpeed(name, stem.format)
		case one:
			s.records[stem.name] = honestRecord(name, stem.format, 1, l.cuts)
		default:
			s.records[stem.name] = honestRecord(name, stem.format, 512, l.cuts)
		}
	}
	return s
}

// results are the files of the folder as the gate has them once it has read
// them. Their paths are name/stem.json.
func (s *set) results() []result {
	var all []result
	for _, stem := range layouts[s.name].stems() {
		r := result{stem: stem, path: s.name + "/" + stem.name + ".json"}
		if rec := s.records[stem.name]; rec != nil {
			r.record, r.head = *rec, rec.Head
		} else if sp := s.speeds[stem.name]; sp != nil {
			r.speed, r.head = *sp, sp.Head
		} else {
			continue
		}
		all = append(all, r)
	}
	return all
}

// heads plants the same in every file whose name begins with prefix.
func heads(prefix string, plant func(*record.Head)) func(*set) {
	return func(s *set) {
		for name, r := range s.records {
			if strings.HasPrefix(name, prefix) {
				plant(&r.Head)
			}
		}
		for name, sp := range s.speeds {
			if strings.HasPrefix(name, prefix) {
				plant(&sp.Head)
			}
		}
	}
}

func servers(prefix string, plant func(*record.Server)) func(*set) {
	return heads(prefix, func(h *record.Head) {
		for i := range h.Servers {
			plant(&h.Servers[i])
		}
	})
}

func inRecord(name string, plant func(*record.Record)) func(*set) {
	return func(s *set) { plant(s.records[name]) }
}

func inSpeed(name string, plant func(*record.Speed)) func(*set) {
	return func(s *set) { plant(s.speeds[name]) }
}

// problemsAre checks that each problem begins with its expected text, in this
// order, and that there is no other.
func problemsAre(t *testing.T, err error, want []string) {
	t.Helper()
	var got []string
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, one := range joined.Unwrap() {
			got = append(got, one.Error())
		}
	} else if err != nil {
		got = []string{err.Error()}
	}
	ok := len(got) == len(want)
	for i := range min(len(got), len(want)) {
		ok = ok && strings.HasPrefix(got[i], want[i])
	}
	if !ok {
		t.Errorf("got %d problems:\n%s\nwant %d:\n%s", len(got), strings.Join(got, "\n"), len(want), strings.Join(want, "\n"))
	}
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
	// Writing a big record is slow with the race detector, so an honest file is
	// made once and used again.
	for _, r := range s.results() {
		if r.kind == speed {
			continue
		}
		untouched := made(s.name, r.name)
		if reflect.DeepEqual(r.record, untouched.record) {
			put(r.name+".json", untouched.json)
		} else {
			put(r.name+".json", bytesOf(t, func(w io.Writer) error { return record.Write(w, r.record) }))
		}
		text := untouched.txt
		var sp result
		if price := s.speeds[r.format+"-speed"]; price != nil {
			sp.speed, sp.head = *price, price.Head
		}
		if !reflect.DeepEqual(r.record, untouched.record) || r.kind == one && !reflect.DeepEqual(sp.speed, *honestSpeed(s.name, r.format)) {
			// A table that cannot be made again stays as it was.
			if again, err := makeTable(r, sp); err == nil {
				text = again
			}
		}
		if edit := s.edit[r.name]; edit != nil {
			text = []byte(edit(string(text)))
		}
		put(r.name+".txt", text)
	}
	return dir
}

func bytesOf(t *testing.T, write func(io.Writer) error) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := write(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

type honestFile struct {
	record    record.Record
	json, txt []byte
}

var (
	madeLock  sync.Mutex
	madeFiles = map[string]honestFile{}
)

func made(folder, name string) honestFile {
	madeLock.Lock()
	defer madeLock.Unlock()
	key := folder + "/" + name
	if f, ok := madeFiles[key]; ok {
		return f
	}
	s := honest(folder)
	for _, r := range s.results() {
		if r.name != name {
			continue
		}
		var sp result
		if price := s.speeds[r.format+"-speed"]; price != nil {
			sp.speed, sp.head = *price, price.Head
		}
		var out bytes.Buffer
		text, err := makeTable(r, sp)
		if err := errors.Join(err, record.Write(&out, r.record)); err != nil {
			panic(err)
		}
		madeFiles[key] = honestFile{r.record, out.Bytes(), text}
	}
	return madeFiles[key]
}
