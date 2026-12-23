#!/usr/bin/env bash
# Change the code that decides a verdict one place at a time; a test must fail
# each time. See internal/tools/mutate. A change that may survive is listed, with
# its reason, in mutants.txt in the package's folder.
set -euo pipefail
cd "$(dirname "$0")/.."

# The folders of the packages that decide a verdict, separated by spaces.
# Empty until internal/judge is written: the change that adds it lists it here.
packages="internal/judge"

# So that the judge cannot be written, or unlisted, without being mutated.
if [ -n "$(find internal/judge -name '*.go' 2>/dev/null)" ] && [[ " $packages " != *" internal/judge "* ]]; then
  echo "mutants: internal/judge has Go files but is not in the list in scripts/mutants.sh" >&2
  exit 1
fi
if [ -z "$packages" ]; then
  echo "NOTE    no package is listed yet: nothing was mutated"
  exit 0
fi
# Every change is compiled, and Go keeps all of it for days: over a gigabyte for
# each run. A cache of its own, removed at the end, keeps the disk free.
GOCACHE=$(mktemp -d)
export GOCACHE
trap 'rm -rf "$GOCACHE"' EXIT

# A listed folder that is gone makes this fail.
failed=0
for package in $packages; do
  go run ./internal/tools/mutate "$package" || failed=1
done
exit "$failed"
