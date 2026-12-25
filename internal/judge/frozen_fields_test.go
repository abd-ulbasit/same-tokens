package judge_test

// The fields of milestone 5 (docs/milestones/5-interfaces.md, "Rules for our
// engine"). Go has no such fields yet, so they are written into the text of a
// file. A file of llama.cpp that has one may count no row, today or later.

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

var allUnsaid = []string{"Cached", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"}

// unsaidLists are what Unsaid is filled with: each name, two that matter, all.
var unsaidLists = []string{`["Cached"]`, `["Lost"]`, `["Drafts"]`, `["LargestStep"]`, `["SharedMemory"]`, `["Streams"]`,
	`["Cached","Drafts"]`, `["Cached","Lost","Drafts","LargestStep","SharedMemory","Streams"]`}

var speaks = []string{`"engine"`, `"vllm"`, `"llama.cpp"`, `"other"`}

// A newField is written behind what the text has, as the design puts it at the end
// of its type: in every place of its kind, or in one.
type newField struct {
	key    string
	inKill bool // a speed file has no kills
	after  *regexp.Regexp
	values []string
}

var newFields = []newField{
	// The head ends before the runs or the rounds.
	{key: "Speaks", after: regexp.MustCompile(`(\]),\n"(Cuts|Rounds)":`), values: speaks},
	{key: "Unsaid", after: regexp.MustCompile(`(\]|"Speaks":"[^"]*"),\n"(?:Cuts|Rounds)":`), values: unsaidLists},
	{key: "Broken", after: regexp.MustCompile(`("Streams":\d+)`), values: []string{`"rule 1"`, `"other"`}},
	{key: "Counted", after: regexp.MustCompile(`("Drafts":\d+)`), values: []string{`{"Asked":0,"Rows":0}`, `{"Asked":3,"Rows":40}`}},
	{key: "Scores", after: regexp.MustCompile(`("Tokens":\[[\d,]*\],"Cached":\d+)`),
		values: []string{`["0123456789abcdef"]`, `["short"]`}},
	{key: "Start", after: regexp.MustCompile(`("Tokens":\[[\d,]*\],"Cached":\d+)`), values: []string{`"s0"`, `"another"`}},
	{key: "Scores", inKill: true, after: regexp.MustCompile(`(\},"Problem":"[^"]*")`),
		values: []string{`["0123456789abcdef"]`}},
	{key: "Marked", inKill: true, after: regexp.MustCompile(`(\},"Problem":"[^"]*")`), values: []string{`"k1-2"`, `"another"`}},
}

// The design leaves one pair out: "vllm" with exactly the Unsaid of vLLM, which
// is an honest file of vLLM later. Which list that is, is not fixed. It cannot
// hold "Cached", which vLLM counts, and it holds "Lost", which it has no counter
// for. So "vllm" stands here only beside lists that cannot be it.
func maybeHonestVLLM(speaksAs, unsaid string) bool {
	return speaksAs == `"vllm"` && strings.Contains(unsaid, `"Lost"`) && !strings.Contains(unsaid, `"Cached"`)
}

// put writes the field into the text. It reports false when the text has no place.
func (f newField) put(rng *rand.Rand, text, value string, everywhere bool) (string, bool) {
	places := f.after.FindAllStringSubmatchIndex(text, -1)
	if len(places) == 0 {
		return text, false
	}
	if !everywhere {
		places = places[rng.IntN(len(places)):][:1]
	}
	for _, place := range slices.Backward(places) {
		end := place[3] // the end of what is in brackets
		text = text[:end] + `,"` + f.key + `":` + value + text[end:]
	}
	return text, true
}

// withFields writes an honest or a spoiled file and then the fields into it.
// values[i] "" takes one of the values of the field at random.
func (m *maker) withFields(name string, speed, spoiled, everywhere bool, base frozenBase, fields []int, values []string) {
	d := newDraw(len(m.texts))
	var text string
	if speed {
		s := d.honestSpeed()
		if spoiled {
			base.speed(d, &s)
		}
		text = string(m.writtenSpeed(s))
	} else {
		r := d.honest()
		if spoiled {
			base.table(d, &r)
		}
		text = string(m.written(r))
	}
	chosen := slices.Clone(values)
	for i, f := range fields {
		if chosen[i] == "" {
			chosen[i] = newFields[f].values[d.rng.IntN(len(newFields[f].values))]
		}
	}
	if len(fields) == 2 && newFields[fields[0]].key == "Speaks" && newFields[fields[1]].key == "Unsaid" &&
		maybeHonestVLLM(chosen[0], chosen[1]) {
		chosen[1] = `["Cached","Drafts"]`
	}
	for i, f := range fields {
		var found bool
		if text, found = newFields[f].put(d.rng, text, chosen[i], everywhere); !found {
			if speed && newFields[f].inKill || spoiled {
				return // no such place in this file
			}
			m.t.Fatalf("%s: no place for %s", name, newFields[f].key)
		}
	}
	m.add(frozenText{name: name, speed: speed, want: anyCode, newFields: true, text: []byte(text)})
}

// frozenBase spoils a file before the new fields are written into it.
type frozenBase struct {
	table func(d *draw, r *record.Record)
	speed func(d *draw, s *record.Speed)
}

// cacheUsed is a file in which every answer came partly from a cache.
var cacheUsed = frozenBase{
	table: func(_ *draw, r *record.Record) {
		for i := range r.Runs {
			useCache(&r.Runs[i])
		}
		for i := range r.Kills {
			k := &r.Kills[i]
			k.Cached, k.Rest.Cached = 1, 1
			k.After.Cached++
		}
	},
	speed: func(_ *draw, s *record.Speed) {
		for i := range s.Rounds {
			useCache(&s.Rounds[i].Run)
		}
	},
}

func useCache(run *record.Run) {
	for i := range run.Answers {
		run.Answers[i].Cached = 1
	}
	run.After.Cached += int64(len(run.Answers))
}

// pick is one case of the rules, without one that takes something out: the field
// must find its place.
func pick(rng *rand.Rand, table []tableCase, speed []speedCase) frozenBase {
	t, s := two(rng, table)[0], two(rng, speed)[0]
	for t.removes || t.shape != nil {
		t = table[rng.IntN(len(table))]
	}
	for s.removes {
		s = speed[rng.IntN(len(speed))]
	}
	return frozenBase{table: t.spoil, speed: s.spoil}
}

// newFields puts each new field, alone and in pairs, into honest and into spoiled
// files of both kinds, then every Unsaid beside every name of a server, and
// beside a cache that was used.
func (m *maker) newFields(table []tableCase, speed []speedCase) {
	var sets [][]int
	for i := range newFields {
		sets = append(sets, []int{i})
		for j := i + 1; j < len(newFields); j++ {
			sets = append(sets, []int{i, j})
		}
	}
	for _, everywhere := range []bool{true, false} {
		for _, set := range sets {
			name := newFields[set[0]].key
			if len(set) == 2 {
				name += " and " + newFields[set[1]].key
			}
			for _, isSpeed := range []bool{false, true} {
				if isSpeed && slices.ContainsFunc(set, func(f int) bool { return newFields[f].inKill }) {
					continue
				}
				values := make([]string, len(set))
				m.withFields("honest with "+name, isSpeed, false, everywhere, frozenBase{}, set, values)
				rng := rand.New(rand.NewPCG(frozenSeed+1, uint64(len(m.texts))))
				m.withFields("spoiled with "+name, isSpeed, true, everywhere, pick(rng, table, speed), set, values)
			}
		}
	}
	for _, isSpeed := range []bool{false, true} {
		for _, unsaid := range unsaidLists {
			m.withFields("Unsaid "+unsaid, isSpeed, false, true, frozenBase{}, []int{1}, []string{unsaid})
			m.withFields("a cache used, Unsaid "+unsaid, isSpeed, true, true, cacheUsed, []int{1}, []string{unsaid})
			for _, as := range speaks {
				if !maybeHonestVLLM(as, unsaid) {
					name := "Speaks " + as + " and Unsaid " + unsaid
					m.withFields(name, isSpeed, false, true, frozenBase{}, []int{0, 1}, []string{as, unsaid})
					m.withFields("a cache used, "+name, isSpeed, true, true, cacheUsed, []int{0, 1}, []string{as, unsaid})
				}
			}
		}
	}
}

// noRowCounts holds a text with a new field. It is judged as it stands, and also
// as the record would write it once it has the field: a reader takes only its own
// order of keys and its own line breaks, and those are not known today.
func noRowCounts(t *testing.T, i int, c frozenText, v verdict) {
	t.Helper()
	if v.counts() {
		t.Errorf("text %d, %s: a file with a field of milestone 5 counts a row: %v", i, c.name, v.codes())
	}
	var (
		written bytes.Buffer
		err     error
	)
	if c.speed {
		var s record.Speed
		if err = json.Unmarshal(c.text, &s); err == nil {
			err = record.WriteSpeed(&written, s)
		}
	} else {
		var r record.Record
		if err = json.Unmarshal(c.text, &r); err == nil {
			err = record.Write(&written, r)
		}
	}
	var mistyped *json.UnmarshalTypeError
	if errors.As(err, &mistyped) {
		t.Errorf("text %d, %s: a new field has another type than in the design: %v", i, c.name, err)
	}
	// A field that the record lacks is gone now, and one that may not be written
	// gives no text: neither says anything.
	for _, key := range []string{"Speaks", "Unsaid", "Broken", "Counted", "Asked", "Rows", "Scores", "Start", "Marked"} {
		if bytes.Count(written.Bytes(), []byte(`"`+key+`":`)) != bytes.Count(c.text, []byte(`"`+key+`":`)) {
			return
		}
	}
	if judgeText(c.speed, written.Bytes()).counts() {
		t.Errorf("text %d, %s: written as the record writes it, a file with a field of milestone 5 counts a row", i, c.name)
	}
}
