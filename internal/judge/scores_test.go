package judge

import (
	"bytes"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

const otherPrint = "ffffffffffffffff"

// Every answer of every run of our engine, and both halves of a kill, have one
// fingerprint of 16 small hex digits for each token.
func TestEngineFingerprintsWanted(t *testing.T) {
	spoils := map[string]func(s []string) []string{
		"none":       func([]string) []string { return nil },
		"one fewer":  func(s []string) []string { return s[1:] },
		"one more":   func(s []string) []string { return append(s, otherPrint) },
		"15 digits":  func(s []string) []string { s[0] = otherPrint[1:]; return s },
		"17 digits":  func(s []string) []string { s[len(s)-1] = otherPrint + "f"; return s },
		"a capital":  func(s []string) []string { s[0] = "000000000000000A"; return s },
		"no digit":   func(s []string) []string { s[0] = "000000000000000g"; return s },
		"left empty": func(s []string) []string { s[0] = ""; return s },
	}
	for name, spoil := range spoils {
		run := func(i int, c ruleCase) ruleCase {
			c.name, c.spoil = name, func(r *record.Record) {
				a := &r.Runs[i].Answers[1]
				a.Scores = spoil(a.Scores)
			}
			return c
		}
		check(t, engineHonest, []ruleCase{
			run(iAlone, ruleCase{every: NoScores}),
			run(iAgain, ruleCase{every: NoScores, control: true}),
			run(iFirst, ruleCase{refused: one(first, NoScores)}),
			run(iLow, ruleCase{refused: one(low, NoScores)}),
			run(iFinished4, ruleCase{refused: one(finished, NoScores)}),
			{name: name + ": before the kill", spoil: func(r *record.Record) {
				r.Kills[3].Scores = spoil(r.Kills[3].Scores)
			}, refused: one(killed, NoScores)},
			{name: name + ": after the kill", spoil: func(r *record.Record) {
				r.Kills[3].Rest.Scores = spoil(r.Kills[3].Rest.Scores)
			}, refused: one(killed, NoScores)},
		})
	}
}

// Lists left out of every answer would compare as equal.
func TestEngineNoFingerprintsAtAll(t *testing.T) {
	check(t, engineHonest, []ruleCase{{name: "none in any run", spoil: func(r *record.Record) {
		for i := range r.Runs {
			for q := range r.Runs[i].Answers {
				r.Runs[i].Answers[q].Scores = nil
			}
		}
	}, every: NoScores}})
}

// scored is what one row says about tokens and fingerprints.
type scored struct{ compared, changed, other, first, last int }

func wantScored(t *testing.T, name string, r record.Record, row string, want scored) {
	t.Helper()
	rows := Table(r)
	if got := refusals(t, rows); len(got) != 0 {
		t.Errorf("%s: refused %v", name, got)
		return
	}
	found := rows[slices.Index(labels(rows), row)]
	got := scored{found.Compared, found.Changed, found.OtherScores, found.ScoresFirst, found.ScoresLast}
	if got != want {
		t.Errorf("%s: %+v, want %+v", name, got, want)
	}
}

// Positions count from 1 in the whole answer, also after a cut.
func TestOtherScores(t *testing.T) {
	answers := func(run, q, at int) func(r *record.Record) {
		return func(r *record.Record) { r.Runs[run].Answers[q].Scores[at] = otherPrint }
	}
	before := func(at int) func(r *record.Record) {
		return func(r *record.Record) { r.Kills[3].Scores[at] = otherPrint }
	}
	type spoils = []func(*record.Record)
	for name, c := range map[string]struct {
		row   string
		spoil spoils
		want  scored
	}{
		"one":                  {first, spoils{answers(iFirst, 0, 4)}, scored{24, 0, 1, 5, 5}},
		"twice in one answer":  {first, spoils{answers(iFirst, 0, 6), answers(iFirst, 0, 4)}, scored{24, 0, 1, 5, 5}},
		"two, the later first": {first, spoils{answers(iFirst, 0, 6), answers(iFirst, 1, 1)}, scored{24, 0, 2, 2, 7}},
		"too little memory":    {low, spoils{answers(iLow, 2, 7)}, scored{24, 0, 1, 8, 8}},
		"after a cut":          {finished, spoils{answers(iFinished4, 0, 0)}, scored{12, 0, 1, 5, 5}},
		"first of a kill":      {killed, spoils{before(0)}, scored{24, 0, 1, 1, 1}},
		"last before the cut":  {killed, spoils{before(3)}, scored{24, 0, 1, 4, 4}},
		// What arrived beyond the cut is not compared, as its token is not.
		"beyond the cut": {killed, spoils{before(4)}, scored{24, 0, 0, 0, 0}},
		"after the kill": {killed, spoils{func(r *record.Record) { r.Kills[3].Rest.Scores[0] = otherPrint }},
			scored{24, 0, 1, 5, 5}},
	} {
		r := engineHonest()
		for _, spoil := range c.spoil {
			spoil(&r)
		}
		wantScored(t, name, r, c.row, c.want)
	}
}

// At temperature 0 a token is chosen from its scores alone. So wherever the
// token differs, the fingerprint of that same place must differ too.
func TestContradiction(t *testing.T) {
	// token and score change the answer to question 1 of a run at a position
	// from 0, in the run's own list.
	token := func(run, at int) func(r *record.Record) {
		return func(r *record.Record) { r.Runs[run].Answers[0].Tokens[at]++ }
	}
	score := func(run, at int) func(r *record.Record) {
		return func(r *record.Record) { r.Runs[run].Answers[0].Scores[at] = otherPrint }
	}
	all := func(spoils ...func(r *record.Record)) func(r *record.Record) {
		return func(r *record.Record) {
			for _, spoil := range spoils {
				spoil(r)
			}
		}
	}
	row := one(first, Contradiction)
	check(t, engineHonest, []ruleCase{
		{name: "a token alone", spoil: token(iFirst, 3), refused: row},
		{name: "its scores at it", spoil: all(token(iFirst, 3), score(iFirst, 3))},
		{name: "its scores one earlier", spoil: all(token(iFirst, 3), score(iFirst, 2)), refused: row},
		{name: "its scores one later", spoil: all(token(iFirst, 3), score(iFirst, 4)), refused: row},
		{name: "the first token", spoil: all(token(iFirst, 0), score(iFirst, 0))},
		{name: "the last token alone", spoil: all(score(iFirst, 0), token(iFirst, 7)), refused: row},
		{name: "the last token and its scores", spoil: all(token(iFirst, 7), score(iFirst, 7))},
		{name: "a second token without", spoil: all(token(iFirst, 3), score(iFirst, 3), token(iFirst, 5)), refused: row},
		{name: "a second token with", spoil: all(token(iFirst, 3), score(iFirst, 3), token(iFirst, 5), score(iFirst, 5))},
		// The first answer is in order, the last is not.
		{name: "one answer of two", spoil: all(score(iFirst, 0),
			func(r *record.Record) { r.Runs[iFirst].Answers[2].Tokens[5]++ }), refused: row},
		{name: "after a cut", spoil: all(token(iFinished4, 1), score(iFinished4, 0)), refused: one(finished, Contradiction)},
		{name: "after a cut, at it", spoil: all(token(iFinished4, 1), score(iFinished4, 1))},
		{name: "before a kill", spoil: func(r *record.Record) {
			k := &r.Kills[3]
			k.Received[1]++
			k.Rest.Sent[len(k.Rest.Sent)-3]++ // the same token, sent on
		}, refused: one(killed, Contradiction)},
		{name: "before a kill, with its scores", spoil: func(r *record.Record) {
			k := &r.Kills[3]
			k.Received[1]++
			k.Rest.Sent[len(k.Rest.Sent)-3]++
			k.Scores[1] = otherPrint
		}},
		{name: "in alone, again", spoil: token(iAgain, 3), every: Contradiction, control: true},
	})
}

// "alone, again" must give the same tokens and the same fingerprints.
func TestControlFingerprints(t *testing.T) {
	r := engineHonest()
	r.Runs[iAgain].Answers[1].Scores[2] = otherPrint
	rows := Table(r)
	for _, row := range rows {
		if row != (Row{Name: row.Name, Cut: row.Cut, Run: row.Run, Asked: 3, Code: ControlChanged, Refused: row.Refused}) {
			t.Errorf("%+v", row)
		}
	}
	if len(rows) != len(expected) {
		t.Errorf("rows %v", labels(rows))
	}
	// With another token as well, the tokens are named.
	r.Runs[iAgain].Answers[1].Tokens[2] = 1
	if got := Table(r)[0]; got.Code != ControlChanged || !strings.Contains(got.Refused, "1 of 3 answers changed") {
		t.Errorf("%+v", got)
	}
}

// A server that gives no fingerprints has none to compare: a table must be able
// to say that, and not "0 differ".
func TestLlamaComparesNoFingerprints(t *testing.T) {
	for _, row := range Table(honest()) {
		if row.Compared != 0 || row.OtherScores != 0 || row.ScoresFirst != 0 || row.ScoresLast != 0 {
			t.Errorf("%+v", row)
		}
	}
	// The record refuses such a file. The judge does too, whoever made the value.
	withOne := func(run int) func(r *record.Record) {
		return func(r *record.Record) { r.Runs[run].Answers[0].Scores = []string{otherPrint} }
	}
	// The words, for one of them.
	r := honest()
	r.Runs[iFirst].Answers[1].Scores = []string{otherPrint}
	const want = "question 2: 1 fingerprints where there must be 0"
	if got := Table(r)[1].Refused; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	check(t, honest, []ruleCase{
		{name: "in alone", spoil: withOne(iAlone), every: NoScores, control: true},
		{name: "in alone, again", spoil: withOne(iAgain), every: NoScores, control: true},
		{name: "in a run", spoil: withOne(iFirst), refused: one(first, NoScores)},
		{name: "a whole list", spoil: func(r *record.Record) { r.Runs[iLow].Answers[2].Scores = prints(3, 0) },
			refused: one(low, NoScores)},
		{name: "before a kill", spoil: func(r *record.Record) { r.Kills[3].Scores = []string{otherPrint} },
			refused: one(killed, NoScores)},
		{name: "after a kill", spoil: func(r *record.Record) { r.Kills[3].Rest.Scores = []string{otherPrint} },
			refused: one(killed, NoScores)},
	})
}

// through writes a record to the file it would be and reads it back.
func through(r record.Record) (record.Record, error) {
	var file bytes.Buffer
	if err := record.Write(&file, r); err != nil {
		return record.Record{}, err
	}
	return record.Read(&file)
}

func TestEngineThroughAFile(t *testing.T) {
	r, err := through(engineHonest())
	if err != nil || !reflect.DeepEqual(r, engineHonest()) {
		t.Fatalf("read back %+v, %v", r, err)
	}
	if rows := Table(r); len(refusals(t, rows)) != 0 || !slices.Equal(rows, Table(engineHonest())) {
		t.Errorf("%+v", rows)
	}
}

// A file of our engine that lacks one of the new fields: every row that needs it
// is refused. Without Speaks the record refuses the file; for the others the
// judge refuses the rows.
func TestEngineFileWithoutAField(t *testing.T) {
	answers := func(spoil func(a *record.Answer)) func(r *record.Record) {
		return func(r *record.Record) {
			for q := range r.Runs[iFirst].Answers {
				spoil(&r.Runs[iFirst].Answers[q])
			}
		}
	}
	every := map[string]Code{record.Alone: NotSaid}
	for _, name := range expected {
		every[name] = NotSaid
	}
	for field, c := range map[string]struct {
		spoil func(r *record.Record)
		want  map[string]Code
	}{
		"Unsaid": {func(r *record.Record) { r.Unsaid = nil }, func() map[string]Code {
			all := maps.Clone(every)
			delete(all, record.Alone)
			return all
		}()},
		"Counted":       {func(r *record.Record) { r.Runs[iFirst].After.Counted = nil }, one(first, NotSaid)},
		"Answer.Scores": {answers(func(a *record.Answer) { a.Scores = nil }), one(first, NoScores)},
		"Answer.Start":  {answers(func(a *record.Answer) { a.Start = "" }), one(first, OtherEngine)},
		"Kill.Scores":   {func(r *record.Record) { r.Kills[3].Scores = nil }, one(killed, NoScores)},
		"Kill.Marked":   {func(r *record.Record) { r.Kills[3].Marked = "" }, one(killed, OtherEngine)},
		// One server of a fast table that no longer says so.
		"Broken": {func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Broken, r.Servers[i].Info = "rule 1", r.Servers[i].Info+" broken=1"
			}
			server(r, iFirst).Broken = ""
		}, one(first, NoSettings)},
	} {
		r := engineHonest()
		c.spoil(&r)
		got, err := through(r)
		if err != nil {
			t.Errorf("%s: %v", field, err)
			continue
		}
		if refused := refusals(t, Table(got)); !maps.Equal(refused, c.want) {
			t.Errorf("%s: refused %v, want %v", field, refused, c.want)
		}
	}
	r := engineHonest()
	r.Speaks = ""
	if _, err := through(r); err == nil {
		t.Error("a file with the fields and no Speaks was written")
	}
}

// What an engine says of the rule it breaks stands in two places, and both must
// say the same. Every server of the file is changed, so none differs from the
// one that answered alone. A file from which both words are gone reads as the
// safe path: only the gate, which asks for each table's path, can see that.
func TestEngineSaysItsPathTwice(t *testing.T) {
	every := func(broken, info, build string) func(r *record.Record) {
		return func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Broken, r.Servers[i].Info, r.Servers[i].Build = broken, info, build
			}
		}
	}
	for name, c := range map[string]struct {
		broken, info, build string
		want                Code
	}{
		"safe":                    {"", "conditions program=x system=y", "program=x system=y", Counts},
		"rule 1":                  {"rule 1", "conditions program=x system=y broken=1", "program=x system=y", Counts},
		"rule 4":                  {"rule 4", "conditions program=x system=y broken=4", "program=x system=y", Counts},
		"the word taken away":     {"", "conditions program=x system=y broken=1", "program=x system=y", NoSettings},
		"another word":            {"nonsense", "conditions program=x system=y", "program=x system=y", NoSettings},
		"a rule without its mark": {"rule 1", "conditions program=x system=y", "program=x system=y", NoSettings},
		"the mark of another":     {"rule 1", "conditions program=x system=y broken=4", "program=x system=y", NoSettings},
		"the mark not at the end": {"rule 1", "conditions program=x system=y broken=1 more", "program=x system=y", NoSettings},
		"two marks":               {"rule 1", "conditions program=x system=y broken=4 broken=1", "program=x system=y", NoSettings},
		"no conditions":           {"", "", "program=x system=y", NoSettings},
		"no build":                {"", "conditions program=x system=y", "", NoSettings},
		"a build of spaces":       {"", "conditions program=x system=y", "  ", NoSettings},
		// Every word of the build stands in the conditions, as a whole word.
		"words in another order": {"", "conditions program=x system=y", "system=y program=x", Counts},
		"another program":        {"", "conditions program=x system=y", "program=OTHER system=y", NoSettings},
		"another system":         {"", "conditions program=x system=y", "program=x system=z", NoSettings},
		"the start of a word":    {"", "conditions program=xx system=y", "program=x system=y", NoSettings},
		"the end of a word":      {"", "conditions aprogram=x system=y", "program=x system=y", NoSettings},
	} {
		c2 := ruleCase{name: name, spoil: every(c.broken, c.info, c.build), every: c.want}
		check(t, engineHonest, []ruleCase{c2})
	}
}

// Two rules fail, and the one that comes first gives the code.
func TestEngineFingerprintOrder(t *testing.T) {
	check(t, engineHonest, []ruleCase{
		{name: "no fingerprints and a server that is not listed", spoil: func(r *record.Record) {
			x := &r.Runs[iFirst]
			x.Before.Start, x.After.Start, x.Answers[0].Scores = "gone", "gone", nil
		}, refused: one(first, NoScores)},
		{name: "no fingerprints before a kill of an engine that had answered", spoil: func(r *record.Record) {
			r.Kills[3].Scores, r.Runs[iFinished4].Answers[0].Start = nil, "e3"
		}, refused: map[string]Code{killed: NoScores, finished: OtherEngine}},
	})
}

// "fingerprinted" stands before compare. Should it ever let a list through that
// lacks one, that must not read as compared.
func TestCompareWantsEveryFingerprint(t *testing.T) {
	alone := engineHonest().Runs[iAlone].Answers
	b := base{record: engineHonest(), kind: kinds["engine"], alone: alone}
	for name, c := range map[string]struct {
		prints, from int
		want         Code
	}{
		"all": {length, 0, Counts}, "one fewer": {length - 1, 0, NoScores},
		"those after a cut": {length - 4, 4, Counts}, "all after a cut": {length, 4, NoScores},
	} {
		answers := slices.Clone(alone)
		answers[1].Scores = answers[1].Scores[length-c.prints:]
		for i := range answers {
			if i != 1 {
				answers[i].Scores = answers[i].Scores[c.from:]
			}
		}
		var row Row
		why := b.compare(&row, answers, c.from)
		got := Counts
		if why != nil {
			got = why.code
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
