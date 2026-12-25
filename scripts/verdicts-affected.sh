#!/usr/bin/env bash
# Reads changed file names, one on each line, and prints "yes" when one of them could change what the mutation
# jobs find, "no" when none can. check.yml asks it for drafts and for main; before a merge they all run.
#
# Why: the mutation jobs take up to about 20 minutes and look at the packages that decide a verdict, nothing else.
# If it were wrong, a draft would look fine and turn red only when it is ready. So the list below names what
# cannot matter, and every name it does not know counts as "yes". So does an empty list: then the comparison went wrong.
set -euo pipefail

affected=no files=0
while IFS= read -r file; do
  files=$((files + 1))
  case $file in
    # internal/verdict's tests read the reference's own files.
    reference/*.json) affected=yes ;;
    docs/* | results/* | specs/* | reference/* | README.md | CLAUDE.md | LICENSE) ;;
    # Not here: internal/fake and the engine's packages. internal/judge's tests play a run of the fake server.
    cmd/* | internal/llama/* | internal/server/* | internal/situations/*) ;;
    plants/* | scripts/plant.sh | scripts/plant-workers.sh | scripts/plant-test.sh | scripts/plant-test-atonce.sh) ;;
    scripts/llama-tables.sh | scripts/llama-tables-test.sh | scripts/engine.sh | scripts/engine-test.sh) ;;
    scripts/engine-test-lib.sh | scripts/engine-speed.sh | scripts/engine-speed-test.sh) ;;
    .github/workflows/engine.yml | .github/workflows/reference.yml | .github/workflows/runner-table.yml) ;;
    scripts/together.sh | scripts/together-test.sh | scripts/kills.sh | scripts/kills-test.sh | scripts/check-yml-test.sh) ;;
    *) affected=yes ;;
  esac
done
[ "$files" -gt 0 ] || affected=yes
echo "$affected"
