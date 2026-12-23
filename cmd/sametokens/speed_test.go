package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The speeds of the fake depend on the machine, so both a price and "too noisy"
// are right here. The code has to say which of the two it was.
func TestSpeedAndShowWithIt(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	measured := b.call(b.args("speed", "speed.json")...)
	code := 0
	if strings.Contains(measured.stdout, "REFUSED") {
		code = 1
	}
	want(t, measured, code, "speed with 1 token per step", b.path("speed.json"))
	want(t, b.call(b.args("run", "one.json", "-limit", "1")...), 0, "sent together, calculated apart", "")

	plain := b.call("show", b.path("one.json"))
	got := b.call("show", "-speed", b.path("speed.json"), b.path("one.json"))
	want(t, got, code, "speed with 1 token per step", "")
	if strings.Contains(plain.stdout, "speed with") || got.stdout == plain.stdout {
		t.Errorf("the price line:\n%s\n%s", plain.stdout, got.stdout)
	}

	// A table with the normal limit takes no price.
	want(t, b.call(b.args("run", "normal.json")...), 0, "", "")
	refused := b.call("show", "-speed", b.path("speed.json"), b.path("normal.json"))
	want(t, refused, 2, "", "largest step of 1")
	if refused.stdout != "" {
		t.Errorf("standard output:\n%s", refused.stdout)
	}

	speed, err := record.ReadSpeed(bytes.NewReader(b.read("speed.json")))
	if err != nil {
		t.Fatal(err)
	}
	if speed.QuestionsSHA256 != sum(b.read("six.json")) {
		t.Errorf("sum of the questions %q", speed.QuestionsSHA256)
	}
	// The same speed file, but of another model, or with another -memory.
	for say, change := range map[string]func(*record.Speed){
		"differ in the":   func(s *record.Speed) { s.Files[0].SHA256 = strings.Repeat("0", 64) },
		"another -memory": func(s *record.Speed) { s.Servers[0].Memory++ },
	} {
		other, err := record.ReadSpeed(bytes.NewReader(b.read("speed.json")))
		if err != nil {
			t.Fatal(err)
		}
		change(&other)
		var out bytes.Buffer
		if err := record.WriteSpeed(&out, other); err != nil {
			t.Fatal(err)
		}
		b.write("other.json", out.String())
		got = b.call("show", "-speed", b.path("other.json"), b.path("one.json"))
		want(t, got, 2, "", say)
		if got.stdout != "" {
			t.Errorf("standard output:\n%s", got.stdout)
		}
	}
}

// The lie comes from a file that the server script reads, so that the command is
// the same with and without it. This price is refused on every machine.
func TestSpeedRefused(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.write("hook", `extra="-lie never-combines"`+"\n")
	got := b.call(b.args("speed", "speed.json")...)
	want(t, got, 1, "REFUSED", b.path("speed.json"))
	if err := os.Remove(b.path("hook")); err != nil {
		t.Fatal(err)
	}
	want(t, b.call(b.args("run", "one.json", "-limit", "1")...), 0, "", "")
	// Every row counts, and the price under them does not.
	want(t, b.call("show", "-speed", b.path("speed.json"), b.path("one.json")), 1, "REFUSED", "")
}
