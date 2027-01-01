#!/usr/bin/env bash
# Looks at what the compiler made of the engine: it must not have joined a
# multiplication and an addition into one instruction.
# Why: Go may turn a*b + c into one step that rounds once instead of twice, on some
# processors and not on others. The same question then gives other bits on another
# machine. The code writes float32(a*b) + c to forbid it; this checks the result.
# What would go wrong if it were wrong: a joined step would stay unseen until a
# machine of the other kind gave another answer.
# Usage: check-joined.sh [module folder]. It ends with 0 when nothing is joined,
# with 1 when something is or a listing does not show what it must, and with 2 when
# it could not look.
# What it cannot see: code of the standard library that is called, not inlined.
set -euo pipefail
cd "${1:-$(dirname "$0")/..}"

# The packages under internal/ that cmd/engine uses. Add a new one here: one that
# is used and not named here stops the check, and so does a name without a folder.
packages="report sums memory engine answer schedule wire serve"

die() {
  echo "check-joined: $*" >&2
  exit 2
}

# Settings of the caller must not change what is compiled or printed. GOENV=off
# also drops what "go env -w" has kept. v3 is the oldest amd64 level at which Go
# joins the two.
export GOENV=off CGO_ENABLED=0 GOAMD64=v3 GOARM64=v8.0
unset GOFLAGS GOCOMPILEDEBUG

module=$(go list -m) || die "reading the module name in $PWD"
listing=$(mktemp "${TMPDIR:-/tmp}/check-joined.XXXXXX")
trap '[[ $? == 0 ]] || ended=1; rm -f "$listing"; [[ ${ended-} ]] || exit 1' EXIT

looked=()
for p in $packages; do
  [ -d "internal/$p" ] || die "internal/$p is named in the list but is not there"
  looked+=("internal/$p")
done
[ -d cmd/engine ] || die "cmd/engine is not there"
looked+=(cmd/engine)
# The go command would use it for the built program, and not for the listing.
[ ! -e cmd/engine/default.pgo ] || die "cmd/engine/default.pgo would change what is inlined in the built program only"

failed=0
for arch in arm64 amd64; do
  export GOARCH=$arch
  label=$arch multiply=FMULS
  [ "$arch" = arm64 ] || label="amd64 v3" multiply=MULSS

  # Everything that is built into these and is not Go's own must be looked at,
  # and whole: the listing shows no file that is left out here, and no assembly.
  used=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}|{{range .IgnoredGoFiles}}{{.}} {{end}}{{range .IgnoredOtherFiles}}{{.}} {{end}}|{{len .SFiles}}{{end}}' "${looked[@]/#/./}") ||
    die "$label: listing what ${looked[*]} import"
  while IFS='|' read -r path left assembly; do
    [ -n "$path" ] || continue
    p=${path#"$module"/}
    [[ " ${looked[*]} " == *" $p "* ]] || die "$label: $p is used but not in the list"
    [ -z "$left" ] || die "$label: $p has files that are left out here: $left"
    [ "$assembly" -eq 0 ] || die "$label: $p has assembly files, which the listing does not show"
  done <<<"$used"

  # The listing of each package comes behind a line "# path", also when the go
  # command has the package in its cache. -export compiles and does not link.
  # -trimpath keeps home paths out of what is printed.
  go list -export -trimpath -gcflags=-S -f '' "${looked[@]/#/./}" 2>"$listing" >/dev/null || {
    grep -v -e $'^\t' -e ' size=' "$listing" | tail -n 20 >&2
    die "compiling for $label failed"
  }

  # A line of the listing is: empty, tab, "0x0000 00000 (file:line)", tab,
  # instruction, tab, operands. Only the instruction is compared, so a name in a
  # symbol or a comment is not taken for one. The position of inlined code is
  # where it was written, which can be another package.
  awk -F'\t' -v label="$label" -v module="$module/" -v looked="${looked[*]}" -v must="$multiply" '
    /^# / {
      p = substr($0, 3)
      if (index(p, module) == 1) p = substr(p, length(module) + 1)
    }
    $1 == "" && $2 ~ /^0x[0-9a-f]+ [0-9]+ \(.*\)$/ {
      instructions[p]++
      if (p == "internal/sums" && $3 == must) multiplications++
      if ($3 ~ /^(FMADD|FMSUB|FNMADD|FNMSUB|VFMADD|VFMSUB|VFNMADD|VFNMSUB|VFMLA|VFMLS|V4FMADD|V4FMSUB|V4FNMADD|V4FNMSUB)/) {
        at = $2
        sub(/^[^(]*\(/, "", at)
        sub(/\)$/, "", at)
        if (index(at, module) == 1) at = substr(at, length(module) + 1)
        printf "check-joined: %s: %s in %s at %s, operands %s\n", label, $3, p, at, $4
        joined = 1
      }
    }
    END {
      n = split(looked, all, " ")
      for (i = 1; i <= n; i++) {
        if (instructions[all[i]]) continue
        printf "check-joined: %s: no listing for %s: nothing was looked at\n", label, all[i]
        blind = 1
      }
      if (!multiplications) {
        printf "check-joined: %s: no %s in internal/sums: the listing does not show its sums\n", label, must
        blind = 1
      }
      if (joined) print "check-joined: write float32(a*b) + c where a product is added to or taken from something"
      exit joined || blind
    }' "$listing" || failed=1
done

[ "$failed" -eq 0 ] || exit 1
echo "ok      no joined multiplication in ${looked[*]} (arm64, amd64 v3)"
ended=1
