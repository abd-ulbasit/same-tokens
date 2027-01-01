#!/usr/bin/env bash
# Holds check.yml against the sha256 of the text that was looked at, and the Makefile against what the jobs
# rely on in it. The rules of main ask for two jobs, "check" and "specs", and GitHub counts a job or step that
# was passed over, or that may fail, as green. What to look at when check.yml changes:
#   - "check" is green only when "code", "kills", "specs" and every part of "slow" passed: it needs all of
#     them, compares all of them, and runs also after a failure ("if: always()"). The one other green: on a
#     push to main, "before" said yes (see scripts/already-checked.sh) and all four were skipped.
#   - "specs" runs "make specs", which is the model.
#   - "code", "kills", "specs" and "slow" are skipped for that yes and for nothing else: "!cancelled()", so
#     that a "before" that was skipped or failed does not skip them. "before" runs on a push to main alone.
#   - No other job or step is skipped ("if:"), and none may fail ("continue-on-error").
#   - Nothing above "jobs:" changes how a step runs ("env:", "defaults:").
#   - No second job is called "check" or "specs", and each job runs its make command as it is.
#   - Each night it runs on main with nothing left out ("schedule:", and "before" does not run there).
#   - Pull requests run it only into main (see scripts/already-checked.sh).
#   - "code" also runs the tests of plant.sh and of the Go checks, which the parts in "slow" leave out.
#   - The matrix of "slow" holds the plants in parts 1/N to N/N, and the mutation parts, which
#     scripts/mutants.sh holds against its list. Each entry's name says what it runs.
#   - No more than 8 jobs run at once: "specs", then "kills", then "code", and beside them "slow" with its
#     max-parallel.
# Why one sum and not the parts: there are too many places where one line makes a job green to name them all.
# What would go wrong if it were wrong: a change could be merged without a check having passed.
# The jobs "code" and "kills" both run this, so that it is still run when one of the two is switched off. It
# looks at no other workflow. It is there for slips, not for somebody who wants to get round it: a Makefile with
# another SHELL, or with "-" before a command, is for the review to see.
# Usage: check-yml-test.sh
# shellcheck disable=SC2016,SC2034,SC2329 # names in quotes are read by eval
set -euo pipefail
CDPATH='' cd "$(dirname "${BASH_SOURCE[0]}")/.."
yml=.github/workflows/check.yml
wanted=d6cef82433bc6738a2280ad2e9d56fa9c3b03949434624963fa91f6955c16050
failed=0

is() { # is MEANING command...
  local meaning=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "pass    $meaning"; else
    echo "FAIL    $meaning"
    failed=1
  fi
}
# The text without comments, empty lines and which commit of an action is pinned: these may change freely.
text() {
  awk '!/^ *(#|$)/' "$1" |
    sed -e '/uses:/s/@[0-9a-f]\{40\}/@PINNED/' -e 's/  *# [^"'"'"']*$//'
}
sum() { text "$1" | shasum -a 256 | cut -d' ' -f1; }

now=$(sum "$yml")
# It ends a line for YAML and not for awk and sed, so what stands behind it could pass for a comment.
is "check.yml holds no carriage return" eval '! grep -q "$(printf "\r")" "$yml"'
is "check.yml is the text that was looked at" test "$now" = "$wanted"
[[ $now == "$wanted" ]] || cat <<SAY
        $yml is not the text that was looked at. Look whether "check" and "specs" can now be green
        without "code", "kills", "slow" and the model having passed, and whether more than 8 jobs run
        at once. The comment at the top of scripts/check-yml-test.sh lists what to look for. Then write
        this into it: wanted=$now
SAY

# The same workflow with another comment, another version and another pinned commit.
other() {
  echo "# another comment"
  echo
  sed -e 's/@[0-9a-f]\{40\} # v.*$/@0000000000000000000000000000000000000000 # v999/' "$yml"
}
is "another comment or pinned commit is made up to be tried" eval '! cmp -s <(other) "$yml"'
is "another comment or pinned commit changes nothing" test "$(sum <(other))" = "$now"

# What holds "check", run as the job runs it, with each way the jobs can end. This still holds when the sum
# above was renewed without a good look.
line=$(sed -n '/^  check:$/,/^  slow:$/s/^      - run: //p' "$yml")
green() { # green EVENT BEFORE CHECKED CODE KILLS SPECS SLOW
  [[ -n $line ]] && EVENT=$1 BEFORE=$2 CHECKED=$3 CODE=$4 KILLS=$5 SPECS=$6 SLOW=$7 bash -e -c "$line"
}
red() { ! green "$@"; }
ran=(success success success success) left=(skipped skipped skipped skipped)
is "check is green when all jobs passed" green pull_request skipped '' "${ran[@]}"
for job in 0 1 2 3; do
  for end in failure cancelled skipped ''; do
    results=("${ran[@]}")
    results[job]=$end
    is "check is red when job $job of code, kills, specs, slow ends '$end'" red pull_request skipped '' "${results[@]}"
  done
  results=("${left[@]}")
  results[job]=failure
  is "check is red on main when job $job failed, also with the yes" red push success yes "${results[@]}"
done
is "check is green on main with the yes and nothing run" green push success yes "${left[@]}"
is "check is red on main when nothing ran without the yes" red push success no "${left[@]}"
is "or with no answer" red push failure '' "${left[@]}"
is "or when before did not pass" red push failure yes "${left[@]}"
is "check is red when nothing ran on a pull request" red pull_request success yes "${left[@]}"
is "check is red at night when nothing ran" red schedule skipped '' "${left[@]}"
is "also with a yes" red schedule success yes "${left[@]}"
schedule=$(sed -n '/^on:$/,/^permissions:$/p' "$yml" | grep -A1 -x '  schedule:' || :)
nightly() { grep -qx '    - cron: "23 21 \* \* \*"' <<<"$schedule"; }
is "the full set runs on main each night" nightly
# Outside a pull request the group is the run's own: a push must not end the run at night.
is "no push ends a run on main" test "$(grep -A2 -x 'concurrency:' "$yml" | sed -n 's/^  group: //p')" = \
  "check-\${{ github.event.pull_request.number || github.run_id }}"
is "before runs on a push to main alone" test "$(sed -n '/^  before:$/,/^    runs-on:/s/^    if: //p' "$yml")" = \
  "github.event_name == 'push' && github.ref == 'refs/heads/main'"

pulls() { sed -n '/^  pull_request:$/,/^  workflow_dispatch:$/p' "$yml"; }
is "a pull request runs it only into main" eval 'pulls | grep -qx "    branches: \[main\]"'
is "the matrix of slow runs every part of every mutated package" scripts/mutants.sh matrix

# The entries of the matrix of "slow". A name that says one thing and runs another would hide a part.
entries=$(sed -n '/^  slow:$/,/^  specs:$/s/^          - //p' "$yml")
plants='^\{name: "plants ([0-9]+/[0-9]+)", run: "check-plants PLANTS_PART=\1"\}$'
mutants='^\{name: "mutants ([a-z/]+) ([0-9]+/[0-9]+)", run: "mutants PACKAGE=\1 PART=\2"\}$'
is "each entry of slow is a part of the plants or of the mutants, as its name says" \
  eval '[ -n "$entries" ] && ! grep -vE -e "$plants" -e "$mutants" <<<"$entries"'
found=$(sed -n 's/.*PLANTS_PART=\([0-9/]*\)"}$/\1/p' <<<"$entries" | sort)
n=$(grep -c . <<<"$found" || :)
wanted_parts=$(for ((k = 1; k <= n; k++)); do echo "$k/$n"; done | sort)
is "the plants are run in the parts 1/N to N/N, once each" \
  eval '[ "$n" -gt 0 ] && [ "$found" = "$wanted_parts" ]'
after() { sed -n "/^  $1:\$/,/^    steps:\$/s/^    needs: //p" "$yml"; }
is "kills follows specs, and code follows kills" test "$(after kills) $(after code)" = "[before, specs] [before, kills]"
most=$(sed -n 's/^ *max-parallel: \([0-9]*\).*/\1/p' "$yml")
is "at most 8 jobs run at once: slow, and one beside it" eval '[ -n "$most" ] && [ "$((most + 1))" -le 8 ]'

recipe() { sed -n "/^$1:/,/^\$/p" Makefile | grep "$(printf '^\t')" | tr -d '\t'; }
is "make check runs the kills too" grep -q '^check: check-code check-plants check-kills ' Makefile
is "make check-code runs this" grep -q '^check-code: .* check-yml ' Makefile
is "and so does make check-kills" grep -q '^check-kills: check-yml ' Makefile
is "which is the test of the script, then the script" diff <(recipe check-kills) \
  <(printf '%s\n' scripts/kills-test.sh "scripts/kills.sh processes")
# The gates, with a "go" that only writes down what it was asked and fails where it is told to. So it does not
# matter how the Makefile loses a gate or a failure: another recipe, a prefix, another shell.
is "make check-code asks the gates" grep -qE '^check-code: [^#]* gate( |$)' Makefile
is "a file called gate does not stand in for them" grep -qE '^\.PHONY: [^#]* gate( |$)' Makefile
tmp=$(mktemp -d)
trap '[[ $? == 0 ]] || ended=1; rm -rf "$tmp"; [[ ${ended-} ]] || exit 1' EXIT
printf '%s\n' '#!/bin/sh' 'echo "$*" >>"$ASKED"' '[ "$(grep -c . "$ASKED")" != "$FAILS" ]' >"$tmp/go"
chmod +x "$tmp/go"
gates() { # gates N: make gate, where the call number N fails
  : >"$tmp/asked"
  PATH=$tmp:$PATH ASKED=$tmp/asked FAILS=$1 make gate
}
is "make gate passes when every gate passes" gates 0
is "and it asks these, each once" diff "$tmp/asked" - <<'GATES'
run ./cmd/gate milestone-1 results/mac
run ./cmd/gate evidence results/runner
run ./cmd/gate evidence results/larger
run ./cmd/gate tables results
run ./cmd/gate milestone-5 results
run ./cmd/gate vllm results/vllm
GATES
for ((i = 1; i <= 6; i++)); do
  is "make gate fails when gate $i does, and still asks them all" eval '! gates "$i" && test "$(grep -c . "$tmp/asked")" = 6'
done
# Either of the two makes a failed command of a recipe count for nothing, or not run at all.
is "no recipe of the Makefile may fail unseen" eval '! grep -qE "\.IGNORE|MAKEFLAGS" Makefile'
ended=1
exit "$failed"
