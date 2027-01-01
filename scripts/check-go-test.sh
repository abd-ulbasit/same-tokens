#!/usr/bin/env bash
# Show that check-go.sh and mutants.sh still fail when they should. Each case is a
# small module in a temporary folder with one thing wrong, and each must fail with
# its own message.
set -euo pipefail
scripts=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$scripts")
tmp=$(mktemp -d)
trap '[[ $? == 0 ]] || ended=1; rm -rf "$tmp"; [[ ${ended-} ]] || exit 1' EXIT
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

# A main package under cmd/ needs neither tests nor coverage.
module main-package
mkdir -p "$m/cmd/tool"
printf 'package main\n\nfunc main() {\n\tprintln()\n}\n' >"$m/cmd/tool/main.go"
go_check pass "ok      gofmt, go vet"

# A TestMain that leaves early: no test runs, and no statement is counted.
module test-main-exit
mkdir "$m/b"
printf 'package b\n\nfunc Two() int {\n\treturn 2\n}\n' >"$m/b/b.go"
printf 'package b\n\nimport (\n\t"os"\n\t"testing"\n)\n\nfunc TestMain(m *testing.M) {\n\tos.Exit(0)\n}\n' >"$m/b/b_test.go"
go_check fail "sample/b: no statements were counted"

# left_out NAME FILE FIRST-LINE: a file with logic that the build passes over.
left_out() {
  module "$1"
  mkdir -p "$(dirname "$m/$2")"
  printf '%s\n\npackage a\n\nfunc Hidden() int {\n\treturn 2\n}\n' "$3" >"$m/$2"
  go_check fail "not part of the build"
}
left_out build-tag a/tagged.go '//go:build never'
left_out not-under-race a/quiet.go '//go:build !race'
left_out only-under-race a/racy.go '//go:build race'
left_out file-name-suffix a/a_windows.go '// Windows.'
left_out tagged-package b/b.go '//go:build never'
module nested-module
mkdir "$m/sub"
printf 'package sub\n' >"$m/sub/b.go"
printf 'module other\n\ngo 1.26\n' >"$m/sub/go.mod"
go_check fail "not part of the build"

# Only main packages under cmd/ are excused.
module main-outside-cmd
mkdir -p "$m/internal/tool"
printf 'package main\n\nfunc main() {\n\tprintln()\n}\n' >"$m/internal/tool/main.go"
go_check fail "sample/internal/tool has no tests"

module empty
rm -r "$m/a"
go_check pass "no Go packages yet"

# A test may build and start a command. When only that command changes, the go
# command would show the "ok" it kept.
module kept-ok
mkdir -p "$m/cmd/tool"
printf 'package main\n\nfunc main() {}\n' >"$m/cmd/tool/main.go"
printf 'package a\n\nimport (\n\t"os/exec"\n\t"testing"\n)\n\nfunc TestTool(t *testing.T) {\n\tif err := exec.Command("go", "run", "../cmd/tool").Run(); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n' >"$m/a/tool_test.go"
go_check pass "coverage"
printf 'package main\n\nimport "os"\n\nfunc main() { os.Exit(3) }\n' >"$m/cmd/tool/main.go"
go_check fail "go test failed"

# GOFLAGS=-short in the environment would leave tests out without a word.
module short-flag
printf 'package a\n\nimport "testing"\n\nfunc TestAll(t *testing.T) {\n\tif testing.Short() {\n\t\tt.Fatal("short")\n\t}\n}\n' >"$m/a/short_test.go"
expect pass "ok      gofmt, go vet" env GOFLAGS=-short "$scripts/check-go.sh" "$m"

# mutants.sh in a copy of its own, with its list of packages filled in by hand.
module mutants
mkdir -p "$m/scripts" "$m/internal/tools/mutate"
cp "$root"/internal/tools/mutate/{main,trial,mutations,parts}.go "$m/internal/tools/mutate/"
mkdir -p "$m/.github/workflows"
# with_jobs "PACKAGE K/N"...: a check.yml whose matrix names these parts.
with_jobs() {
  local job
  for job in "$@"; do
    echo "          - {name: \"mutants $job\", run: \"mutants PACKAGE=${job% *} PART=${job#* }\"}"
  done >"$m/.github/workflows/check.yml"
}
# with_list "PACKAGE ...": that list in mutants.sh, and one part of each in check.yml.
with_list() {
  local package jobs=()
  sed "s|^packages=.*|packages=\"$1\"|" "$scripts/mutants.sh" >"$m/scripts/mutants.sh"
  for package in $1; do jobs+=("$package 1/1"); done
  with_jobs ${jobs[@]+"${jobs[@]}"}
}
mutants() { expect "$1" "$2" bash "$m/scripts/mutants.sh" "${@:3}"; }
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
# Asking for one package does not excuse the list from naming every other.
mkdir "$m/internal/gate"
printf 'package gate\n' >"$m/internal/gate/gate.go"
with_list "internal/judge"
mutants fail "internal/gate has Go files but is not in the list" internal/judge
with_list "internal/judge internal/gate"
mutants fail "a.go Over: >= becomes > in: return n >= 5" internal/judge
mutants fail "internal/table is not in the list" internal/table
# A part is passed on to the tool.
mutants fail "internal/judge: part 1 of 2: " internal/judge 1/2
mutants fail "the part is \"3/2\"" internal/judge 3/2
# CI must run every part of every package in the list, once each, and nothing else.
all="the parts 1/N to N/N once each"
with_jobs "internal/judge 1/1"
mutants fail "runs no part of internal/gate" internal/judge
with_jobs "internal/judge 1/3" "internal/judge 3/3" "internal/gate 1/1"
mutants fail "$all" internal/judge
with_jobs "internal/judge 1/2" "internal/gate 1/1"
mutants fail "$all" internal/judge
with_jobs "internal/judge 1/2" "internal/judge 2/2" "internal/judge 2/2" "internal/gate 1/1"
mutants fail "$all" internal/judge
with_jobs "internal/judge 1/1" "internal/gate 1/1" "internal/table 1/1"
mutants fail "$all" internal/judge
with_jobs "internal/judge 1/1" "internal/gate 1/1"
echo '          - {name: "mutants internal/judge 1/1", run: "mutants PACKAGE=internal/judge"}' >>"$m/.github/workflows/check.yml"
mutants fail "names a mutation job in a way that is not understood" internal/judge
# And all of that lets a right matrix through, to the changes themselves.
with_jobs "internal/judge 2/2" "internal/gate 1/1" "internal/judge 1/2"
mutants fail "a.go Over: >= becomes > in: return n >= 5" internal/judge

[ "$failed" -eq 0 ] && echo "ok      the Go checks fail when they should"
ended=1
exit "$failed"
