#!/usr/bin/env bash
# Format, vet and test the Go code, and require 85% of the statements of every
# package except the commands under cmd/ to be run by that package's own tests.
# Usage: check-go.sh [module folder]
set -euo pipefail
cd "${1:-$(dirname "$0")/..}"

fail() {
  echo "check-go: $*" >&2
  exit 1
}

# Like the go command, pass over folders whose name starts with a dot.
unformatted=$(find . -name '*.go' -not -path '*/.*' -exec gofmt -l {} +)
[ -z "$unformatted" ] || fail "gofmt would change:"$'\n'"$unformatted"

# Every .go file must be part of the build, with the race detector and without:
# a file left out by a tag, its name or a go.mod of its own is neither covered
# nor mutated.
root=$(go list -m -f '{{.Dir}}')
module=$(go list -m)
files=$(find . -name '*.go' -not -path '*/.*' -not -path '*/node_modules/*' | LC_ALL=C sort)
each='{{range .GoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}'
each+='{{range .TestGoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}{{range .XTestGoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}'
for race in true false; do
  listed=$(go list -race="$race" -f "$each" ./... | sed "s|^$root/|./|" | LC_ALL=C sort)
  left=$(LC_ALL=C comm -23 <(echo "$files") <(echo "$listed"))
  [ -z "$left" ] || fail "not part of the build (with -race=$race):"$'\n'"$left"
done

# One line for each package: name, path, number of test files.
packages=$(go list -f '{{.Name}} {{.ImportPath}} {{len .TestGoFiles}} {{len .XTestGoFiles}}' ./...)
if [ -z "$packages" ]; then
  echo "NOTE    no Go packages yet: nothing was vetted or tested"
  exit 0
fi

go vet ./... || fail "go vet found a problem"

profile=$(mktemp)
log=$(mktemp)
trap '[[ $? == 0 ]] || ended=1; rm -f "$profile" "$log"; [[ ${ended-} ]] || exit 1' EXIT
# -count=1: some tests build a command and start it. The go command does not know
# that, and would show a kept "ok" after that command has changed.
# -short=false: with GOFLAGS=-short in the environment, TestStories and others
# like it would play only a part of their cases and still pass.
go test -count=1 -short=false -race -coverprofile="$profile" ./... | tee "$log" || fail "go test failed"

# A package is missing from the profile when it has no statements, but also when
# its tests leave before counting. Only the go command's own word tells which.
says_no_statements() {
  awk -v package="$1" '$1 == "ok" && $2 == package && /coverage: \[no statements\]/ { said = 1 }
    END { exit !said }' "$log"
}

# The profile has one line for each block of statements:
#   path/file.go:line.column,line.column statements times-run
failed=0
while read -r name path tests outside; do
  # Only commands are excused; a main package elsewhere could hide any logic.
  [[ $name == main && $path == "$module"/cmd/* ]] && continue
  if [ $((tests + outside)) -eq 0 ]; then
    echo "check-go: $path has no tests" >&2
    failed=1
    continue
  fi
  status=0
  awk -v package="$path" '
    NR > 1 { folder = $1; sub(/\/[^\/]*$/, "", folder) }
    NR > 1 && folder == package { all += $2; if ($3 > 0) run += $2 }
    END {
      if (!all) exit 3
      printf "        %s: %.1f%% of statements covered, at least 85%% needed\n", package, 100 * run / all
      exit run * 100 < all * 85
    }' "$profile" || status=$?
  if [ "$status" -eq 3 ] && says_no_statements "$path"; then
    echo "        $path: no statements"
  elif [ "$status" -eq 3 ]; then
    echo "check-go: $path: no statements were counted, and go test does not say it has none" >&2
    failed=1
  elif [ "$status" -ne 0 ]; then
    failed=1
  fi
done <<<"$packages"
[ "$failed" -eq 0 ] || fail "a package has too little coverage or no tests"
echo "ok      gofmt, go vet, go test -race, coverage"
ended=1
