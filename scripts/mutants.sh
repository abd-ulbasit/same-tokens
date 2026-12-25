#!/usr/bin/env bash
# Change the code that decides a verdict one place at a time; a test must fail
# each time. See internal/tools/mutate. A change that may survive is listed, with
# its reason, in mutants.txt in the package's folder.
# Usage: mutants.sh [package folder], all listed ones without it.
set -euo pipefail
cd "$(dirname "$0")/.."

# The folders of the packages that decide a verdict, separated by spaces.
packages="internal/judge internal/gate internal/verdict internal/handover"

# So that the judging code cannot be written, or unlisted, without being mutated.
for judging in internal/judge internal/gate internal/verdict internal/handover; do
  if [ -n "$(find "$judging" -name '*.go' 2>/dev/null)" ] && [[ " $packages " != *" $judging "* ]]; then
    echo "mutants: $judging has Go files but is not in the list in scripts/mutants.sh" >&2
    exit 1
  fi
done
# CI runs a job for each package that check.yml names. One that only stands here
# would never be mutated there, and nobody would notice.
jobs=$(sed -n 's/^ *package: \[\(.*\)\]$/\1/p' .github/workflows/check.yml | tr -d ',')
if [ "$jobs" != "$packages" ]; then
  echo "mutants: .github/workflows/check.yml runs \"$jobs\", the list in scripts/mutants.sh is \"$packages\"" >&2
  exit 1
fi
# One of them may be asked for, so that CI can run each as a job of its own.
if [ $# -gt 0 ]; then
  if [[ " $packages " != *" $1 "* ]]; then
    echo "mutants: $1 is not in the list in scripts/mutants.sh" >&2
    exit 1
  fi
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
trap 'rm -rf "$own"' EXIT
export GOCACHE="$own/cache" TMPDIR="$own"

# A listed folder that is gone makes this fail.
failed=0
for package in $packages; do
  go run ./internal/tools/mutate "$package" || failed=1
done
exit "$failed"
