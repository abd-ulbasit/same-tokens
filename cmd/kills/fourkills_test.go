package main

// Four kills with real engines and the real router, held to the judge of the
// whole run with small numbers. It is what the planted mistakes in the router
// and in the kill run: the whole of "make check-kills" for each would cost far
// more. It could pass with a mistake that shows only at a cut or a question
// that four rounds do not have.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/handover"
)

func TestFourKills(t *testing.T) {
	c := aCommand(t)
	// With something wrong, no engine may take the rest of an answer. The router
	// must then give up soon, and not after its minute. A right run never waits:
	// the surviving engine takes the question when it is asked.
	c.args["-router"] = c.standIn(t, "router-soon", "become", filepath.Join(built, "router"), "-patience", "2s")
	if code, said := c.runIt(t); code != 0 {
		t.Fatalf("no record: exit %d: %s", code, said)
	}
	want, err := reference(tiny+"tokens.json", tiny+"sampled.json")
	if err != nil {
		t.Fatal(err)
	}
	// Each of the four rounds hands another question over at each temperature, at another place.
	asked := handover.Asked{Where: "processes", Least: 4, Places: 4, Questions: 4}
	seen, err := handover.Judge(want, asked, readRun(t, c.args["-out"]))
	if err != nil {
		t.Fatalf("the judge refused the run: %v", err)
	}
	if !seen.Passed() {
		t.Fatalf("the judge says that answers differ:\n%s", strings.Join(seen.Lines(), "\n"))
	}
}
