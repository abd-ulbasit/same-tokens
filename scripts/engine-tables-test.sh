#!/usr/bin/env bash
# Runs engine-tables.sh in copies of the repository, with a played go, a played tool that stands for sametokens
# and its engines, and a made-up model: no Go build of ours is run, no engine, no network.
# What would go wrong if it were wrong: a table of an earlier run could stand in results/ for one that was
# stopped, a refused one could be published, or an engine could be left running, and every change would look
# checked.
# Usage: engine-tables-test.sh [PART]. All parts without it: a plant needs only the part that catches it.
# Checks are passed to "is" by name. The played programs are in engine-tables-test-lib.sh, the parts about what
# is published in engine-tables-test-copy.sh, and the signals part in engine-tables-test-stops.sh.
# shellcheck disable=SC2329,SC2154,SC2034,SC2016
set -euo pipefail
# shellcheck source=scripts/engine-tables-test-lib.sh
. "$(dirname "$0")/engine-tables-test-lib.sh"

if part tables; then
tiny && run
is "two tables that count end with 0" ends 0 "safe.json"
is "they are in results/engine-mac, and are this run's" new "$out" safe fast
is "the price of the Mac stays" old "$out" price
is "the runner's folder is not touched" old "$repo/results/engine-runner" safe
is "the programs are built without paths" diff <(grep '^go ' "$CALLS" | sed 's/.*-o [^ ]*bin\///') \
  <(printf '%s\n' "engine ./cmd/engine" "sametokens ./cmd/sametokens")
is "with -trimpath and -buildvcs=false" test "$(grep -c '^go build -trimpath -buildvcs=false -o ' "$CALLS")" = 2
ask="-server engine -questions questions/48-apart.json -memory 256 -low-memory 80"
is "the commands are the design's, and each table comes from show" diff <(asked) <(printf '%s\n' \
  "run $ask -o safe.json -- $engine" "show safe.json" \
  "run $ask -cuts 64 -o fast.json -- $engine -break-rule-1" "show fast.json")
is "no table is put on the screen" eval '! says "new table"'
is "the lock is gone" unlocked
is "the Mac is kept awake while it runs" grep -q '^-i -w [0-9]' "$CODES/awake"
is "and the script does not wait for what keeps it awake" test ! -e "$CODES/awake-waited-for"
# logs WHAT: each call of that kind has its logs in the folder of this call, not in results/.
logs() { [[ $(grep -c "^sametokens $1 .* -logs \.cache/engine-tables/$2-[A-Za-z0-9]*/logs-" "$CALLS") == "$(tools "$1")" ]]; }
is "the logs of the tables are beside the records" logs run tables
# A stop that arrives right after the program that keeps the Mac awake has started, for a script that keeps it
# as a job of its own until a "disown".
tiny && echo 'disown() { kill -TERM "$$"; builtin disown "$@"; }' >"$CODES/bash-env"
BASH_ENV=$CODES/bash-env run
is "a stop just after that start does not make it wait either" test ! -e "$CODES/awake-waited-for"
tiny && MACHINE="Linux x86_64" run
is "on Linux they go to results/engine-runner" new "$repo/results/engine-runner" safe fast
is "and the Mac's folder is not touched" old "$out" safe
is "and nothing is asked to keep a Mac awake" test ! -e "$CODES/awake"
tiny && run tables "$tmp/named"
is "a folder that is named gets them" new "$tmp/named" safe fast
is "and results/ is not touched" old "$out" safe
tiny && spoiled run
is "settings from outside reach neither the build nor the tool" eval 'clean "$CODES/goenv" && clean "$CODES/env"'
is "go is told to read no settings file and to use no C" \
  test "$(grep -cxE 'GOENV=off|CGO_ENABLED=0' "$CODES/goenv")" = 4
fi

if part start; then
# An unset variable ends a script with 0 in the bash of macOS. "exit 0" stands for it: every bash knows that.
tiny
sed 's/^trap leave EXIT$/&; exit 0/' "$here/scripts/engine-tables.sh" >"$repo/scripts/engine-tables.sh"
run
is "a script that stops half way is no pass" test "$status" = 2
for args in "" "both" "tables a b"; do
  # shellcheck disable=SC2086
  tiny && status=0 && { "$repo/scripts/engine-tables.sh" $args >"$tmp/out" 2>&1 || status=$?; }
  is "'$args' is not understood" ends 2 "usage: engine-tables.sh"
  is "and nothing is removed" old "$out" safe
done
tiny && run tables ""
is "a folder with an empty name is refused" ends 2 "usage: engine-tables.sh"
tiny && MACHINE="SunOS sparc" run
is "another system has no results folder" ends 2 "no results folder for SunOS"
tiny && MACHINE="SunOS sparc" run tables "$tmp/sun"
is "but takes a folder that is named" ends 0 "safe.json"
tiny && PROCESSORS=2 run
is "a machine with too few processors is told at the start" ends 2 "there are 2 processors here"
is "and nothing is removed or started" eval 'old "$out" safe && [[ ! -s $CALLS ]]'
tiny && rm "${repo:?}/.cache/hf/hub/m/snapshots/c/model.safetensors" && run
is "without the model it ends with 2" ends 2 "run 'make reference'"
is "with nothing started" test ! -s "$CALLS"
is "and no old table left, which could pass for this run" gone "$out" safe fast
is "and no lock" unlocked
tiny && echo x >>"$repo/.cache/hf/hub/m/blobs/it" && run
is "a model with another sha256 is not taken" ends 2 "(1 model files with another one): run 'make reference'"
is "with nothing started" test ! -s "$CALLS"
tiny && : >"$CODES/go" && run
is "a build that fails ends with 2" ends 2 "building cmd/engine failed"
is "and leaves no old table" gone "$out" safe fast
fi

if part lock; then
lock_tests engine-tables.sh
# A stop at the moment the lock file is made: the played ":" is what makes it, and sends TERM, to the script
# alone and to its whole group as a terminal does.
for to in '"$$"' '-- "-$$"'; do
  tiny && echo ":() { kill -TERM $to; }" >"$CODES/bash-env"
  set -m
  BASH_ENV=$CODES/bash-env "$repo/scripts/engine-tables.sh" tables >"$tmp/out" 2>&1 &
  script=$!
  set +m
  status=0 && { wait "$script" || status=$?; }
  is "stopped as the lock is made (kill $to): it ends with 2" test "$status" = 2
  is "and no lock stays" unlocked
  is "and nothing is removed or started" eval 'old "$out" safe && [[ ! -s $CALLS ]]'
done
tiny && : >"$repo/.cache/engine.lock" && run
is "a second copy removes nothing of the first one's" old "$out" safe
fi

if part price; then
tiny && run price
is "a price that counts ends with 0" ends 0 "price.json"
is "and is in results/" new "$out" price
is "the tables stay" old "$out" safe
is "the command is the design's, one call, and the text comes from show" diff <(asked) <(printf '%s\n' \
  "price -server engine -questions questions/48-apart.json -memory 256 -length 64 -switch=-break-rule-1 -o price.json -- $engine" \
  "show price.json")
is "its logs are beside the records" eval '[[ $(grep -c " -logs \.cache/engine-tables/price-[A-Za-z0-9]*/logs-price " "$CALLS") == 1 ]]'
is "a quiet machine is not waited for" test "$(grep -c '^sleep' "$CALLS")" = 0
tiny && with uptime "load averages: 2.00 1.00 1.00" && with quiet-after 3 && run price
is "a busy machine is waited for" test "$status" = 0 -a "$(grep -c '^sleep 30' "$CALLS")" = 3
is "and then the tool is started, once" test "$(tools price)" = 1
tiny && with uptime " 10:00 up 1 day, 2 users, load average: 3.10, 1.00, 1.00" && with price 2 && run price
is "after 15 minutes it waits no more" test "$(grep -c '^sleep 30' "$CALLS")" = 30
is "the tool says whether the machine is busy, and is asked once" test "$status" = 2 -a "$(tools price)" = 1
is "and no old price stays" gone "$out" price
tiny && with uptime "load average: 1.99, 9.00, 9.00" && run price
is "a load under 2 in the last minute is quiet" test "$(grep -c '^sleep' "$CALLS")" = 0
tiny && with uptime "load average: 10.50, 1.00, 1.00" && with quiet-after 1 && run price
is "a load of 10 is not under 2" test "$(grep -c '^sleep 30' "$CALLS")" = 1
for words in "fail" "nothing of use"; do
  tiny && with uptime "$words" && run price
  is "a load that cannot be read ($words) ends with 2" ends 2 "reading the load failed"
  is "with no price started" test "$(tools price)" = 0
done
fi

# shellcheck source=scripts/engine-tables-test-copy.sh
. "$here/scripts/engine-tables-test-copy.sh"
# shellcheck source=scripts/engine-tables-test-stops.sh
. "$here/scripts/engine-tables-test-stops.sh"
finish
