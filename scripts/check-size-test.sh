#!/usr/bin/env bash
# Tests check-size.sh on small made-up modules: it counts every line, passes 3,000,
# fails 3,001, and ends with 2 whenever it could not count.
# Why: a count that misses a file or a package says there is room where there is none.
set -euo pipefail
here=$(CDPATH='' cd "$(dirname "$0")/.." && pwd)
check=$here/scripts/check-size.sh
own=$(mktemp -d "${TMPDIR:-/tmp}/check-size-test.XXXXXX")
trap '[[ $? == 0 ]] || ended=1; rm -rf "${own:?}"; [[ ${ended-} ]] || exit 1' EXIT
failed=0
m=$own/m

# file PATH LINE...: writes a file of the sample module.
file() {
  local path=$m/$1
  shift
  mkdir -p "$(dirname "$path")"
  printf '%s\n' "$@" >"$path"
}

# sample: a module of 10 lines: cmd/engine (6) uses internal/a (4).
sample() {
  rm -rf "${m:?}"
  file go.mod 'module example.com/sample' '' 'go 1.26'
  file cmd/engine/main.go 'package main' '' '// A comment counts.' 'import _ "example.com/sample/internal/a"' '' \
    'func main() {}'
  file internal/a/a.go 'package a' '' '// And an empty line.' 'const A = 1'
}

# grow LINES: adds a file of that many lines to internal/a.
grow() { awk -v n="$1" 'BEGIN { print "package a"; for (i = 1; i < n; i++) print "// line" }' >"$m/internal/a/big.go"; }

# expect WHAT STATUS TEXT...: the check ends with STATUS and prints each TEXT.
expect() {
  local what=$1 want=$2 got=0 text
  shift 2
  "$check" "$m" >"$own/out" 2>&1 || got=$?
  for text in "$@"; do
    grep -qF -e "$text" "$own/out" || got="$got, without '$text'"
  done
  if [ "$got" = "$want" ]; then echo "pass    $what"; else
    echo "FAIL    $what"
    echo "        got $got, want $want"
    sed 's/^/        /' "$own/out"
    failed=1
  fi
}

sample
expect "every line is counted, comments too" 0 '      6  cmd/engine' '      4  internal/a' \
  'engine size: 10 of 3000 lines, room for 2990'

sample
file internal/a/a_test.go 'package a' '// a test'
file internal/a/testdata/x.go 'package x'
file internal/b/b.go 'package b'
expect "no tests, no test data, no package the engine does not use" 0 'engine size: 10 of'

sample
printf 'package a\n// no newline at the end' >"$m/internal/a/b.go"
printf 'package a\n' >"$m/internal/a/c.go"
expect "a last line without a newline counts" 0 '      7  internal/a'

sample
file internal/a/latest.go 'package a' '// not a test'
expect "a name that only ends like a test counts" 0 '      6  internal/a'

sample
grow 2990
expect "3000 lines pass" 0 'engine size: 3000 of 3000 lines, room for 0'
grow 2991
expect "3001 lines fail" 1 'engine size: 3001 of 3000 lines, 1 too many'

sample
file internal/wire/w.go 'package wire' 'const W = 1'
expect "wire counts before the engine uses it" 0 '      2  internal/wire' 'engine size: 12 of'
file internal/serve/s.go 'package serve' 'import _ "example.com/sample/internal/c"'
file internal/c/c.go 'package c'
expect "serve counts too, with what it uses" 0 '      2  internal/serve' '      1  internal/c' 'engine size: 15 of'

sample
mkdir -p "$m/internal/wire"
expect "a wire folder without Go files" 2 'go list failed'
file internal/wire/w_test.go 'package wire'
expect "a wire folder with tests only" 2 'internal/wire holds no Go file to count'

sample
file internal/a/a.go 'package a' 'import _ "example.com/sample/internal/gone"'
expect "go list fails" 2 'go list failed'
GOFLAGS=-e expect "GOFLAGS from outside does not hide that" 2 'go list failed'

sample
rm -r "$m/cmd"
expect "no cmd/engine" 2 'go list failed'

# A go command that says too little, or says part and then fails.
mkdir "$own/bin"
# shellcheck disable=SC2016 # the stand-in expands these, not this script
printf '#!/bin/sh\n[ "$1 $2" = "list -m" ] && exit 0\n[ -z "$SAY" ] || echo "$SAY"\nexit "$END"\n' >"$own/bin/go"
chmod +x "$own/bin/go"
sample
SAY='' END=0 PATH=$own/bin:$PATH expect "go list names no package" 2 'names no package of ours'
SAY="example.com/sample/internal/a|$m/internal/a|true||0" END=1 PATH=$own/bin:$PATH \
  expect "go list fails after part of its answer" 2 'go list failed'

# A file left out here may import a package that is then not seen.
for name in fast_darwin.go fast_arm64.go tagged.go; do
  sample
  file "internal/a/$name" '//go:build ignore' '' 'package a'
  expect "a file left out: $name" 2 "has files that are left out here: $name"
done

for name in fast_amd64.s x.syso table.txt; do
  sample
  : >"$m/internal/a/$name"
  expect "a file that is not Go: $name" 2 "$name is not a Go file"
done

sample
file internal/a/data/d.txt 'data'
file internal/a/e.go 'package a' 'import _ "embed"' '//go:embed data/d.txt' 'var d string'
expect "an embedded file" 2 'embeds files'

sample
file go.mod 'module example.com/sample' 'go 1.26' 'require example.com/other v0.0.0' 'replace example.com/other => ./other'
file other/go.mod 'module example.com/other' 'go 1.26'
file other/o.go 'package other'
file internal/a/a.go 'package a' 'import _ "example.com/other"'
expect "a package moved to another module" 2 'example.com/other is not of our module'

# What a caller's settings could change: the system, and a folder that cd finds first.
sample
file internal/a/l.go '//go:build linux && amd64' '' 'package a'
GOOS=plan9 GOARCH=386 expect "GOOS and GOARCH from outside change nothing" 0 'engine size: 13 of'
mkdir -p "$own/cdpath/m"
got=0
(cd "$own" && CDPATH=$own/cdpath "$check" m) >"$own/out" 2>&1 || got=$?
if [ "$got" = 0 ] && grep -qF 'engine size: 13 of' "$own/out"; then echo "pass    CDPATH does not lead it away"; else
  echo "FAIL    CDPATH does not lead it away"
  sed 's/^/        /' "$own/out"
  failed=1
fi

ended=1
exit "$failed"
