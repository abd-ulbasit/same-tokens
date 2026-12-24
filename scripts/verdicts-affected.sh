#!/usr/bin/env bash
# Reads changed file names, one on each line, and prints "yes" when one of them could change what the mutation
# jobs find, "no" when none can. check.yml asks it for drafts and for main; before a merge both jobs always run.
#
# Why: the two jobs take about 20 minutes and look at the packages that decide a verdict, nothing else.
# If it were wrong, a draft would look fine and turn red only when it is ready. So the list below names what
# cannot matter, and every name it does not know counts as "yes". So does an empty list: then the comparison went wrong.
set -euo pipefail

affected=no files=0
while IFS= read -r file; do
  files=$((files + 1))
  case $file in
    docs/* | results/* | specs/* | reference/* | README.md | CLAUDE.md | LICENSE) ;;
    cmd/* | internal/fake/* | internal/llama/* | internal/server/* | internal/situations/*) ;;
    internal/weights/* | internal/sums/* | internal/memory/* | internal/engine/* | internal/answer/*) ;;
    plants/* | scripts/plant.sh | scripts/plant-test.sh) ;;
    scripts/llama-tables.sh | scripts/llama-tables-test.sh) ;;
    .github/workflows/models.yml | .github/workflows/reference.yml | .github/workflows/runner-table.yml) ;;
    *) affected=yes ;;
  esac
done
[ "$files" -gt 0 ] || affected=yes
echo "$affected"
