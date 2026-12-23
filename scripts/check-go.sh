#!/usr/bin/env bash
# Format, vet and test the Go code, and require 85% of the statements of every
# package except main ones to be run by that package's own tests.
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

# One line for each package: name, path, number of test files.
packages=$(go list -f '{{.Name}} {{.ImportPath}} {{len .TestGoFiles}} {{len .XTestGoFiles}}' ./...)
if [ -z "$packages" ]; then
  echo "NOTE    no Go packages yet: nothing was vetted or tested"
  exit 0
fi

go vet ./... || fail "go vet found a problem"

profile=$(mktemp)
trap 'rm -f "$profile"' EXIT
go test -race -coverprofile="$profile" ./... || fail "go test failed"

# The profile has one line for each block of statements:
#   path/file.go:line.column,line.column statements times-run
failed=0
while read -r name path tests outside; do
  [ "$name" = main ] && continue
  if [ $((tests + outside)) -eq 0 ]; then
    echo "check-go: $path has no tests" >&2
    failed=1
    continue
  fi
  awk -v package="$path" '
    NR > 1 { folder = $1; sub(/\/[^\/]*$/, "", folder) }
    NR > 1 && folder == package { all += $2; if ($3 > 0) run += $2 }
    END {
      if (!all) { print "        " package ": no statements"; exit }
      printf "        %s: %.1f%% of statements covered, at least 85%% needed\n", package, 100 * run / all
      exit run * 100 < all * 85
    }' "$profile" || failed=1
done <<<"$packages"
[ "$failed" -eq 0 ] || fail "a package has too little coverage or no tests"
echo "ok      gofmt, go vet, go test -race, coverage"
