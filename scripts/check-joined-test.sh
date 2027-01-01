#!/usr/bin/env bash
# Tests check-joined.sh on a small module with the same package names: it passes the
# module written with float32(a*b) + c, and fails each way it must. Why: a check
# that looks at nothing also finds nothing. The module is compiled by the real
# compiler, so a change in how Go writes its listing shows here.
set -euo pipefail
cd "$(dirname "$0")/.."
check=$PWD/scripts/check-joined.sh
own=$(mktemp -d "${TMPDIR:-/tmp}/check-joined-test.XXXXXX")
trap '[[ $? == 0 ]] || ended=1; rm -rf "$own"; [[ ${ended-} ]] || exit 1' EXIT
failed=0

# package NAME CODE: writes internal/NAME of the sample module.
package() {
  mkdir -p "$own/m/internal/$1"
  printf 'package %s\n\n%s\n' "$1" "$2" >"$own/m/internal/$1/$1.go"
}

# The names come from the check, so a new one there needs nothing here.
packages=$(sed -n 's/^packages="\(.*\)"$/\1/p' "$check")
[ -n "$packages" ] || { echo "check-joined-test: no packages in $check" >&2; exit 1; }

# sample: the module as it should be.
sample() {
  local p
  rm -rf "$own/m"
  mkdir -p "$own/m"
  printf 'module example.com/sample\n\ngo 1.26\n' >"$own/m/go.mod"
  for p in $packages; do package "$p" 'func Add(a, b float32) float32 { return a + b }'; done
  package sums 'func F(a, b, c float32) float32 { return float32(a*b) + c }'
  mkdir -p "$own/m/cmd/engine"
  printf 'package main\n\nfunc main() {}\n' >"$own/m/cmd/engine/main.go"
}

# command WHAT CODE: writes cmd/engine of the sample module, which uses sums.
command_uses_sums() {
  printf 'package main\n\nimport "example.com/sample/internal/sums"\n\nvar x float32 = 3\n\nfunc main() { %s }\n' "$1" \
    >"$own/m/cmd/engine/main.go"
}

# expect WHAT STATUS TEXT...: the check ends with STATUS and prints each TEXT.
expect() {
  local what=$1 want=$2 got=0 text
  shift 2
  "$check" "$own/m" >"$own/out" 2>&1 || got=$?
  for text in "$@"; do
    grep -qF -e "$text" "$own/out" || got="$got, without '$text'"
  done
  [ "$got" = "$want" ] || wrong "$what: got $got, want $want"
}

wrong() {
  echo "check-joined-test: $1" >&2
  sed 's/^/        /' "$own/out" >&2
  failed=1
}

sample
expect "nothing joined" 0 'ok      no joined multiplication'

# Twice: the second time the go command has the packages in its cache, and must
# print the listing all the same.
sample
package sums 'func F(a, b, c float32) float32 { return a*b + c }'
for run in first second; do
  expect "a*b + c, $run run" 1 'arm64: FMADDS in internal/sums at internal/sums/sums.go:3' \
    'amd64 v3: VFMADD231SS in internal/sums at internal/sums/sums.go:3' 'write float32(a*b) + c'
done

# The other names the compiler has for arm64.
sample
package engine 'func B(a, b, c float32) float32 { return c - a*b }
func C(a, b, c float32) float32  { return a*b - c }
func D(a, b, c float32) float32  { return -a*b - c }'
expect "subtractions" 1 'arm64: FMSUBS in internal/engine' 'arm64: FNMSUBS in internal/engine' \
  'arm64: FNMADDS in internal/engine'

sample
package report 'import "math"

func F(a, b, c float64) float64 { return math.FMA(a, b, c) }'
expect "math.FMA" 1 'arm64: FMADDD in internal/report' 'amd64 v3: VFMADD231SD in internal/report'

# Code of another package that is compiled into one counts as that one's.
sample
package sums 'func F(a, b, c float32) float32 { return a*b + c }'
package engine 'import "example.com/sample/internal/sums"

func F(a, b, c float32) float32 { return sums.F(a, b, c) }'
expect "inlined from another package" 1 'arm64: FMADDS in internal/engine at internal/sums/sums.go:3'

# Nothing is joined in sums itself: only where the command takes it in.
sample
package sums 'func F(a, b float32) float32 { return a * b }'
command_uses_sums 'x = sums.F(x, x) + x'
expect "joined in the command" 1 'arm64: FMADDS in cmd/engine at cmd/engine/main.go:7' \
  'amd64 v3: VFMADD231SS in cmd/engine'

# A file that a tag leaves out is not looked at.
other=linux
[ "$(go env GOOS)" != linux ] || other=darwin
for tag in "$other" cgo race amd64.v4 arm64.v8.1; do
  sample
  printf '//go:build %s\n\npackage sums\n\nfunc G(a, b, c float32) float32 { return a*b + c }\n' "$tag" \
    >"$own/m/internal/sums/tagged.go"
  expect "a file only for $tag" 2 'internal/sums has files that are left out here: tagged.go'
done

sample
: >"$own/m/internal/sums/fast_$other.s"
expect "assembly for another system" 2 "internal/sums has files that are left out here: fast_$other.s"

# A package of the module that is called, not inlined, is in nobody's listing.
sample
mkdir -p "$own/m/fast"
printf 'package fast\n\n//go:noinline\nfunc F(a, b, c float32) float32 { return a*b + c }\n' >"$own/m/fast/fast.go"
package engine 'import "example.com/sample/fast"

func F(a, b, c float32) float32 { return fast.F(a, b, c) }'
expect "a package outside internal" 2 'fast is used but not in the list'

# A name in a symbol is not an instruction.
sample
package engine '//go:noinline
func FMADDS(a float32) float32 { return a }

func VFMADD231SS(a float32) float32 { return FMADDS(a) + 1 }'
expect "names of symbols" 0 'ok      no joined multiplication'

sample
package memory 'const Positions = 16'
expect "a package without a listing" 1 'no listing for internal/memory'
! grep -q 'write float32' "$own/out" || wrong "a package without a listing: advice about float32"

sample
rm -r "$own/m/internal/memory"
expect "a missing package" 2 'internal/memory is named in the list but is not there'

sample
rm -r "$own/m/cmd/engine"
expect "a missing command" 2 'cmd/engine is not there'

sample
package sums 'func F(a, b float32) float32 { return a + b }'
expect "sums without a multiplication" 1 'arm64: no FMULS in internal/sums' 'amd64 v3: no MULSS in internal/sums'

sample
package engine 'func F() float32 { return "one" }'
expect "a compile error" 2 'compiling for arm64 failed' 'internal/engine/engine.go:3'

sample
package extra 'func F(a, b, c float32) float32 { return a*b + c }'
package engine 'import "example.com/sample/internal/extra"

func F(a float32) float32 { return extra.F(a, a, a) }'
expect "an import that is not in the list" 2 'internal/extra is used but not in the list'

# What only cmd/engine imports.
sample
package extra 'func F() {}'
printf 'package main\n\nimport "example.com/sample/internal/extra"\n\nfunc main() { extra.F() }\n' >"$own/m/cmd/engine/main.go"
expect "a package of the command" 2 'internal/extra is used but not in the list'

# The listing of the compiler does not show what is written in assembly.
sample
: >"$own/m/internal/sums/fast_arm64.s"
expect "assembly" 2 'internal/sums has assembly files'

# What the caller's settings for Go could hide: here a file put in place of sums.
sample
package sums 'func F(a, b, c float32) float32 { return a*b + c }'
printf 'package sums\n\nfunc F(a, b, c float32) float32 { return float32(a*b) + c }\n' >"$own/clean.go"
printf '{"Replace":{"%s":"%s"}}' "$own/m/internal/sums/sums.go" "$own/clean.go" >"$own/overlay.json"
printf 'GOFLAGS=-overlay=%s\n' "$own/overlay.json" >"$own/goenv"
GOFLAGS=-overlay="$own/overlay.json" expect "GOFLAGS" 1 'arm64: FMADDS in internal/sums'
GOENV="$own/goenv" expect "GOFLAGS kept by go env -w" 1 'arm64: FMADDS in internal/sums'
# And here the compiler told to join nothing while it is being looked at.
GOCOMPILEDEBUG=fmahash=n expect "GOCOMPILEDEBUG" 1 'arm64: FMADDS in internal/sums'

# A profile changes what is inlined, in the built program alone.
sample
command_uses_sums 'x = sums.F(x, x, x)'
: >"$own/m/cmd/engine/default.pgo"
expect "a profile" 2 'cmd/engine/default.pgo'

# Names that the compiler does not write from Go code today. A stand-in for the go
# command adds them to its listing.
sample
mkdir -p "$own/bin"
cat >"$own/bin/go" <<'END'
#!/usr/bin/env bash
"$REAL_GO" "$@" || exit
[[ " $* " == *" -gcflags=-S "* ]] || exit 0
for name in VFMLA VFMLS V4FMADDPS V4FMSUBPS V4FNMADDSS V4FNMSUBSS; do
  printf '# example.com/sample/internal/sums\n\t0x0000 00000 (asm:1)\t%s\tV0\n' "$name" >&2
done
END
chmod +x "$own/bin/go"
REAL_GO=$(command -v go) PATH="$own/bin:$PATH" expect "names of vector instructions" 1 \
  'VFMLA in internal/sums' 'VFMLS in internal/sums' 'V4FMADDPS in internal/sums' \
  'V4FMSUBPS in internal/sums' 'V4FNMADDSS in internal/sums' 'V4FNMSUBSS in internal/sums'

[ "$failed" -eq 0 ] && echo "ok      check-joined.sh fails when it must"
ended=1
exit "$failed"
