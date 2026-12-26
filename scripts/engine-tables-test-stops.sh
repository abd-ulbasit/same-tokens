# The part about signals, of engine-tables-test.sh: read by it, not run by itself.
# shellcheck shell=bash disable=SC2329,SC2154,SC2034,SC2016

if part signals; then
# held AT ARGUMENT: starts the script and returns when the played program AT waits, so that the signal is
# surely there. Nothing here depends on which process is faster.
held() {
  mkfifo "$CODES/ready" && exec 9<>"$CODES/ready"
  set -m
  # A test that is started with HUP ignored, as under nohup, would hand that on, and bash cannot undo it.
  perl -e '$SIG{HUP} = "DEFAULT"; exec @ARGV or exit 3' "$repo/scripts/engine-tables.sh" "$2" >"$tmp/out" 2>&1 &
  script=$!
  set +m
  is "$1 is reached" read -r -t "$GUARD" -u 9
}
# The trap that holds signals back while the lock is made must be gone by now: with it a stop that comes between
# two programs is only noted, and the run goes on.
tiny && with stop-at-rm && run tables
is "a stop between two programs ends it with 2" test "$status" = 2
is "and starts no tool, and leaves no lock" eval '[[ $(grep -c "^sametokens" "$CALLS") == 0 ]] && unlocked'
is "and no old table stays" gone "$out" safe fast
# A stop while the old files are removed: all of them go, not only those before the stop.
tiny && with stop-old-rm && grouped
is "a stop while the old files are removed ends it with 2" test "$status" = 2
is "and leaves no half of the old pair" gone "$out" safe fast
is "and starts nothing" test ! -s "$CALLS"
# The two cases that a mistake can make wait come first: with a short GUARD the loop ends at the first failure.
for stopped in "TERM ends wait price" "TERM deaf safe tables" "INT ends safe tables" "TERM ends safe tables" \
  "HUP ends safe tables" "TERM ends fast tables" "TERM ends show-safe tables" "TERM ends go tables" \
  "TERM ends price price" "-INT ends safe tables"; do
  read -r signal kind at what <<<"$stopped"
  tiny && with "hang-$at" "$kind"
  [[ $at != wait ]] || with uptime "load averages: 9.00 9.00 9.00"
  held "$at" "$what"
  # -INT goes to the whole group, as Ctrl-C from a terminal does.
  if [[ $signal == -* ]]; then kill "$signal" -- "-$script"; else kill -"$signal" "$script"; fi
  status=0 && { wait "$script" || status=$?; }
  is "stopped with $signal at $at, a program that $kind: it ends with 2" test "$status" = 2
  is "and nothing goes on running" all_gone
  is "without waiting for the program to end by itself" test ! -e "$CODES/ran-out"
  is "and no lock stays" unlocked
  is "and the lock was held until each program was told to stop" test ! -e "$CODES/unlocked-early"
  case $at in
    safe | go) is "and no table, old or half made" gone "$out" safe fast ;;
    show-safe) is "and no table without its results file" gone "$out" safe fast ;;
    fast) is "and no table, also not the one made before it" gone "$out" safe fast ;;
    price | wait) is "and no price, old or half made" gone "$out" price ;;
  esac
  exec 9>&-
  [[ $GUARD == 120 || $failed == 0 ]] || break
done
fi
