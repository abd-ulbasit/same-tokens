#!/usr/bin/env bash
# Change the code that decides a verdict one place at a time; a test must fail
# each time. See internal/tools/mutate. A change that may survive is listed, with
# its reason, in mutants.txt in the package's folder.
# Usage: mutants.sh [package folder [K/N]], all listed ones without a folder, and
# all changes without K/N, which is one of N parts of them.
# mutants.sh matrix holds check.yml against the list and mutates nothing. check-yml-test.sh
# runs that: with no mutation entry left in the matrix, no job would run this script.
set -euo pipefail
cd "$(dirname "$0")/.."

die() {
  echo "mutants: $*" >&2
  exit 1
}

# The folders of the packages that decide a verdict, separated by spaces.
packages="internal/judge internal/gate internal/verdict internal/handover"

# So that the judging code cannot be written, or unlisted, without being mutated.
for judging in internal/judge internal/gate internal/verdict internal/handover; do
  if [ -n "$(find "$judging" -name '*.go' 2>/dev/null)" ] && [[ " $packages " != *" $judging "* ]]; then
    die "$judging has Go files but is not in the list in scripts/mutants.sh"
  fi
done

# CI runs the parts that the matrix of check.yml names. A package or a part that only
# stands here would never be mutated there, and nobody would notice. So the matrix must
# name, for each package of the list, the parts 1/N to N/N of one N, each once, and
# nothing else.
yml=.github/workflows/check.yml
entry='^ *- \{name: "mutants ([^" ]+) ([0-9]+/[0-9]+)", run: "mutants PACKAGE=([^" ]+) PART=([0-9]+/[0-9]+)"\}$'
found=''
while IFS= read -r line; do
  [[ $line =~ $entry && ${BASH_REMATCH[1]} == "${BASH_REMATCH[3]}" && ${BASH_REMATCH[2]} == "${BASH_REMATCH[4]}" ]] ||
    die "$yml names a mutation job in a way that is not understood: $line"
  found+="${BASH_REMATCH[1]} ${BASH_REMATCH[2]}"$'\n'
done < <(sed -n '/^ *#/d; /PACKAGE=/p' "$yml")
wanted=''
for package in $packages; do
  n=$(grep -c "^$package " <<<"$found" || :)
  [ "$n" -gt 0 ] || die "$yml runs no part of $package, which is in the list in scripts/mutants.sh"
  for ((k = 1; k <= n; k++)); do wanted+="$package $k/$n"$'\n'; done
done
[ "$(sort <<<"$found")" = "$(sort <<<"$wanted")" ] ||
  die "$yml must run, for each package of \"$packages\", the parts 1/N to N/N once each, and nothing else. It runs:
$found"
if [ "${1-}" = matrix ]; then
  echo "ok      $yml runs every part of every package of the list"
  exit 0
fi

# One of them may be asked for, and one part of it, so that CI can run each as a job of its own.
part=${2-}
if [ $# -gt 0 ]; then
  [[ " $packages " == *" $1 "* ]] || die "$1 is not in the list in scripts/mutants.sh"
  packages=$1
fi
if [ -z "$packages" ]; then
  echo "NOTE    no package is listed yet: nothing was mutated"
  exit 0
fi
# Every change is compiled, and Go keeps all of it for days: over a gigabyte for
# each run. One folder for that and for all temporary files, removed at the end,
# keeps the disk free.
own=$(mktemp -d)
trap '[[ $? == 0 ]] || ended=1; rm -rf "$own"; [[ ${ended-} ]] || exit 1' EXIT
export GOCACHE="$own/cache" TMPDIR="$own"

# A listed folder that is gone makes this fail.
failed=0
for package in $packages; do
  go run ./internal/tools/mutate ${part:+-part "$part"} "$package" || failed=1
done
ended=1
exit "$failed"
