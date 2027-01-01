#!/usr/bin/env bash
# A script that stops half way must not end with 0.
#
# macOS has bash 3.2. There an unset variable ends a script that has a trap for EXIT with 0, as if all was well. The
# trap cannot see it either: the code is 0 already. So each such script says ended=1 when it is through, and its trap
# turns a 0 without that into another code. This looks at every script for both.
#
# What it does not see: an ended=1 that stands too early, one that is missing before one of several good ends (then a
# good run ends with 1, which the test of that script must see), and a trap that does not begin its line, goes over two
# lines or says 0 for EXIT.
set -euo pipefail
cd "$(dirname "$0")/.."

# The words as they stand in the traps. The last is for a trap that is the function leave.
# shellcheck disable=SC2016
first='[[ $? == 0 ]] || ended=1;' last='[[ ${ended-} ]] || exit 1' inside='[[ $status != 0 || ${ended-} ]] || status=2'
failed=0 seen=0

# ends WANT COMMAND: a script with these words in its trap that runs COMMAND must end with WANT.
ends() {
  local got=0
  "$BASH" -c "set -euo pipefail; trap '$first $last' EXIT; $2" 2>/dev/null || got=$?
  [[ $got == "$1" ]] || { echo "FAIL    a script that runs '$2' ends with $got, want $1"; failed=1; }
}
# shellcheck disable=SC2016 # bash -c reads it
ends 1 ': "$never_set"'
ends 1 'exit 0'
ends 3 'exit 3'
ends 0 'ended=1; exit 0'

# holds FILE LINE: the trap in LINE has one of the two forms, whole.
holds() {
  [[ $2 == *"trap '$first "*"; $last' EXIT" ]] || { [[ $2 == "trap leave EXIT" ]] && grep -qF -e "$inside" "$1"; }
}

while IFS= read -r file; do
  # Whatever happens to this one, it says "no" and ends with 0: then everything is checked.
  [[ $file != scripts/already-checked.sh ]] || continue
  traps=$(grep -E '^ *trap .*EXIT' "$file") || continue
  seen=$((seen + 1))
  while IFS= read -r line; do
    holds "$file" "$line" || { echo "FAIL    $file may end with 0 half way, with this trap: $line"; failed=1; }
  done <<<"$traps"
  # The trap has the same words, so its own line does not count.
  awk '!/^ *trap / && /(^|[ ;])ended=1/ { said = 1 } END { exit !said }' "$file" ||
    { echo "FAIL    $file never says that it is through"; failed=1; }
done < <(find . \( -name .git -o -name .cache -o -name node_modules \) -prune -o -name '*.sh' -print | cut -c3-)
((seen)) || { echo "FAIL    no script with a trap for EXIT was found"; failed=1; }
((failed)) || echo "ok      none of the $seen scripts with a trap for EXIT ends with 0 half way"
exit "$failed"
