#!/usr/bin/env bash
# Show that check-go.sh and mutants.sh still fail when they should. Each case is a
# small module in a temporary folder with one thing wrong, and each must fail with
# its own message.
set -euo pipefail
scripts=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$scripts")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
failed=0

# module NAME: a good module in $tmp/NAME, which the case then spoils. Sets $m.
module() {
  m=$tmp/$1
  mkdir -p "$m/a"
  printf 'module sample\n\ngo 1.26\n' >"$m/go.mod"
  printf 'package a\n\nfunc Over(n int) bool {\n\treturn n >= 5\n}\n' >"$m/a/a.go"
  printf 'package a\n\nimport "testing"\n\nfunc TestOver(t *testing.T) {\n\tif !Over(9) || Over(1) {\n\t\tt.Fatal("wrong")\n\t}\n}\n' >"$m/a/a_test.go"
}

# statements COVERED NOT: a package with that many statements run and not run.
statements() {
  {
    printf 'package b\n\nfunc Run(skip bool) int {\n\tn := 0\n'
    for _ in $(seq $(($1 - 3))); do printf '\tn++\n'; done
    printf '\tif skip {\n'
    for _ in $(seq "$2"); do printf '\t\tn++\n'; done
    printf '\t}\n\treturn n\n}\n'
  } >"$m/b/b.go"
  printf 'package b\n\nimport "testing"\n\nfunc TestRun(t *testing.T) {\n\tRun(false)\n}\n' >"$m/b/b_test.go"
}

# expect pass|fail MESSAGE COMMAND...
expect() {
  local want=$1 message=$2 status=pass output
  shift 2
  output=$("$@" 2>&1) || status=fail
  if [ "$status" != "$want" ] || ! grep -qF -- "$message" <<<"$output"; then
    printf 'check-go-test: %s: wanted %s with "%s", got %s:\n%s\n' "${m##*/}" "$want" "$message" "$status" "$output" >&2
    failed=1
  fi
}
go_check() { expect "$1" "$2" "$scripts/check-go.sh" "$m"; }

module good
go_check pass "ok      gofmt, go vet"

module badly-formatted
printf 'package a\nfunc   two() int { return 2 }\n' >"$m/a/two.go"
go_check fail "gofmt would change"

module vet-problem
printf 'package a\n\nimport "fmt"\n\nfunc print() { fmt.Printf("%%d", "two") }\n' >"$m/a/print.go"
go_check fail "go vet found a problem"

module data-race
printf 'package a\n\nimport "testing"\n\nfunc TestRace(t *testing.T) {\n\tn, done := 0, make(chan bool)\n\tgo func() { n++; done <- true }()\n\tn++\n\t<-done\n}\n' >"$m/a/race_test.go"
go_check fail "WARNING: DATA RACE"

module untested
mkdir "$m/b"
printf 'package b\n\nfunc Two() int {\n\treturn 2\n}\n' >"$m/b/b.go"
go_check fail "sample/b has no tests"

module covers-84
mkdir "$m/b"
statements 21 4
go_check fail "sample/b: 84.0% of statements covered"

module covers-85
mkdir "$m/b"
statements 17 3
go_check pass "sample/b: 85.0% of statements covered"

# A package of types has no statements, so there is nothing to cover.
module no-statements
mkdir "$m/b"
printf 'package b\n\ntype T struct{ N int }\n' >"$m/b/b.go"
printf 'package b\n\nimport "testing"\n\nfunc TestT(t *testing.T) { _ = T{} }\n' >"$m/b/b_test.go"
go_check pass "sample/b: no statements"

# A main package needs neither tests nor coverage.
module main-package
mkdir "$m/cmd"
printf 'package main\n\nfunc main() {\n\tprintln()\n}\n' >"$m/cmd/main.go"
go_check pass "ok      gofmt, go vet"

module empty
rm -r "$m/a"
go_check pass "no Go packages yet"

# mutants.sh in a copy of its own, with its list of packages filled in by hand.
module mutants
mkdir -p "$m/scripts" "$m/internal/tools/mutate"
cp "$root"/internal/tools/mutate/{main,mutations}.go "$m/internal/tools/mutate/"
with_list() { sed "s|^packages=.*|packages=\"$1\"|" "$scripts/mutants.sh" >"$m/scripts/mutants.sh"; }
mutants() { expect "$1" "$2" bash "$m/scripts/mutants.sh"; }
with_list ""
mutants pass "no package is listed yet"
with_list "internal/judge"
mutants fail "listing the files of the package"
mkdir "$m/internal/judge"
cp "$m"/a/* "$m/internal/judge/"
sed -i.bak 's/^package a/package judge/' "$m"/internal/judge/*.go
rm "$m"/internal/judge/*.bak
mutants fail "a.go Over: >= becomes > in: return n >= 5"
with_list ""
mutants fail "internal/judge has Go files but is not in the list"

[ "$failed" -eq 0 ] && echo "ok      the Go checks fail when they should"
exit "$failed"
