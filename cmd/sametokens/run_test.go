package main

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func readRecord(t *testing.T, b bench, name string) record.Record {
	t.Helper()
	r, err := record.Read(bytes.NewReader(b.read(name)))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestHonestRun(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	got := b.call(b.args("run", "out.json")...)
	want(t, got, 0, "6 questions, 32 tokens each", b.path("out.json"))
	for _, row := range []string{"alone, again", "together, run 1", "together, run 2", "too little memory",
		"finished by a new request, cut 8", "finished by a new request, cut 16", "killed, cut 8", "killed, cut 16"} {
		if !strings.Contains(got.stdout, "\n"+row+"  ") {
			t.Errorf("no row %q in\n%s", row, got.stdout)
		}
	}
	if strings.Contains(got.stdout, "REFUSED") || strings.Count(got.stdout, "0 of 6") != 8 {
		t.Errorf("want 8 rows with 0 of 6:\n%s", got.stdout)
	}
	r := readRecord(t, b, "out.json")
	// 6 questions and 2 cuts.
	if len(r.Servers) != 4+6*2+1 || !strings.Contains(got.stderr, "starts 17 servers") {
		t.Errorf("%d servers in the file, and said at the start:\n%s", len(r.Servers), got.stderr)
	}
	if r.QuestionsSHA256 != sum(b.read("six.json")) {
		t.Errorf("sum of the questions %q, want that of the file", r.QuestionsSHA256)
	}
	if len(r.Cuts) != 2 || r.Cuts[0] != 8 || r.Cuts[1] != 16 {
		t.Errorf("cuts %v, want 8 and 16", r.Cuts)
	}
	again := b.call("show", b.path("out.json"))
	want(t, again, 0, "", "")
	if again.stdout != got.stdout || again.stderr != "" {
		t.Errorf("show is not what run printed:\n%q\n%q\n%s", again.stdout, got.stdout, again.stderr)
	}
	if left := b.filesLike("out.json"); len(left) != 1 {
		t.Errorf("files left: %v", left)
	}
}

func TestRefusedRowGivesCodeOne(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	got := b.call(append(b.args("run", "out.json"), "-lie", "never-combines")...)
	want(t, got, 1, "REFUSED", b.path("out.json"))
	again := b.call("show", b.path("out.json"))
	want(t, again, 1, "REFUSED", "")
	if again.stdout != got.stdout {
		t.Errorf("show is not what run printed:\n%q\n%q", again.stdout, got.stdout)
	}
}

func TestCannotRun(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	noServer := b.args("run", "out.json")
	noServer = append(noServer[:slices.Index(noServer, "--")], "--", b.path("no-such-server"), "{port}", "{memory}", "{limit}")
	want(t, b.call(noServer...), 2, "", "no-such-server")
	if left := b.filesLike("out.json"); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}

	b.write("old.json", "old\n")
	got := b.call(b.args("run", "old.json")...)
	want(t, got, 2, "", "remove it first")
	if string(b.read("old.json")) != "old\n" || got.stdout != "" {
		t.Errorf("the old file is now %q, standard output %q", b.read("old.json"), got.stdout)
	}
	want(t, b.call(b.args("speed", "old.json")...), 2, "", "remove it first")

	want(t, b.call(b.args("run", "no/such/folder.json")...), 2, "", "cannot write")
	if _, err := os.Stat(b.path("pids")); err == nil {
		t.Error("a server was started for a run that could not keep its file")
	}
}

// A home path stays in the command when it is not written with "/", and record
// then refuses the file. The user hears it before any question is asked.
func TestHomePathIsExplained(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.write("server.sh", "#!/bin/sh\nshift\nexec '"+fakeserver+`' "$@"`+"\n")
	args := b.args("run", "out.json")
	at := slices.Index(args, "--") + 2 // after the program
	args = append(args[:at], append([]string{`x=\users\somebody\m`}, args[at:]...)...)
	want(t, b.call(args...), 2, "", "may not name a home folder")
	if left := b.filesLike("out.json"); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}
}

func TestWrongUse(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	good := b.args("run", "out.json")
	without := func(name string) []string {
		for i, arg := range good {
			if arg == name {
				return append(append([]string{}, good[:i]...), good[i+2:]...)
			}
		}
		return append([]string{}, good...)
	}
	with := func(more ...string) []string { return b.args("run", "out.json", more...) }
	for name, args := range map[string][]string{
		"nothing":             nil,
		"an unknown command":  {"walk"},
		"no -o":               without("-o"),
		"no -limit":           without("-limit"),
		"no -memory":          without("-memory"),
		"no -low-memory":      without("-low-memory"),
		"an unknown flag":     with("-fast"),
		"a word before --":    with("model.gguf"),
		"no --":               good[:slices.Index(good, "--")],
		"nothing after --":    good[:slices.Index(good, "--")+1],
		"a cut that is none":  with("-cuts", "8,x"),
		"show without a file": {"show"},
		"show with two":       {"show", "a", "b"},
	} {
		got := b.call(args...)
		if got.code != 2 || got.stdout != "" || !strings.Contains(got.stderr, "usage:") || !strings.Contains(got.stderr, "'{memory}'") {
			t.Errorf("%s: code %d\n%s%s", name, got.code, got.stdout, got.stderr)
		}
	}
	for name, args := range map[string][]string{
		"cuts falling":   with("-cuts", "16,8"),
		"show a missing": {"show", b.path("gone.json")},
	} {
		if got := b.call(args...); got.code != 2 || got.stdout != "" || got.stderr == "" {
			t.Errorf("%s: code %d\n%s%s", name, got.code, got.stdout, got.stderr)
		}
	}
}

// What is certain to end in a refused row, or in no server, is said before any
// server is started, with what to change.
func TestSaidAtTheStart(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.write("one.json", `{"model":"m","commit":"c","questions":[{"number":1,"text":"a","tokens":[11]}]}`)
	without := func(word string) []string {
		args := b.args("run", "out.json")
		args[slices.Index(args, word)] = "7"
		return args
	}
	for name, c := range map[string]struct {
		args []string
		say  string
	}{
		"low memory below the limit":  {b.args("run", "out.json", "-low-memory", "63"), "-low-memory"},
		"a question does not fit":     {b.args("run", "out.json", "-memory", "34"), "-memory"},
		"nor in speed":                {b.args("speed", "out.json", "-memory", "34"), "-memory"},
		"one at a time":               {b.args("run", "out.json", "-at-once", "1"), "-at-once"},
		"one at a time, speed":        {b.args("speed", "out.json", "-at-once", "1"), "-at-once"},
		"one question":                {b.args("run", "out.json", "-questions", b.path("one.json")), "-questions"},
		"no {memory}":                 {without("{memory}"), "write '{memory}'"},
		"no {limit}":                  {without("{limit}"), "write '{limit}'"},
		"no {port}":                   {without("{port}"), "write '{port}'"},
		"a cut as long as the answer": {b.args("run", "out.json", "-cuts", "8,32"), "cuts"},
	} {
		got := b.call(c.args...)
		if got.code != 2 || got.stdout != "" || !strings.Contains(got.stderr, c.say) {
			t.Errorf("%s: code %d, want 2 and %q\n%s%s", name, got.code, c.say, got.stdout, got.stderr)
		}
	}
	if _, err := os.Stat(b.path("pids")); err == nil {
		t.Error("a server was started")
	}
	if left := b.filesLike("out.json"); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}
}
