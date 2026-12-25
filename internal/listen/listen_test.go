package listen

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

const (
	token = `{"position":3,"token":5248,"fingerprint":"0123456789abcdef","engine":"CCB6LUOXNLE2BYAB"}`
	state = `{"engine":"A","conditions":"model=1","broken":"","waiting":1,"questions":2,"read":3,"written":4,"steps":5,"rows":6,"pushed":7}`
)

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

type broken struct{}

func (broken) Read([]byte) (int, error) { return 0, errors.New("cut off") }

func TestReadFails(t *testing.T) {
	_, err := ReadState(broken{})
	wantError(t, err, "cut off")
}

func TestTokenTaken(t *testing.T) {
	line := []byte(token + "\n")
	got, err := ReadToken(line)
	want := wire.Token{Position: 3, Token: 5248, Fingerprint: "0123456789abcdef", Engine: "CCB6LUOXNLE2BYAB"}
	if err != nil || got != want {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
	if string(line) != token+"\n" {
		t.Errorf("the line was changed to %q", line)
	}
}

func TestTokenRefused(t *testing.T) {
	// Every piece of a line, also the whole JSON without its new line.
	for n := range len(token) + 1 {
		_, err := ReadToken([]byte(token[:n]))
		wantError(t, err, "no new line")
	}
	for _, c := range []struct{ old, new, says string }{
		{`"position":3,`, ``, "where json.Marshal writes"},
		{`"token":5248,`, ``, "where json.Marshal writes"},
		{`"fingerprint":"0123456789abcdef",`, ``, "where json.Marshal writes"},
		{`,"engine":"CCB6LUOXNLE2BYAB"`, ``, "where json.Marshal writes"},
		{`"position"`, `"Position"`, "where json.Marshal writes"},
		{`5248`, `5248 `, "where json.Marshal writes"},
		{`"token":5248`, `"token":5248,"end":true`, "where json.Marshal writes"},
		{`"token":5248`, `"token":1,"token":5248`, "where json.Marshal writes"},
		{`"position":3`, `"position":-1`, "position -1"},
		{`5248`, `-1`, "token -1"},
		{`5248`, `null`, "where json.Marshal writes"},
		{`abcdef`, `abcde`, "16 small hex digits"},
		{`abcdef`, `abcdef0`, "16 small hex digits"},
		{`abcdef`, `abcdeF`, "16 small hex digits"},
		{`abcdef`, `abcdeg`, "16 small hex digits"},
		{`"CCB6LUOXNLE2BYAB"`, `""`, "empty engine mark"},
		{`"CCB6LUOXNLE2BYAB"`, "\"\xff\"", "where json.Marshal writes"},
		{`BYAB"}`, `BYAB"} `, "where json.Marshal writes"},
		{`BYAB"}`, "BYAB\"}\n", "where json.Marshal writes"},
		{`BYAB"}`, `BYAB"} {}`, "not the JSON wanted"},
		{`"token":5248,`, "\"token\":5248,\n", "where json.Marshal writes"},
	} {
		_, err := ReadToken([]byte(swap(t, token, c.old, c.new) + "\n"))
		wantError(t, err, c.says)
	}
}

func TestState(t *testing.T) {
	got, err := ReadState(strings.NewReader(state))
	want := wire.State{Engine: "A", Conditions: "model=1", Waiting: 1, Questions: 2, Read: 3, Written: 4, Steps: 5, Rows: 6, Pushed: 7}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
	// The names on the wire are those that are read.
	if text, err := json.Marshal(want); err != nil || string(text) != state {
		t.Errorf("written as %s, %v", text, err)
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(state), &fields); err != nil {
		t.Fatal(err)
	}
	for name := range fields {
		// In the order of the State, so that nothing but the missing field differs.
		cut := regexp.MustCompile(`"`+name+`":("[^"]*"|\d+),?`).ReplaceAllString(state, "")
		_, err = ReadState(strings.NewReader(strings.Replace(cut, ",}", "}", 1)))
		wantError(t, err, "where json.Marshal writes")
	}
	_, err = ReadState(strings.NewReader(state + " "))
	wantError(t, err, "where json.Marshal writes")
	_, err = ReadState(strings.NewReader(state + "\n"))
	wantError(t, err, "where json.Marshal writes")
	// A text with <, > or & is taken as json.Marshal writes it, and is the same after.
	odd := wire.State{Engine: "<a&b>"}
	text, err := json.Marshal(odd)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ReadState(bytes.NewReader(text)); err != nil || got != odd {
		t.Errorf("%s: got %+v, %v", text, got, err)
	}
	_, err = ReadState(strings.NewReader(state + strings.Repeat(" ", wire.Limit)))
	wantError(t, err, "above 131072 bytes")
}

// What a stranger sends is not repeated at length.
func TestErrorsAreShort(t *testing.T) {
	long := strings.Repeat("1", 100000)
	for _, line := range []string{
		swap(t, token, `5248`, long),
		swap(t, token, `0123456789abcdef`, long),
		token + strings.Repeat("\x00", 100000),
		token + strings.Repeat(" ", 100000),
	} {
		if _, err := ReadToken([]byte(line + "\n")); err == nil || len(err.Error()) > 1500 {
			t.Errorf("want a short error, got %.1600v", err)
		}
	}
	for _, text := range []string{swap(t, state, `"waiting":1`, `"waiting":`+long), state + strings.Repeat(" ", 100000)} {
		if _, err := ReadState(strings.NewReader(text)); err == nil || len(err.Error()) > 300 {
			t.Errorf("want a short error, got %.400v", err)
		}
	}
}
