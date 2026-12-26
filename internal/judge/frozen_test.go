package judge_test

// Frozen verdicts: what the judge said, before milestone 5, about 2,000 texts of
// results files. Milestone 5 teaches the judge a second kind of server. For a file
// of llama.cpp no rule, limit or word may change on the way, and no file that was
// not read may count a row. This is the check of both.
//
// testdata/frozen.txt is written once, by the judge of that day, and never again.
// A new writing would take whatever the judge says then as right, and so agree
// with any judge, also a weaker one. When this test fails, the judge or the texts
// changed: put them back. -freeze writes only when the file is not there.
//
// The texts are made from fixed seeds (the other frozen_*_test.go files). A line
// holds the start of the text's sha256, so that other texts cannot pass in their
// place, and the sha256 of the rows.

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

var freeze = flag.Bool("freeze", false, "write testdata/frozen.txt; only when it is not there")

const (
	frozenPath = "testdata/frozen.txt"
	noRow      = "no row counts"
)

// verdict is what the judge says about one text.
type verdict struct {
	read  bool
	rows  []judge.Row
	price judge.Price
}

// judgeText reads the text as the kind of file it is and judges it.
func judgeText(speed bool, text []byte) verdict {
	if speed {
		s, err := record.ReadSpeed(bytes.NewReader(text))
		if err != nil {
			return verdict{}
		}
		return verdict{read: true, price: judge.Speed(s)}
	}
	r, err := record.Read(bytes.NewReader(text))
	if err != nil {
		return verdict{}
	}
	return verdict{read: true, rows: judge.Table(r)}
}

// judgeAll judges the texts side by side: with the race detector it takes a
// while. Each verdict has its own place, so the order stays.
func judgeAll(texts []frozenText) []verdict {
	all := make([]verdict, len(texts))
	var wait sync.WaitGroup
	workers := runtime.GOMAXPROCS(0)
	for w := range workers {
		wait.Go(func() {
			for i := w; i < len(texts); i += workers {
				all[i] = judgeText(texts[i].speed, texts[i].text)
			}
		})
	}
	wait.Wait()
	return all
}

func (v verdict) codes() []judge.Code {
	if v.rows == nil {
		return []judge.Code{v.price.Code}
	}
	var all []judge.Code
	for _, row := range v.rows {
		all = append(all, row.Code)
	}
	return all
}

func (v verdict) counts() bool { return v.read && slices.Contains(v.codes(), judge.Counts) }

// sum is the sha256 of the rows, or of the price.
func (v verdict) sum(t *testing.T) string {
	if !v.read {
		return noRow
	}
	var all []any
	for _, row := range v.rows {
		all = append(all, row)
	}
	if v.rows == nil {
		all = []any{v.price}
	}
	text := ""
	for _, one := range all {
		text += saidOnly(t, one) + "\n"
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
}

// saidOnly is a row or a price as JSON without the fields that are 0 or empty. A
// column that is added later then changes no sum while it says nothing, and does
// change one as soon as it holds something for a file of llama.cpp.
func saidOnly(t *testing.T, row any) string {
	data, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&fields); err != nil {
		t.Fatal(err)
	}
	for name, value := range fields {
		if value == nil || value == "" || value == false || value == json.Number("0") {
			delete(fields, name)
		}
	}
	data, err = json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestFrozenVerdicts(t *testing.T) {
	texts := frozenTexts(t)
	var got []string
	seen := map[judge.Code]int{}
	for i, v := range judgeAll(texts) {
		c := texts[i]
		if v.read {
			for _, code := range v.codes() {
				seen[code]++
			}
		}
		c.check(t, i, v)
		got = append(got, fmt.Sprintf("%04d %.16x %s", i, sha256.Sum256(c.text), v.sum(t)))
	}
	everyCodeCameUp(t, seen)
	if *freeze {
		writeOnce(t, got)
		return
	}
	compareWithFrozen(t, texts, got)
}

// check holds the text to what its maker says about it, apart from the file.
func (c frozenText) check(t *testing.T, i int, v verdict) {
	t.Helper()
	if c.want != anyCode {
		reached := v.read && slices.Contains(v.codes(), c.want)
		if c.want == judge.Counts {
			reached = v.read && !slices.ContainsFunc(v.codes(), func(code judge.Code) bool { return code != judge.Counts })
		}
		if !reached {
			t.Errorf("text %d, %s: read %v, codes %v, want %q: the rule is not reached, or its limit moved", i, c.name, v.read, v.codes(), c.want)
		}
	}
	if c.newFields {
		noRowCounts(t, i, c, v)
	}
}

func writeOnce(t *testing.T, lines []string) {
	t.Helper()
	if t.Failed() {
		t.Fatal("not written: the test failed")
	}
	file, err := os.OpenFile(frozenPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		t.Fatalf("the frozen verdicts are written once and never again: %v", err)
	}
	_, err = file.WriteString(strings.Join(lines, "\n") + "\n")
	if closed := file.Close(); err != nil || closed != nil {
		t.Fatalf("writing %s: %v, %v", frozenPath, err, closed)
	}
}

// compareWithFrozen wants every line as it was. One thing may differ: a text that
// was not read may be read now, when no row of it counts.
func compareWithFrozen(t *testing.T, texts []frozenText, got []string) {
	t.Helper()
	data, err := os.ReadFile(frozenPath)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(want) != len(got) {
		t.Fatalf("%d texts, %d frozen verdicts", len(got), len(want))
	}
	wrong := 0
	for i := range got {
		start, was, _ := strings.Cut(want[i][len("0000 "):], " ")
		now := got[i][len("0000 "+start+" "):]
		same := got[i] == want[i] ||
			was == noRow && strings.HasPrefix(got[i], want[i][:len("0000 "+start)]) && !judgeText(texts[i].speed, texts[i].text).counts()
		if !same {
			if wrong++; wrong <= 5 {
				t.Errorf("text %d, %s:\n now    %s %s\n frozen %s", i, texts[i].name, got[i][:21], now, want[i])
			}
		}
	}
	if wrong > 0 {
		t.Errorf("%d of %d verdicts differ from the frozen ones", wrong, len(got))
	}
}

// everyCodeCameUp fails when a rule was reached by no text.
func everyCodeCameUp(t *testing.T, seen map[judge.Code]int) {
	t.Helper()
	for _, code := range []judge.Code{judge.Counts, judge.ControlChanged, judge.Missing, judge.Stopped, judge.WrongLength,
		judge.OtherTraffic, judge.Cached, judge.Drafts, judge.Restarted, judge.NoSettings, judge.NotAlone, judge.NotTogether,
		judge.PushedOut, judge.NotPushedOut, judge.PushedTooEarly, judge.NotKilled, judge.KilledTooLate, judge.StillAnswers,
		judge.SameStart, judge.LostToken, judge.Rounds, judge.TooNoisy} {
		t.Logf("%-16q %d times", code, seen[code])
		if seen[code] == 0 {
			t.Errorf("no text came to the code %q", code)
		}
	}
}
