package main

import (
	"strings"
	"testing"
)

func TestTheRealQuestions(t *testing.T) {
	q, err := readQuestions("../../questions/48.json")
	if err != nil || len(q.tokens) != 48 || len(q.sha256) != 64 {
		t.Fatalf("%d questions, sum %q, %v", len(q.tokens), q.sha256, err)
	}
}

func TestBadQuestions(t *testing.T) {
	change := func(old, new string) string { return strings.Replace(six, old, new, 1) }
	for name, text := range map[string]string{
		"not JSON":              "hello",
		"text after it":         six + "{}",
		"no questions":          `{"model":"m","commit":"c","questions":[]}`,
		"no model":              change(`"model": "fake",`, ""),
		"another key":           change(`"commit"`, `"Commit"`),
		"a key in another case": change(`"tokens": [11]`, `"tokens": [11], "Tokens": [12]`),
		"a missing number":      change(`"number": 2`, `"number": 3`),
		"no text":               change(`"text": "b", `, ""),
		"an empty text":         change(`"text": "b"`, `"text": ""`),
		"no tokens":             change(`[21, 22]`, `[]`),
		"a token null":          change(`[21, 22]`, `[21, null]`),
		"a token below 0":       change(`[21, 22]`, `[21, -1]`),
		"half a token":          change(`[21, 22]`, `[21, 2.5]`),
	} {
		b := newBench(t)
		b.write("bad.json", text)
		if _, err := readQuestions(b.path("bad.json")); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
