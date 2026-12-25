#!/usr/bin/env bash
# Holds check.yml against the sha256 of the text that was looked at, and the Makefile against what the jobs
# rely on in it. The rules of main ask for two jobs, "check" and "specs", and GitHub counts a job or step that
# was passed over, or that may fail, as green. What to look at when check.yml changes:
#   - "check" is green only when "code", "plants" and "kills" passed: it needs all three, compares all three,
#     and runs also after a failure ("if: always()").
#   - "specs" runs "make specs", which is the model.
#   - No job or step of these is skipped ("if:") or may fail ("continue-on-error").
#   - Nothing above "jobs:" changes how a step runs ("env:", "defaults:").
#   - No second job is called "check" or "specs", and each job runs its make command as it is.
#   - No more than two jobs run at once, "mutants" included.
# Why one sum and not the parts: there are too many places where one line makes a job green to name them all.
# What would go wrong if it were wrong: a change could be merged without a check having passed.
# The jobs "code" and "kills" both run this, so that it is still run when one of the two is switched off. It
# looks at no other workflow. It is there for slips, not for somebody who wants to get round it: a Makefile with
# another SHELL, or with "-" before a command, is for the review to see.
# Usage: check-yml-test.sh
# shellcheck disable=SC2016,SC2329
set -euo pipefail
CDPATH='' cd "$(dirname "${BASH_SOURCE[0]}")/.."
yml=.github/workflows/check.yml
wanted=cc1825fefc99fefc74266a4cd42e01273710c4d346281056b4e42bb194b56237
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
        without "code", "plants", "kills" and the model having passed, and whether more than two jobs run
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

recipe() { sed -n "/^$1:/,/^\$/p" Makefile | grep "$(printf '^\t')" | tr -d '\t'; }
is "make check runs the kills too" grep -q '^check: check-code check-plants check-kills ' Makefile
is "make check-code runs this" grep -q '^check-code: .* check-yml ' Makefile
is "and so does make check-kills" grep -q '^check-kills: check-yml ' Makefile
is "which is the test of the script, then the script" diff <(recipe check-kills) \
  <(printf '%s\n' scripts/kills-test.sh "scripts/kills.sh processes")
# Either of the two makes a failed command of a recipe count for nothing, or not run at all.
is "no recipe of the Makefile may fail unseen" eval '! grep -qE "\.IGNORE|MAKEFLAGS" Makefile'
exit "$failed"
