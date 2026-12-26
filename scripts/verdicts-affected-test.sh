#!/usr/bin/env bash
# Tests the list in verdicts-affected.sh against the repository: every file that the mutated packages are built
# from, or that their tests read, must give "yes". So a new import cannot make the list wrong unseen.
set -euo pipefail
cd "$(dirname "$0")/.."
failed=0

gives() { # gives yes|no FILE...
  local want=$1 got
  shift
  got=$(printf '%s\n' "$@" | scripts/verdicts-affected.sh)
  if [ "$got" != "$want" ]; then
    echo "verdicts-affected-test: $*: got $got, want $want" >&2
    failed=1
  fi
}

packages=$(sed -n 's/^packages="\(.*\)"$/\1/p' scripts/mutants.sh)
[ -n "$packages" ] || { echo "verdicts-affected-test: no packages in scripts/mutants.sh" >&2; exit 1; }
read -ra folders <<<"$packages"

# What they are built from, tests included.
module=$(go list -m)
built=$(go list -test -deps -f '{{with .Module}}{{$.ImportPath}}{{end}}' "${folders[@]/#/./}" | sed 's/ .*//; s/\.test$//; s/_test$//' | sort -u)
[ "$(wc -w <<<"$built")" -ge "${#folders[@]}" ] || { echo "verdicts-affected-test: go list named too few packages" >&2; exit 1; }
for package in $built; do gives yes "${package#"$module"/}/any.go"; done

# What their tests read by name. This finds only paths written as "../../name": write them so.
for file in $(grep -rhoE '"\.\./\.\./[^"]+"' "${folders[@]}" | tr -d '"' | sort -u); do gives yes "${file#../../}"; done

# What runs them.
for file in go.mod Makefile .github/workflows/check.yml scripts/mutants.sh scripts/check-go.sh \
  scripts/check-go-test.sh internal/tools/mutate/main.go; do gives yes "$file"; done

gives yes a/new/folder/file.go
gives yes docs/PRD.md internal/judge/table.go README.md
gives yes "docs"
gives no docs/PRD.md README.md cmd/sametokens/main.go internal/llama/client.go results/mac/q8_0-one.txt
gives no .github/workflows/reference.yml .github/workflows/engine.yml scripts/engine.sh scripts/engine-test.sh
gives no scripts/engine-test-lib.sh scripts/engine-speed.sh scripts/engine-speed-test.sh
gives no scripts/together.sh scripts/together-test.sh
gives no scripts/kills.sh scripts/kills-test.sh scripts/check-yml-test.sh
gives no internal/situations/run.go internal/server/process.go plants/shift-by-15.txt scripts/plant.sh
[ "$(scripts/verdicts-affected.sh </dev/null)" = yes ] || { echo "verdicts-affected-test: no file at all must give yes" >&2; failed=1; }

[ "$failed" -eq 0 ] && echo "ok      the list of what cannot change a verdict"
exit "$failed"
