package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const over = `package sample

func over(n, limit int) bool {
	return n >= limit
}
`

// The test never tries n == limit, so ">= becomes >" survives.
const weakTest = `package sample

import "testing"

func TestOver(t *testing.T) {
	if !over(9, 5) || over(1, 5) {
		t.Fatal("wrong")
	}
}
`

const survivor = "over.go over: >= becomes > in: return n >= limit"

// sample writes a module with one function and returns what check says about it.
func sample(t *testing.T, test, list string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"go.mod": "module sample\n\ngo 1.26\n", "over.go": over, "over_test.go": test}
	if list != "" {
		files["mutants.txt"] = list
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	var out strings.Builder
	err := check(".", &out)
	return out.String(), err
}

func TestCheck(t *testing.T) {
	strong := strings.Replace(weakTest, "over(1, 5)", "over(1, 5) || !over(5, 5)", 1)
	cases := []struct {
		name, test, list, want string
	}{
		{"survivor", weakTest, "", "survived, and mutants.txt gives no reason:\n" + survivor},
		{"survivor with a reason", weakTest, "# The edge does not matter here.\n" + survivor + "\n", ""},
		{"no reason", weakTest, survivor + "\n", "has no reason"},
		{"blank line cuts off the reason", weakTest, "# About the file.\n\n" + survivor + "\n", "has no reason"},
		{"entry for a mutant that is killed", strong, "# Stale.\n" + survivor + "\n", "matches no surviving mutant"},
		{"all killed", strong, "", ""},
		{"tests fail before any change", strings.Replace(weakTest, "!over(9, 5)", "over(9, 5)", 1), "", "before any change"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := sample(t, c.test, c.list)
			if c.want == "" && err != nil {
				t.Fatalf("want a pass, got %v\n%s", err, out)
			}
			if c.want != "" && (err == nil || !strings.Contains(out+err.Error(), c.want)) {
				t.Fatalf("want %q, got %v\n%s", c.want, err, out)
			}
		})
	}
}

func TestPackageThatIsGone(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := check("./internal/gone", &strings.Builder{}); err == nil {
		t.Fatal("a listed package that does not exist passed")
	}
}

func TestMutations(t *testing.T) {
	source := `package p

import "fmt"

func f(a, b int, on bool) (s string) {
	if a < b && !on {
		a += 2
		fmt.Println(-a * b)
		a++
	}
	for {
		s = "x" // twice
		s = "x" // twice
		return s
	}
}
`
	found, err := mutations("p.go", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range found {
		got = append(got, m.key)
	}
	for _, want := range []string{
		"< becomes <=", "< becomes >=", "&& becomes ||", "! removed", "- removed", "* becomes /",
		"+= becomes -=", "++ becomes --", "2 becomes (2+1)", "2 becomes (2-1)", `"x" becomes ""`,
		"condition always true", "condition never true", "statement removed",
	} {
		if !slices.ContainsFunc(got, func(k string) bool { return strings.Contains(k, ": "+want+" in: ") }) {
			t.Errorf("no mutation %q in %q", want, got)
		}
	}
	second := `p.go f: "x" becomes "" in: s = "x" // twice (#2)`
	if !slices.Contains(got, second) {
		t.Errorf("two equal lines must give two different keys, want %q in %q", second, got)
	}
	if slices.ContainsFunc(got, func(k string) bool { return strings.Contains(k, "fmt\" becomes") }) {
		t.Error("an import path was changed")
	}
}
