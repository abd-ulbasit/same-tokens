package main

import (
	"os"
	"os/exec"
	"path/filepath"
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

// sample makes a module of one package the current folder.
func sample(t *testing.T, code, test, list string) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"go.mod": "module sample\n\ngo 1.26\n", "over.go": code, "over_test.go": test}
	if list != "" {
		files["mutants.txt"] = list
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
}

// expect runs check on the current folder. Want "" means that it must pass.
func expect(t *testing.T, want string) {
	t.Helper()
	var out strings.Builder
	err := check(".", part{}, &out)
	switch {
	case want == "" && err != nil:
		t.Fatalf("want a pass, got %v\n%s", err, out.String())
	case want != "" && (err == nil || !strings.Contains(out.String()+err.Error(), want)):
		t.Fatalf("want %q, got %v\n%s", want, err, out.String())
	}
}

func TestSurvivorsAndTheList(t *testing.T) {
	strong := strings.Replace(weakTest, "over(1, 5)", "over(1, 5) || !over(5, 5)", 1)
	noReason := "needs a line \"# reason\" and then the entry"
	cases := []struct{ name, test, list, want string }{
		{"survivor", weakTest, "", "survived, and mutants.txt gives no reason:\n" + survivor},
		{"survivor with a reason", weakTest, "# The edge does not matter here.\n" + survivor + "\n", ""},
		{"entry without a reason", weakTest, survivor + "\n", noReason},
		{"empty reason", weakTest, "# \n" + survivor + "\n", noReason},
		{"reason without an entry", weakTest, "# About nothing.\n", noReason},
		{"two reasons", weakTest, "# One.\n# Two.\n" + survivor + "\n", noReason},
		{"entry for a mutant that is caught", strong, "# Stale.\n" + survivor + "\n", "matches no surviving mutant"},
		{"all caught", strong, "", ""},
		{"tests fail before any change", strings.Replace(weakTest, "!over(9, 5)", "over(9, 5)", 1), "", "before any change"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sample(t, over, c.test, c.list)
			expect(t, c.want)
		})
	}
}

// fakeGo puts a go command first on the path that runs the shell command do
// whenever its arguments match the shell pattern, and then the real go command.
func fakeGo(t *testing.T, pattern, do string) {
	t.Helper()
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := "#!/bin/sh\ncase \" $* \" in " + pattern + ") " + do + ";; esac\n" +
		"exec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestAFailureThatIsNotATestsIsNotCaught(t *testing.T) {
	for name, printed := range map[string]string{
		"a full disk": "no space left on device",
		// The compiler can fail for another reason than the change.
		"a build that does not name the changed file": "./over_test.go:3:1: syntax error\nFAIL\tsample [build failed]",
		// Without a line it is not the compiler that speaks.
		"a changed file that cannot be read": "open /tmp/$folder/over.go: no such file\nFAIL\tsample [build failed]",
		"a compiler that crashed":            "panic: internal error\nFAIL\tsample [build failed]",
	} {
		t.Run(name, func(t *testing.T) {
			sample(t, over, weakTest, "")
			fakeGo(t, "*-overlay=*", `folder=$(printf %s "$*" | sed 's|.*/\(mutate-[0-9]*\)/overlay.json.*|\1|'); printf '%b\n' "`+
				strings.ReplaceAll(printed, "\n", `\n`)+`"; exit 1`)
			expect(t, "no test failed or panicked, and the compiler does not point at the change, under \""+survivor)
		})
	}
}

// Each change costs one build and stops at the test that catches it. Two builds and
// every test for each made the judge's own run too long to finish.
func TestEachChangeIsRunOnceAndStopsAtTheFirstFailure(t *testing.T) {
	later := "\nfunc TestLater(t *testing.T) {\n\tif os.Getenv(\"LATER\") != \"\" {\n\t\tos.WriteFile(os.Getenv(\"LATER\"), nil, 0o600)\n\t}\n}\n"
	strong := strings.Replace(weakTest, "over(1, 5)", "over(1, 5) || !over(5, 5)", 1)
	strong = strings.Replace(strong, `"testing"`, "(\n\t\"os\"\n\t\"testing\"\n)", 1)
	sample(t, over, strong+later, "")
	calls, ran := filepath.Join(t.TempDir(), "calls"), filepath.Join(t.TempDir(), "ran")
	// LATER is set only for changed code, all of which the test before it catches.
	fakeGo(t, "*-overlay=*", `echo call >>'`+calls+`'; export LATER='`+ran+`'`)
	expect(t, "")
	all, err := packageMutations(".")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(calls)
	if n := strings.Count(string(got), "call"); err != nil || n != len(all) {
		t.Errorf("%d go commands for %d changes, %v", n, len(all), err)
	}
	if _, err := os.Stat(ran); !os.IsNotExist(err) {
		t.Errorf("a test ran after the one that failed (%v)", err)
	}
}

// shortLimit makes the time limit short enough for a test.
func shortLimit(t *testing.T) {
	old := timeLimit
	timeLimit = "5s"
	t.Cleanup(func() { timeLimit = old })
}

func TestTheTimeLimitHoldsBeforeAnyChange(t *testing.T) {
	shortLimit(t)
	slow := strings.Replace(weakTest, `"testing"`, "(\n\t\"testing\"\n\t\"time\"\n)", 1)
	slow = strings.Replace(slow, "{\n\tif", "{\n\ttime.Sleep(15 * time.Second)\n\tif", 1)
	sample(t, over, slow, "")
	expect(t, "before any change")
}

func TestAnEndlessLoopNeedsAReason(t *testing.T) {
	shortLimit(t)
	code := "package sample\n\nfunc drain(n int) int {\n\tfor n != 0 {\n\t\tn--\n\t}\n\treturn n\n}\n"
	test := "package sample\n\nimport \"testing\"\n\nfunc TestDrain(t *testing.T) {\n" +
		"\tif drain(3) != 0 {\n\t\tt.Fatal(\"wrong\")\n\t}\n}\n"
	entry := "over.go drain: statement removed in: n--"
	sample(t, code, test, "")
	expect(t, "ran into the time limit, and mutants.txt gives no reason:\n"+entry)
	sample(t, code, test, "# Without it the loop never ends.\n"+entry+"\n")
	expect(t, "")
}

func TestAChangeThatDoesNotCompileIsNamed(t *testing.T) {
	// Behind column 255 the compiler names only the line.
	for _, value := range []string{"a", "/*" + strings.Repeat("-", 300) + "*/ a"} {
		line := "return " + value + " + b"
		sample(t, "package sample\n\nfunc join(a, b string) string {\n\t"+line+"\n}\n",
			"package sample\n\nimport \"testing\"\n\nfunc TestJoin(t *testing.T) { join(\"a\", \"b\") }\n", "")
		var out strings.Builder
		err := check(".", part{}, &out)
		for _, want := range []string{"1 did not compile", "did not compile:\nover.go join: + becomes - in: " + line} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("want %q in:\n%s", want, out.String())
			}
		}
		if err == nil || !strings.Contains(err.Error(), "no changed version compiled") {
			t.Errorf("a run in which nothing compiled must fail, got %v", err)
		}
	}
}

// Taking the statement away must not leave the import unused: the change would
// not compile, and the untested line would go unnoticed.
func TestRemovingTheOnlyUseOfAnImport(t *testing.T) {
	sample(t, "package sample\n\nimport \"strings\"\n\nfunc trim(s string) string {\n\ts = strings.TrimSpace(s)\n\treturn s\n}\n",
		"package sample\n\nimport \"testing\"\n\nfunc TestTrim(t *testing.T) { trim(\"a\") }\n", "")
	expect(t, "gives no reason:\nover.go trim: statement removed in: s = strings.TrimSpace(s)")
}

// The test only asks for a refusal, not which one.
func TestSwappedConstants(t *testing.T) {
	sample(t, `package sample

const (
	notTogether = "not together"
	pushedOut   = "pushed out"
)

func refuse(n int) string {
	if n < 2 {
		return notTogether
	}
	return pushedOut
}
`, "package sample\n\nimport \"testing\"\n\nfunc TestRefuse(t *testing.T) {\n"+
		"\tif refuse(1) == \"\" || refuse(3) == \"\" {\n\t\tt.Fatal(\"not refused\")\n\t}\n}\n", "")
	expect(t, "over.go refuse: notTogether becomes pushedOut in: return notTogether")
}

func TestPackageThatIsGone(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := check("./internal/gone", part{}, &strings.Builder{}); err == nil {
		t.Fatal("a listed package that does not exist passed")
	}
}

func TestExitCodes(t *testing.T) {
	sample(t, over, weakTest, "")
	var out, problems strings.Builder
	for _, c := range []struct {
		args []string
		want int
	}{{nil, 2}, {[]string{".", "."}, 2}, {[]string{"."}, 1}} {
		if got := run(c.args, &out, &problems); got != c.want {
			t.Errorf("run(%q) = %d, want %d\n%s", c.args, got, c.want, problems.String())
		}
	}
	sample(t, over, weakTest, "# The edge does not matter here.\n"+survivor+"\n")
	if got := run([]string{"."}, &out, &problems); got != 0 {
		t.Errorf("a passing package gave %d\n%s", got, problems.String())
	}
}
