#!/usr/bin/env bash
# Runs engine-tables.sh in copies of the repository, with a played go, a played tool that stands for sametokens
# and its engines, and a made-up model: no Go build of ours is run, no engine, no network.
# What would go wrong if it were wrong: a table of an earlier run could stand in results/ for one that was
# stopped, a refused one could be published, or an engine could be left running, and every change would look
# checked.
# Usage: engine-tables-test.sh [PART]. All parts without it: a plant needs only the part that catches it.
# Checks are passed to "is" by name, and variables are shared with engine-test-lib.sh.
# shellcheck disable=SC2329,SC2154,SC2034,SC2016
set -euo pipefail
# shellcheck source=/dev/null
. "$(dirname "$0")/engine-test-lib.sh"

# A model of one line, and the reference file that names it.
echo "a made-up model" >"$tmp/model"
printf '{\n  "sha256": "%s",\n}\n' "$(shasum -a 256 "$tmp/model" | cut -d' ' -f1)" >"$tmp/tokens.json"

# A played program that waits gives up after $GUARD seconds, so that a script that stops nothing fails and does
# not hang. It is long: on a loaded machine the 5 seconds that the script gives a program can take many times
# that. A plant sets it short, and the signals part then stops at its first failure: every case that a mistake
# breaks would wait that long, and all plants share one job.
export GUARD=${GUARD:-120}
#
# The played tool. $CODES/WHAT holds the code it ends with, hang-WHAT makes it say that it is there and wait
# ("deaf": it does not end at TERM), nofile-WHAT makes it write no results file. WHAT is safe, fast, price, or
# show-safe and show-fast.
mkdir -p "$tmp/stub" && STUB=$tmp/stub && : >"$STUB/engine"
cat >"$STUB/sametokens" <<'TOOL'
#!/usr/bin/env bash
echo "sametokens $*" >>"$CALLS"
env | grep ^GO >>"$CODES/env"
verb=$1 out=''
if [[ $verb == show ]]; then out=${*: -1}; else
  for ((i = 1; i < $#; i++)); do [[ ${!i} != -o ]] || { j=$((i + 1)) && out=${!j}; }; done
fi
name=${out##*/} && name=${name%.json}
what=$name && [[ $verb != show ]] || what=show-$name
code=0 && [[ ! -e $CODES/$what ]] || code=$(<"$CODES/$what")
if [[ -e $CODES/hang-$what ]]; then
  # The lock must still be there when a program is told to stop.
  trap '[[ -e .cache/engine.lock ]] || : >"$CODES/unlocked-early"; exit 2' TERM
  [[ $(<"$CODES/hang-$what") != deaf ]] || trap '' TERM
  sleep "$GUARD" &
  echo "$$ $!" >"$CODES/pids"
  echo there >"$CODES/ready"
  wait
  : >"$CODES/ran-out"
fi
# A tool that says it could not run leaves no file. One that ends with any other code may have left one.
[[ $verb == show || -e $CODES/nofile-$what ]] || ((code == 2)) || echo "new json of $name" >"$out"
words="printed by the $verb of" && [[ $verb != show ]] || words="new table of"
[[ -e $CODES/notable-$what ]] || echo "$words $name"
exit "$code"
TOOL
chmod +x "$STUB/sametokens"

# The played go of the library, which can also wait.
mv "$tmp/bin/go" "$tmp/go-lib"
cat >"$tmp/bin/go" <<GO
#!/usr/bin/env bash
if [[ -e \$CODES/hang-go ]]; then
  sleep "\$GUARD" &
  echo "\$\$ \$!" >"\$CODES/pids"
  echo there >"\$CODES/ready"
  wait
  : >"\$CODES/ran-out"
fi
exec "$tmp/go-lib" "\$@"
GO
# The script's waits for a quiet machine are noted and not waited. With $CODES/quiet-after the machine is quiet
# after that many of them.
cat >"$tmp/bin/sleep" <<'SLEEP'
#!/usr/bin/env bash
[[ $1 == 30 ]] || exec /bin/sleep "$@"
echo "sleep 30" >>"$CALLS"
if [[ -e $CODES/hang-wait ]]; then
  /bin/sleep "$GUARD" &
  echo "$$ $!" >"$CODES/pids"
  echo there >"$CODES/ready"
  wait
  : >"$CODES/ran-out"
  exit 0
fi
[[ ! -e $CODES/quiet-after ]] || (($(grep -c '^sleep 30' "$CALLS") < $(<"$CODES/quiet-after"))) || rm "${CODES:?}/uptime"
SLEEP
cat >"$tmp/bin/caffeinate" <<'AWAKE'
#!/bin/sh
echo "$*" >>"$CODES/awake"
i=0
while kill -0 "$3" 2>/dev/null; do
  i=$((i + 1))
  [ "$i" -lt $((GUARD * 10)) ] || { : >"$CODES/awake-waited-for"; exit 0; }
  /bin/sleep 0.1
done
AWAKE
# $CODES/cp: a full disk, half a file and a failure, for the file whose name it holds. $CODES/cp-signal: TERM
# to the script while that file is copied.
cat >"$tmp/bin/cp" <<'CP'
#!/usr/bin/env bash
to=${*: -1}
[[ ! -e $CODES/cp || $to != */$(<"$CODES/cp") ]] || { echo half >"$to"; exit 1; }
[[ ! -e $CODES/cp-signal || ${*: -2:1} != */$(<"$CODES/cp-signal") ]] || kill -TERM "$PPID"
exec /bin/cp "$@"
CP
# $CODES/stop-at-rm: TERM to the script while it removes the old files, when it runs no program in a group.
cat >"$tmp/bin/rm" <<'RM'
#!/usr/bin/env bash
if [[ -e $CODES/stop-at-rm && ${*: -1} == */safe.txt ]]; then
  /bin/rm "$CODES/stop-at-rm"
  kill -TERM "$PPID"
fi
exec /bin/rm "$@"
RM
chmod +x "$tmp/bin"/*

# tiny: a new copy of the repository, with old files of an earlier run in both folders.
tiny() {
  repo=$tmp/repo out=$tmp/repo/results/engine-mac
  copy "$repo" "$tmp/tokens.json" "$tmp/tokens.json" "$tmp/model"
  /bin/cp "$here/scripts/engine-tables.sh" "$repo/scripts/"
  local folder name
  for folder in engine-mac engine-runner; do
    mkdir -p "$repo/results/$folder"
    for name in safe fast price; do
      echo old >"$repo/results/$folder/$name.json" && echo old >"$repo/results/$folder/$name.txt"
    done
  done
}
with() { echo "${2-}" >"$CODES/$1"; }
# Without an argument it makes the tables: lock_tests calls it so.
run() {
  (($#)) || set -- tables
  status=0 && { "$repo/scripts/engine-tables.sh" "$@" >"$tmp/out" 2>&1 || status=$?; }
}
tools() { grep -c "^sametokens $1 " "$CALLS" || true; }
unlocked() { test ! -e "$repo/.cache/engine.lock"; }
# new FOLDER NAME...: both files of each name are those of this run.
new() {
  local folder=$1 name
  shift
  for name in "$@"; do
    [[ $(<"$folder/$name.json") == "new json of $name" && $(<"$folder/$name.txt") == "new table of $name" ]] || return 1
  done
}
# gone FOLDER NAME...: neither file of any of the names is there.
gone() {
  local folder=$1 name
  shift
  for name in "$@"; do
    [[ ! -e $folder/$name.json && ! -e $folder/$name.txt ]] || return 1
  done
}
old() { [[ $(cat "$1/$2.json" "$1/$2.txt") == $'old\nold' ]]; }
# kept NAME: the files of that run can be looked at, outside results/.
kept() { grep -qx "new json of $1" "$repo"/.cache/engine-tables/*/"$1.json" && test -s "$(echo "$repo"/.cache/engine-tables/*/"$1.txt")"; }
all_gone() {
  local pid
  for pid in $(<"$CODES/pids"); do ! kill -0 "$pid" 2>/dev/null || return 1; done
}

engine='.cache/engine-tables/bin/engine -serve 127.0.0.1:{port} -model MODEL -sizes smollm2 -together 8 -blocks {memory} -threads 4'
# asked: the tool's commands, without what differs from call to call.
asked() {
  grep ^sametokens "$CALLS" | sed -e 's/^sametokens //' -e 's/ -logs [^ ]*//' -e 's/-model [^ ]*model.safetensors/-model MODEL/' \
    -e 's#\.cache/engine-tables/[a-z]*-[A-Za-z0-9]*/##g'
}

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

if part refused; then
tiny && with safe 1 && with show-safe 1 && run
is "a refused table ends with 1" test "$status" = 1
is "it is not in results/, and nor is the old one" gone "$out" safe
is "nor is the other one of the pair" gone "$out" fast
is "both are kept where they can be looked at" eval 'kept safe && kept fast'
is "and that is said" eval 'says "safe is refused." && ! says "fast is refused." &&
  says "count only as a pair, so neither is in results/engine-mac. Both are in .cache/engine-tables/tables-"'
is "the other table is still made" test "$(tools run)" = 2
tiny && with fast 1 && with show-fast 1 && run
is "a refused second table ends with 1" test "$status" = 1
is "neither it nor the one before it is published" gone "$out" safe fast
is "both are kept" eval 'kept safe && kept fast'
is "and which one was refused is said" eval 'says "fast is refused." && ! says "safe is refused."'
tiny && with show-safe 1 && run
is "a table that show refuses is not published either" test "$status" = 1 -a ! -e "$out/safe.json"
tiny && with safe 1 && run
is "nor one that run refused" test "$status" = 1 -a ! -e "$out/safe.json"
tiny && with safe 1 && with show-safe 1 && run && run
is "a later call does not remove a refused table" test "$(cat "$repo"/.cache/engine-tables/*/safe.json | wc -l)" -eq 2
tiny && with price 1 && with show-price 1 && run price
is "a refused price ends with 1" test "$status" = 1
is "is not in results/" gone "$out" price
is "and is kept" kept price
tiny && with show-price 1 && run price
is "a price that show refuses is not published either" test "$status" = 1 -a ! -e "$out/price.json"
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

if part broken; then
for code in 2 3 137; do
  tiny && with safe "$code" && run
  is "a tool that ends with $code ends it with 2" ends 2 "safe: the tool ended with $code"
  is "with no second table and nothing published" test "$(tools run)" = 1 -a ! -e "$out/safe.json" -a ! -e "$out/fast.json"
done
tiny && with show-price 2 && run price
is "a price whose text cannot be made ends with 2" ends 2 "show-price: the tool ended with 2"
is "and is not published" gone "$out" price
tiny && with price 4 && run price
is "a price that ends with 4 ends with 2" ends 2 "price: the tool ended with 4"
tiny && with show-fast 3 && run
is "a show that ends with 3 ends with 2" ends 2 "show-fast: the tool ended with 3"
is "and publishes neither table" gone "$out" safe fast
tiny && with nofile-safe && run
is "a tool that says 0 and writes no file has not run" ends 2 "safe: the tool ended with 0 and left no"
tiny && with notable-show-safe && run
is "nor has a show that prints nothing" ends 2 "show-safe: the tool ended with 0 and left no"
is "and nothing is published" gone "$out" safe
tiny && with cp safe.txt && run
is "a full disk at the second file ends with 2" ends 2 "copying to results/engine-mac failed"
is "and leaves neither half in results/" gone "$out" safe fast
is "while both are kept" kept safe
tiny && with cp fast.txt && run
is "a full disk at the fourth file ends with 2" ends 2 "copying to results/engine-mac failed"
is "and leaves none of the four" gone "$out" safe fast
for file in safe.json safe.txt; do
  tiny && with cp-signal "$file" && run
  is "a signal while $file of the four is copied ends with 2" test "$status" = 2
  is "after all four are there ($file)" new "$out" safe fast
done
# Started with bash and not through "env": the env of Ubuntu 26.04 puts /dev/null in place of a closed output.
tiny && status=0 && { bash "$repo/scripts/engine-tables.sh" tables >&- 2>"$tmp/out" || status=$?; }
is "with standard output closed it ends with 2" ends 2 "writing to standard output failed"
is "starts no tool and gives up the lock" test "$(tools run)" = 0 -a ! -e "$repo/.cache/engine.lock"
is "and leaves no old table" gone "$out" safe fast
tiny && status=0 && { bash "$repo/scripts/engine-tables.sh" tables >&- 2>&- || status=$?; }
is "with both outputs closed it still ends with 2" test "$status" = 2
# A pipe whose reader has left, before anything is written: a fifo whose reading end is closed again. GitHub's
# runner ignores the signal of such a pipe from the start, and bash cannot undo that, so perl turns it on.
# shellcheck disable=SC2094 # one fifo, opened twice on purpose
tiny && mkfifo "$CODES/pipe" && exec 7<>"$CODES/pipe" 6>"$CODES/pipe" 7>&-
status=0 && { perl -e '$SIG{PIPE} = "DEFAULT"; exec @ARGV or exit 3' "$repo/scripts/engine-tables.sh" tables >&6 2>"$tmp/out" || status=$?; }
exec 6>&-
is "into a pipe whose reader has left it ends with 2" ends 2 "writing to standard output failed"
is "and gives up the lock" unlocked
tiny && : >"$repo/.cache/engine-tables" && run
is "a folder for the programs that cannot be made ends with 2" test "$status" = 2
fi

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
finish
