#!/usr/bin/env bash
# Holds the jobs of check.yml that decide whether a change is green against what they must be, and the two
# that wait for them against what they wait for.
# Why: the rules of main ask for the job "check" alone. A job that may fail ("continue-on-error"), a step that
# is passed over ("if: false") or a "check" that is passed over after a failure all look green.
# What would go wrong if it were wrong: a change could be merged without a check having passed.
# A change of one of these jobs is made here too, on purpose. The jobs "code" and "kills" both run this, so
# that it is still run when one of the two is switched off. It cannot see what stands outside these jobs.
# Usage: check-yml-test.sh
# Comments are left out, and so is which commit of an action is pinned.
# shellcheck disable=SC2001,SC2016,SC2329
set -euo pipefail
CDPATH='' cd "$(dirname "${BASH_SOURCE[0]}")/.."
yml=.github/workflows/check.yml
failed=0
is() { # is MEANING command... : what the command prints is shown when it fails
  local meaning=$1 said
  shift
  if said=$("$@" 2>&1); then echo "pass    $meaning"; else
    echo "FAIL    $meaning"
    sed 's/^/        /' <<<"$said"
    failed=1
  fi
}
job() {
  awk -v head="  $1:" '/^  [a-z]/ { on = $0 == head } on && !/^ *(#|$)/' "$yml" |
    sed -e 's/@[0-9a-f]\{40\}/@PINNED/' -e 's/  *# [^"'"'"']*$//'
}
same() { diff <(job "$1") -; } # same JOB, with what it must be on standard input
line() { grep -qxF "$2" <<<"$(job "$1")"; }

is "the job code is as written here" same code <<'JOB'
  code:
    runs-on: ubuntu-latest
    timeout-minutes: 20
    outputs:
      verdicts: ${{ steps.affected.outputs.verdicts }}
    steps:
      - uses: actions/checkout@PINNED
        with:
          persist-credentials: false
          fetch-depth: 2
      - uses: astral-sh/setup-uv@PINNED
        with:
          version: "0.9.18"
          enable-cache: false
      - uses: actions/setup-go@PINNED
        with:
          go-version-file: go.mod
          cache-dependency-path: go.mod
      - id: affected
        shell: bash
        run: |
          git diff --name-only --no-renames HEAD^1 HEAD | tee /dev/stderr | scripts/verdicts-affected.sh | sed 's/^/verdicts=/' >> "$GITHUB_OUTPUT"
          cat "$GITHUB_OUTPUT"
      - run: make check-code
JOB
is "the job plants is as written here" same plants <<'JOB'
  plants:
    runs-on: ubuntu-latest
    timeout-minutes: 20
    steps:
      - uses: actions/checkout@PINNED
        with:
          persist-credentials: false
      - uses: astral-sh/setup-uv@PINNED
        with:
          version: "0.9.18"
          enable-cache: false
      - uses: actions/setup-go@PINNED
        with:
          go-version-file: go.mod
          cache-dependency-path: go.mod
      - run: make check-plants
        env:
          PLANTS_AT_ONCE: "4"
JOB
is "the job kills is as written here" same kills <<'JOB'
  kills:
    needs: code
    runs-on: ubuntu-latest
    timeout-minutes: 10
    steps:
      - uses: actions/checkout@PINNED
        with:
          persist-credentials: false
      - uses: actions/setup-go@PINNED
        with:
          go-version-file: go.mod
          cache-dependency-path: go.mod
      - run: make check-kills
JOB
is "the job check is as written here" same check <<'JOB'
  check:
    needs: [code, plants, kills]
    if: ${{ always() }}
    runs-on: ubuntu-latest
    timeout-minutes: 5
    steps:
      - run: echo "code $CODE, plants $PLANTS, kills $KILLS" && [ "$CODE $PLANTS $KILLS" = "success success success" ]
        env:
          CODE: ${{ needs.code.result }}
          PLANTS: ${{ needs.plants.result }}
          KILLS: ${{ needs.kills.result }}
JOB
# No more than two jobs run here at once.
is "the job specs waits for plants" line specs '    needs: plants'
is "the job mutants waits for all of them" line mutants '    needs: [code, check, specs]'

recipe() { sed -n "/^$1:/,/^\$/p" Makefile | grep "$(printf '^\t')" | tr -d '\t'; }
is "make check runs the kills too" grep -q '^check: check-code check-plants check-kills ' Makefile
is "make check-code runs this" grep -q '^check-code: .* check-yml ' Makefile
is "and so does make check-kills" grep -q '^check-kills: check-yml ' Makefile
is "which is the test of the script, then the script" diff <(recipe check-kills) \
  <(printf '%s\n' scripts/kills-test.sh "scripts/kills.sh processes")
exit "$failed"
