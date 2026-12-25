package wire

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const question = `{"tokens":[19556,28,339],"length":3,"temperature":0.8,"seed":7}`

// swap changes one place of a good text, which must hold it.
func swap(t *testing.T, text, old, new string) string {
	t.Helper()
	if !strings.Contains(text, old) {
		t.Fatalf("%q is not in %s", old, text)
	}
	return strings.Replace(text, old, new, 1)
}

func wantError(t *testing.T, err error, says string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), says) {
		t.Errorf("got error %v, want one that says %q", err, says)
	}
}

func TestQuestionTaken(t *testing.T) {
	got, err := ReadQuestion(strings.NewReader(question))
	if err != nil {
		t.Fatal(err)
	}
	want := Question{Tokens: []int{19556, 28, 339}, Length: 3, Temperature: 0.8, Seed: 7}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// The largest seed, a seed at temperature 0, and -0, which == takes for 0.
	// What only a model can judge is taken here: schedule.Fits refuses it.
	for _, text := range []string{
		`{"tokens":[],"length":0,"temperature":0,"seed":18446744073709551615}`,
		swap(t, question, `0.8`, `-0`),
		swap(t, question, `[19556,28,339]`, `[-1]`),
		swap(t, question, `"length":3`, `"length":-3`),
	} {
		if _, err := ReadQuestion(strings.NewReader(text)); err != nil {
			t.Errorf("%s: %v", text, err)
		}
	}
}

func TestQuestionRefused(t *testing.T) {
	const bad, differs = "not the JSON wanted", "where json.Marshal writes"
	for _, c := range []struct{ old, new, says string }{
		{question, ``, bad},
		{question, `null`, differs},
		{question, `[1]`, bad},
		{question, `{"tokens":[1]`, bad},
		{`"seed":7}`, `"seed":7`, bad},
		{`"tokens":[19556,28,339],`, ``, differs},
		{`"length":3,`, ``, differs},
		{`"temperature":0.8,`, ``, differs},
		{`,"seed":7`, ``, differs},
		{`"seed":7`, `"seed":7,"stop":1`, differs},
		{`"seed"`, `"Seed"`, differs},
		{`"seed":7`, `"seed":7,"SEED":8`, differs},
		{`"seed":7`, `"seed":7,"seed":8`, differs},
		{`"seed":7`, `"seed":7,"\u0073eed":8`, differs},
		{`"seed":7}`, `"seed":7}{}`, bad},
		{`"seed":7}`, `"seed":7}x`, bad},
		{`"seed":7}`, `"seed":7}}`, bad},
		{`"seed":7}`, "\"seed\":7}\n", differs},
		{`"seed":7`, `"seed": 7`, differs},
		{`"seed":7}`, `"seed":7} `, differs},
		{`0.8`, `0.80`, differs},
		{`0.8`, `-0.1`, "temperature -0.1"},
		{`0.8`, `1e999`, bad},
		{`0.8`, `NaN`, bad},
		{`0.8`, `"0.8"`, bad},
		{`0.8`, `null`, differs},
		{`[19556,28,339]`, `null`, `"tokens" is null`},
		{`[19556,28,339]`, `[1,null]`, differs},
		{`[19556,28,339]`, `[1.5]`, bad},
		{`"length":3`, `"length":3.0`, bad},
		{`"length":3`, `"length":1e2`, bad},
		{`"length":3`, `"length":9223372036854775808`, bad},
		{`"seed":7`, `"seed":-1`, bad},
		{`"seed":7`, `"seed":18446744073709551616`, bad},
	} {
		_, err := ReadQuestion(strings.NewReader(swap(t, question, c.old, c.new)))
		wantError(t, err, c.says)
	}
}

// The limit is 128 KiB: that many bytes are taken, one more is not.
func TestQuestionSize(t *testing.T) {
	// Zeros as tokens fill it, and one digit more in the length where the number is odd.
	full := swap(t, question, `19556`, strings.Repeat("0,", (128*1024-len(question))/2)+`19556`)
	if len(full) < 128*1024 {
		full = swap(t, full, `"length":3`, `"length":30`)
	}
	if _, err := ReadQuestion(strings.NewReader(full)); err != nil {
		t.Errorf("128 KiB: %v", err)
	}
	if len(full) != 128*1024 {
		t.Fatalf("made %d bytes", len(full))
	}
	_, err := ReadQuestion(strings.NewReader(full + " "))
	wantError(t, err, "above 131072 bytes")
}

type broken struct{}

func (broken) Read([]byte) (int, error) { return 0, errors.New("cut off") }

func TestReadFails(t *testing.T) {
	_, err := ReadQuestion(broken{})
	wantError(t, err, "cut off")
}

// What a stranger sends is not repeated at length, and the error still says where.
func TestQuestionError(t *testing.T) {
	long := strings.Repeat("1", 100000)
	for _, text := range []string{
		swap(t, question, `"seed":7`, `"seed":`+long),
		swap(t, question, `0.8`, `0.`+long),
		question + strings.Repeat(" ", 100000),
	} {
		if _, err := ReadQuestion(strings.NewReader(text)); err == nil || len(err.Error()) > 300 {
			t.Errorf("want a short error, got %.400v", err)
		}
	}
	// 100 tokens and no seed: the tokens are not what is shown.
	noSeed := swap(t, swap(t, question, `,"seed":7`, ``), `19556`, strings.Repeat("19556,", 100)+`1`)
	_, err := ReadQuestion(strings.NewReader(noSeed))
	wantError(t, err, `\"seed\":0}`)
	_, err = ReadQuestion(strings.NewReader(question + "\n"))
	wantError(t, err, `}\n" where`)
	// null is refused, so it is not proposed.
	for _, text := range []string{``, `{}`, `[1]`, `{"length":3}`} {
		if _, err := ReadQuestion(strings.NewReader(text)); err == nil || strings.Contains(err.Error(), "null") {
			t.Errorf("%q: got %v", text, err)
		}
	}
}

// Every field is written, also when it is 0 or empty: one with omitempty could be
// left out by a sender, and its absence would pass. A new field with omitempty
// does not show in the JSON of an empty value, so the fields are listed too, as
// fmt prints them.
func TestEveryFieldIsWritten(t *testing.T) {
	for _, c := range []struct {
		empty        any
		fields, json string
	}{
		{Question{}, `{Tokens:[] Length:0 Temperature:0 Seed:0}`,
			`{"tokens":null,"length":0,"temperature":0,"seed":0}`},
		{Token{}, `{Position:0 Token:0 Fingerprint: Engine:}`,
			`{"position":0,"token":0,"fingerprint":"","engine":""}`},
		{State{}, `{Engine: Conditions: Broken: Waiting:0 Questions:0 Read:0 Written:0 Steps:0 Rows:0 Pushed:0}`,
			`{"engine":"","conditions":"","broken":"","waiting":0,"questions":0,"read":0,"written":0,"steps":0,"rows":0,"pushed":0}`},
	} {
		if got := fmt.Sprintf("%+v", c.empty); got != c.fields {
			t.Errorf("the fields are %s, the test knows %s", got, c.fields)
		}
		if text, err := json.Marshal(c.empty); err != nil || string(text) != c.json {
			t.Errorf("written as %s, %v, want %s", text, err, c.json)
		}
	}
}
