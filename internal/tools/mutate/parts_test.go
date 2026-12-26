package main

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestEveryChangeIsInExactlyOnePart(t *testing.T) {
	var all []mutation
	for i := range 101 {
		all = append(all, mutation{key: strconv.Itoa(i)})
	}
	for _, n := range []int{1, 2, 3, 5, 16} {
		found := map[string]int{}
		for k := 1; k <= n; k++ {
			mine := part{k, n}.of(all)
			if len(mine) < len(all)/n || len(mine) > len(all)/n+1 {
				t.Errorf("part %d of %d holds %d of %d", k, n, len(mine), len(all))
			}
			for _, m := range mine {
				found[m.key]++
			}
		}
		for _, m := range all {
			if found[m.key] != 1 {
				t.Errorf("%d parts: change %s is in %d parts", n, m.key, found[m.key])
			}
		}
	}
}

// outcome runs one part of the sample and returns what it printed.
func outcome(p part) (string, error) {
	var out strings.Builder
	err := check(".", p, &out)
	return out.String(), err
}

// inPart reports whether part p of the sample holds the change that survives weakTest.
func inPart(t *testing.T, p part) bool {
	t.Helper()
	all, err := packageMutations(".")
	if err != nil {
		t.Fatal(err)
	}
	return holds(p.of(all), survivor)
}

func TestAReasonOfAnotherPartDoesNotFailThisOne(t *testing.T) {
	sample(t, over, weakTest, "# The edge does not matter here.\n"+survivor+"\n")
	all, err := packageMutations(".")
	if err != nil {
		t.Fatal(err)
	}
	for k := 1; k <= 2; k++ {
		p := part{k, 2}
		out, err := outcome(p)
		if err != nil {
			t.Errorf("part %d of 2: %v\n%s", k, err, out)
		}
		want := fmt.Sprintf(".: part %d of 2: %d of %d changes: ", k, len(p.of(all)), len(all))
		if !strings.HasPrefix(out, want) {
			t.Errorf("want the line to start with %q, got %q", want, out)
		}
	}
}

func TestAnEntryThatMatchesNoChangeFailsEveryPart(t *testing.T) {
	sample(t, over, weakTest, "# The edge does not matter here.\n"+survivor+"\n# Gone.\nover.go gone: nothing\n")
	for k := 1; k <= 2; k++ {
		out, err := outcome(part{k, 2})
		if err == nil || !strings.Contains(out, "matches no surviving mutant:\nover.go gone: nothing") {
			t.Errorf("part %d of 2: %v\n%s", k, err, out)
		}
	}
}

func TestAnEntryForACaughtChangeFailsInItsPart(t *testing.T) {
	strong := strings.Replace(weakTest, "over(1, 5)", "over(1, 5) || !over(5, 5)", 1)
	sample(t, over, strong, "# Stale.\n"+survivor+"\n")
	failed := 0
	for k := 1; k <= 2; k++ {
		mine := inPart(t, part{k, 2})
		out, err := outcome(part{k, 2})
		if mine != (err != nil) {
			t.Errorf("part %d of 2 holds the change: %v, but got %v\n%s", k, mine, err, out)
		}
		if err != nil {
			failed++
		}
	}
	if failed != 1 {
		t.Errorf("%d parts failed, want 1", failed)
	}
}

func TestPartsOnTheCommandLine(t *testing.T) {
	sample(t, over, weakTest, "# The edge does not matter here.\n"+survivor+"\n")
	for _, bad := range []string{"", "1", "0/2", "3/2", "1/17", "/2", "1/", "01/2", "+1/2", " 1/2", "1/2/3", "a/b"} {
		var out, problems strings.Builder
		if got := run([]string{"-part", bad, "."}, &out, &problems); got != 2 {
			t.Errorf("-part %q gave %d, want 2: %s", bad, got, problems.String())
		}
	}
	var out, problems strings.Builder
	if got := run([]string{"-part", "2/2", "."}, &out, &problems); got != 0 || !strings.Contains(out.String(), "part 2 of 2: ") {
		t.Errorf("-part 2/2 gave %d\n%s%s", got, out.String(), problems.String())
	}
	out.Reset()
	if got := run([]string{"."}, &out, &problems); got != 0 || strings.Contains(out.String(), "part ") {
		t.Errorf("without -part: %d\n%s", got, out.String())
	}
	if _, err := outcome(part{16, 16}); err == nil || !strings.Contains(err.Error(), "holds none of the") {
		t.Errorf("an empty part must fail, got %v", err)
	}
}
