package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// A table of milestone 1: some of its rows have changed answers, all count.
const kept = "../../results/mac/q8_0-normal.json"

// A name of a row, then one word. No count of answers can stand in such a line.
var line = regexp.MustCompile(`^[a-z][a-z ,]*(, cut (32|64|96))?(, run [1-9])? *\t(counts|[a-z]+(-[a-z]+)*)$`)

func codes(t *testing.T, path string) []string {
	t.Helper()
	var out, errs strings.Builder
	if status := run([]string{path}, &out, &errs); status != 0 {
		t.Fatalf("exit %d: %s", status, errs.String())
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	for _, l := range lines {
		if !line.MatchString(l) {
			t.Errorf("a line that could hold more than a name and a code: %q", l)
		}
	}
	return lines
}

func TestRowsThatCount(t *testing.T) {
	for _, l := range codes(t, kept) {
		if !strings.HasSuffix(l, "\tcounts") {
			t.Errorf("want counts: %q", l)
		}
	}
}

func TestARefusedRowGivesItsCode(t *testing.T) {
	file, err := os.Open(kept)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	r, err := record.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	r.Runs[len(r.Runs)-1].Problem = "4242 of 48 answers"
	path := filepath.Join(t.TempDir(), "spoiled.json")
	spoiled, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := record.Write(spoiled, r); err != nil {
		t.Fatal(err)
	}
	if err := spoiled.Close(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(codes(t, path), "\n"); !strings.Contains(got, "\tstopped") {
		t.Errorf("no row says stopped:\n%s", got)
	}
}

func TestWhatItCannotRead(t *testing.T) {
	for _, args := range [][]string{nil, {"a", "b"}, {"no-such-file"}, {"main.go"}} {
		var out, errs strings.Builder
		if status := run(args, &out, &errs); status != 2 || out.Len() != 0 || errs.Len() == 0 {
			t.Errorf("%v: exit %d, out %q, errors %q", args, status, out.String(), errs.String())
		}
	}
}
