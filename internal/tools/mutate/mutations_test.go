package main

import (
	"slices"
	"strings"
	"testing"
)

const everything = `package p

import "fmt"

const (
	first  = "one"
	second = "two"
)

func f(a, b int, on bool) (s string) {
	if a < b && !on {
		a += 2
		fmt.Println(-a * b)
		a++
	}
	for i := 0; on; i++ {
		s = first // twice
		s = first // twice
		return s
	}
	return p.second
}
`

func TestMutations(t *testing.T) {
	found, err := mutationsOf([]string{"p.go"}, [][]byte{[]byte(everything)})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range found {
		got = append(got, m.key)
	}
	for _, want := range []string{
		"< becomes <=", "< becomes >=", "&& becomes ||", "! removed", "- removed", "* becomes /",
		"+= becomes -=", "2 becomes (2+1)", "2 becomes (2-1)", `"one" becomes ""`, "first becomes second",
		"condition always true", "condition never true", "statement removed",
	} {
		if !slices.ContainsFunc(got, func(k string) bool { return strings.Contains(k, ": "+want+" in: ") }) {
			t.Errorf("no mutation %q in %q", want, got)
		}
	}
	again := "p.go f: first becomes second in: s = first // twice (#2)"
	if !slices.Contains(got, again) {
		t.Errorf("two equal lines must give two different keys, want %q in %q", again, got)
	}
	// An import path, the clause of a for loop, a constant's own name and a field are left alone.
	for _, not := range []string{`"fmt" becomes`, "removed in: for", `second becomes first in: second = `, "in: return p.second"} {
		if slices.ContainsFunc(got, func(k string) bool { return strings.Contains(k, not) }) {
			t.Errorf("unwanted mutation %q in %q", not, got)
		}
	}
}
