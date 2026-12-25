package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

const (
	tinySampled = "../../reference/tiny/sampled.json"
)

// killsRun is an honest record of n kills of processes with the tiny model.
func killsRun(t *testing.T, n int) kills.Run {
	t.Helper()
	want, err := readKillsReference(tinyTokens, tinySampled)
	if err != nil {
		t.Fatal(err)
	}
	// split lines from the first engine, the rest from the second.
	answer := func(q, warmth, split int, first, then string) kills.Answer {
		question := want.Questions[q-1]
		a := kills.Answer{Question: q, Temperature: []float64{0, 0.8}[warmth]}
		if warmth == 1 {
			a.Seed = question.Seed
		}
		for i := range want.Length {
			token, engine := 7, first
			if i < len(question.Answers[warmth]) {
				token = question.Answers[warmth][i]
			}
			if i >= split {
				engine = then
			}
			a.Lines = append(a.Lines, wire.Token{Position: len(question.Prompt) + i, Token: token,
				Fingerprint: "0123456789abcdef", Engine: engine})
		}
		return a
	}
	run := kills.Run{Where: "processes", Length: want.Length}
	for e, engine := range []string{"E0", "E1"} {
		for q := 1; q <= len(want.Questions); q++ {
			for warmth := range 2 {
				run.Alone[e] = append(run.Alone[e], answer(q, warmth, want.Length, engine, engine))
			}
		}
	}
	for r := range n {
		victim, survivor := fmt.Sprintf("E%d", r), fmt.Sprintf("E%d", r+1)
		k := kills.Kill{Victim: victim, Survivor: survivor, Next: fmt.Sprintf("E%d", r+2),
			Conditions: [2]string{"c", "c"}, Signal: 9,
			Before: wire.State{Engine: survivor}, After: wire.State{Engine: survivor}}
		for i := range k.Answers {
			if i%2 == 0 {
				k.Answers[i] = answer(1, i/2, 5, victim, survivor)
				k.After.Read += len(want.Questions[0].Prompt) + 5
				k.After.Written += want.Length - 5
				continue
			}
			k.Answers[i] = answer(2, i/2, want.Length, survivor, survivor)
			k.After.Read += len(want.Questions[1].Prompt)
			k.After.Written += want.Length
		}
		run.Kills = append(run.Kills, k)
	}
	return run
}

func killsFile(t *testing.T, run kills.Run) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kills.json")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := kills.WriteRun(file, run); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestKillsCommand(t *testing.T) {
	honest := killsFile(t, killsRun(t, 100))
	differs := killsRun(t, 100)
	differs.Kills[0].Answers[0].Lines[30].Token++
	short := killsFile(t, killsRun(t, 99))
	// The fast path: other fingerprints after the hand-over, in 10 kills.
	broken := killsRun(t, 10)
	for i := range broken.Kills {
		k := &broken.Kills[i]
		k.Broken, k.Last.Broken, k.Before.Broken, k.After.Broken = "rule 1", "rule 1", "rule 1", "rule 1"
		k.Answers[0].Lines[30].Fingerprint = "fedcba9876543210"
	}
	fast := killsFile(t, broken)
	broken.Kills = broken.Kills[:9]
	nine := killsFile(t, broken)

	for _, c := range []struct {
		words     []string
		code      int
		out, errs string
	}{
		{[]string{"processes", honest}, passed, "ok      verdict kills processes " + tinyTokens, ""},
		{[]string{"processes", killsFile(t, differs)}, notPassed, "differ  verdict kills", ""},
		{[]string{"processes", short}, couldNotRun, "", "99 kills, want 100 or more"},
		{[]string{"pods", honest}, couldNotRun, "", `asked for "pods"`},
		{[]string{"processes", "rule-1", fast}, notPassed, "differ  verdict kills processes rule-1 ", ""},
		{[]string{"processes", "rule-1", nine}, couldNotRun, "", "9 kills, want 10 or more"},
		{[]string{"processes", "rule-4", fast}, couldNotRun, "", `asked for "rule 4"`},
		{[]string{"processes", fast}, couldNotRun, "", "10 kills, want 100 or more"},
		{[]string{"processes", "rule-1", honest}, couldNotRun, "", `asked for "rule 1"`},
		{[]string{"processes", "rule-2", fast}, couldNotRun, "", "usage"},
		{[]string{"processes", "", honest}, couldNotRun, "", "usage"},
		{[]string{"threads", honest}, couldNotRun, "", "usage"},
		{[]string{"processes", honest + ".none"}, couldNotRun, "", "opening the record"},
		{[]string{"processes", tinyTokens}, couldNotRun, "", "reading the record"},
	} {
		n := len(c.words) - 1
		args := append([]string{"kills"}, c.words[:n]...)
		args = append(args, tinyTokens, tinySampled, c.words[n])
		var out, errs strings.Builder
		code := run(args, &out, &errs)
		if code != c.code || !strings.Contains(out.String(), c.out) || !strings.Contains(errs.String(), c.errs) {
			t.Errorf("%q: exit %d, out %q, errors %q", c.words, code, out.String(), errs.String())
		}
		// Numbers are printed with every judgement and with no refusal.
		if printed := strings.Contains(out.String(), "temperature 0.8: "); printed != (c.code != couldNotRun) {
			t.Errorf("%q: printed %q", c.words, out.String())
		}
	}
}

func TestKillsCommandFiles(t *testing.T) {
	for _, args := range [][]string{
		{"kills"}, {"kills", "processes"},
		{"kills", "processes", "none", tinySampled, "x"},
		{"kills", "processes", tinyTokens, "none", "x"},
		{"kills", "processes", tinySampled, tinySampled, "x"},
		{"kills", "processes", "a", "b", "c", "d", "e"},
	} {
		var out, errs strings.Builder
		if code := run(args, &out, &errs); code != couldNotRun || out.Len() != 0 || errs.Len() == 0 {
			t.Errorf("%q: exit %d, %q, %q", args, code, out.String(), errs.String())
		}
	}
}
