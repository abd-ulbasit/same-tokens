package judge_test

// The new fields filled exactly as our engine would fill them. A rule that looks
// whether a field is well formed, and forgets to ask which server the file
// speaks of, would count these files of llama.cpp.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// ourFields are the new fields, by type and name. "Answer" is every answer, the
// second half of a kill too; "Rest" is that half alone.
var ourFields = []string{"Head.Speaks", "Head.Unsaid", "Server.Broken", "Counters.Counted",
	"Answer.Scores", "Answer.Start", "Kill.Scores", "Kill.Marked"}

// An engineFile is one honest file of llama.cpp and what is written into it.
type engineFile struct {
	speed  bool
	table  record.Record
	rounds record.Speed
}

// answerAt is an answer of the file, in the order of the text.
type answerAt struct {
	tokens []int
	mark   string
	rest   bool
}

// runs are the runs and the kills of the file, in the order of the text. A kill
// is given as the run of its second half.
func (f *engineFile) runs() (all []record.Run, kills []record.Kill) {
	if f.speed {
		for _, round := range f.rounds.Rounds {
			all = append(all, round.Run)
		}
		return all, nil
	}
	all = slices.Clone(f.table.Runs)
	for _, k := range f.table.Kills {
		all = append(all, record.Run{Before: k.Before, After: k.After, Answers: []record.Answer{k.Rest}})
	}
	return all, f.table.Kills
}

func (f *engineFile) answers() (all []answerAt) {
	runs, kills := f.runs()
	for i, run := range runs {
		for _, a := range run.Answers {
			all = append(all, answerAt{a.Tokens, run.Before.Start, i >= len(runs)-len(kills)})
		}
	}
	return all
}

// fingerprints are one of 16 small hex digits for each token, the same for the
// same token.
func fingerprints(tokens []int) string {
	var all []string
	for _, t := range tokens {
		all = append(all, fmt.Sprintf(`"%016x"`, uint64(t+1)*0x9e3779b97f4a7c15))
	}
	return "[" + strings.Join(all, ",") + "]"
}

// counted are the engine's own counts: 0 before, for a new engine, and after it
// every question, and every token once but for the last of each answer.
func (f *engineFile) counted() (all []string) {
	runs, _ := f.runs()
	for _, run := range runs {
		rows := -len(run.Answers)
		for _, a := range run.Answers {
			rows += len(a.Sent) + len(a.Tokens)
		}
		// What a push-out made the engine calculate again.
		if run.Situation == record.LowMemory {
			rows += int(run.After.Pushed-run.Before.Pushed)*len(run.Answers[0].Sent) + 20
		}
		all = append(all, `{"Asked":0,"Rows":0}`, fmt.Sprintf(`{"Asked":%d,"Rows":%d}`, len(run.Answers), rows))
	}
	return all
}

// values are what one new field holds, one for each place it has in the text, in
// their order. "" leaves a place empty.
func (f *engineFile) values(field string) (all []string) {
	_, kills := f.runs()
	switch field {
	case "Head.Speaks":
		return []string{`"engine"`}
	case "Head.Unsaid":
		return []string{`["` + strings.Join(allUnsaid, `","`) + `"]`}
	case "Server.Broken":
		head := f.table.Head
		if f.speed {
			head = f.rounds.Head
		}
		return slices.Repeat([]string{`"rule 1"`}, len(head.Servers))
	case "Counters.Counted":
		return f.counted()
	case "Kill.Scores":
		for _, k := range kills {
			all = append(all, fingerprints(k.Received))
		}
	case "Kill.Marked":
		for _, k := range kills {
			all = append(all, `"`+k.Start+`"`)
		}
	}
	for _, a := range f.answers() {
		switch {
		case field == "Answer.Scores" || field == "Rest.Scores" && a.rest:
			all = append(all, fingerprints(a.tokens))
		case field == "Answer.Start" || field == "Rest.Start" && a.rest:
			all = append(all, `"`+a.mark+`"`)
		case strings.HasPrefix(field, "Rest."):
			all = append(all, "")
		}
	}
	return all
}

// write writes the field into the text of the file, each value in its place.
func (m *maker) write(f *engineFile, text, field string) string {
	_, key, _ := strings.Cut(field, ".")
	i := slices.IndexFunc(newFields, func(n newField) bool {
		return n.key == key && n.inKill == strings.HasPrefix(field, "Kill.")
	})
	places := newFields[i].after.FindAllStringSubmatchIndex(text, -1)
	values := f.values(field)
	if len(places) != len(values) || len(places) == 0 {
		m.t.Fatalf("%s: %d places and %d values", field, len(places), len(values))
	}
	for at, place := range slices.Backward(places) {
		if values[at] != "" {
			text = text[:place[3]] + `,"` + key + `":` + values[at] + text[place[3]:]
		}
	}
	return text
}

// unsay puts 0 or false where Unsaid says that the server does not say it.
func unsay(f *engineFile) {
	clear := func(run *record.Run) {
		for _, c := range []*record.Counters{&run.Before, &run.After} {
			c.Cached, c.Lost, c.Drafts = 0, 0, 0
		}
	}
	servers := f.table.Servers
	if f.speed {
		servers = f.rounds.Servers
		for i := range f.rounds.Rounds {
			clear(&f.rounds.Rounds[i].Run)
		}
	}
	for i := range f.table.Runs {
		clear(&f.table.Runs[i])
	}
	for i := range f.table.Kills {
		k := &f.table.Kills[i]
		k.Before.Cached, k.Before.Lost, k.After.Cached, k.After.Lost = 0, 0, 0, 0
	}
	for i := range servers {
		servers[i].LargestStep, servers[i].SharedMemory, servers[i].Streams = 0, false, 0
	}
}

// asEngineCounts gives a table file the old numbers of an engine too: every
// server is new, so every counter starts at 0, and a call is a step.
func asEngineCounts(f *engineFile) {
	zero := func(before, after *record.Counters) {
		*after = record.Counters{Start: before.Start, Calls: after.Calls - before.Calls, Read: after.Read - before.Read,
			Written: after.Written - before.Written, Pushed: after.Pushed - before.Pushed}
		*before = record.Counters{Start: before.Start}
	}
	for i := range f.table.Runs {
		zero(&f.table.Runs[i].Before, &f.table.Runs[i].After)
	}
	for i := range f.table.Kills {
		zero(&f.table.Kills[i].Before, &f.table.Kills[i].After)
	}
}

// engineText adds one honest file of llama.cpp with these fields.
func (m *maker) engineText(name string, speed, engineNumbers bool, fields []string) {
	d := newDraw(len(m.texts))
	f := &engineFile{speed: speed}
	if speed {
		f.rounds = d.honestSpeed()
	} else {
		f.table = d.honest()
	}
	if engineNumbers {
		asEngineCounts(f)
	}
	if slices.Contains(fields, "Head.Unsaid") {
		unsay(f)
	}
	var text string
	if speed {
		text = string(m.writtenSpeed(f.rounds))
	} else {
		text = string(m.written(f.table))
	}
	// The head last: each of its two fields looks for what stands before it.
	for _, field := range slices.Backward(fields) {
		if !strings.HasPrefix(field, "Head.") {
			text = m.write(f, text, field)
		}
	}
	for _, field := range fields {
		if strings.HasPrefix(field, "Head.") {
			text = m.write(f, text, field)
		}
	}
	m.add(frozenText{name: name, speed: speed, want: anyCode, newFields: true, text: []byte(text)})
}

// asTheEngine makes every new field alone and in pairs, those of a second half
// alone, and all of them with only Speaks missing.
func (m *maker) asTheEngine() {
	var sets [][]string
	for i, a := range ourFields {
		sets = append(sets, []string{a})
		for _, b := range ourFields[i+1:] {
			sets = append(sets, []string{a, b})
		}
	}
	sets = append(sets, []string{"Rest.Scores"}, []string{"Rest.Start"}, []string{"Rest.Scores", "Rest.Start"})
	for _, set := range sets {
		name := "as the engine: " + strings.Join(set, " and ")
		m.engineText(name, false, false, set)
		if !slices.ContainsFunc(set, func(f string) bool { return strings.HasPrefix(f, "Kill.") || strings.HasPrefix(f, "Rest.") }) {
			m.engineText(name, true, false, set)
		}
	}
	// Broken is "" on the safe path, and then not in the file.
	safe := []string{"Head.Unsaid", "Counters.Counted", "Answer.Scores", "Answer.Start", "Kill.Scores", "Kill.Marked"}
	for _, fields := range [][]string{safe, append(slices.Clone(safe), "Server.Broken")} {
		name := fmt.Sprintf("as the engine: %d fields, only Speaks missing", len(fields))
		m.engineText(name, false, false, fields)
		m.engineText(name+", its numbers too", false, true, fields)
		m.engineText(name, true, false, slices.DeleteFunc(slices.Clone(fields), func(f string) bool { return strings.HasPrefix(f, "Kill.") }))
	}
}
