# What the parts of engine-tables-test.sh share: the played programs and the checks' own words. Read by it, not
# run by itself. It builds on engine-test-lib.sh.
# shellcheck shell=bash disable=SC2329,SC2154,SC2034,SC2016
# shellcheck source=/dev/null
. "$(dirname "${BASH_SOURCE[0]}")/engine-test-lib.sh"

# A model of one line, and the reference file that names it.
echo "a made-up model" >"$tmp/model"
printf '{\n  "sha256": "%s",\n}\n' "$(shasum -a 256 "$tmp/model" | cut -d' ' -f1)" >"$tmp/tokens.json"

# A played program that waits gives up after $GUARD seconds, so that a script that stops nothing fails and does
# not hang. It is long: on a loaded machine the 5 seconds that the script gives a program can take many times
# that. A plant sets it short, and the signals part then stops at its first failure: every case that a mistake
# breaks would wait that long, and all plants share one job. Only they set it, by a name nobody has by chance.
export GUARD=${ENGINE_TABLES_PLANT_GUARD:-120}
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
# $CODES/stop-at-rm: TERM to the script while it removes the old programs, when it runs no program in a group.
# $CODES/stop-old-rm: TERM to the whole group when one of the old files is removed, as a terminal sends it.
# $CODES/stop-taking-back: the same when a copy that failed is taken back. $CODES/rm-fails holds the name of a
# file that cannot be removed then.
cat >"$tmp/bin/rm" <<'RM'
#!/usr/bin/env bash
if [[ -e $CODES/stop-at-rm && ${*: -1} == */engine-tables/bin ]]; then
  /bin/rm "$CODES/stop-at-rm"
  kill -TERM "$PPID"
fi
if [[ -e $CODES/stop-old-rm && $# -gt 2 ]]; then
  /bin/rm -f "$CODES/stop-old-rm" "$2"
  kill -TERM 0
fi
if [[ -e $CODES/stop-taking-back && $# == 2 && ${*: -1} == */safe.json ]]; then
  /bin/rm "$CODES/stop-taking-back"
  kill -TERM 0
fi
[[ ! -e $CODES/rm-fails || $# != 2 || ${*: -1} != */$(<"$CODES/rm-fails") ]] || exit 1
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
# new FOLDER NAME...: both files of each name are those of this run. A missing one is asked for first: bash 5.2 ends
# the whole test at a $(<FILE) that is not there, before it has said what is wrong.
new() {
  local folder=$1 name
  shift
  for name in "$@"; do
    [[ -f $folder/$name.json && -f $folder/$name.txt ]] || return 1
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
# grouped: a run of the tables in a group of its own, so that a signal to the group stays in it.
grouped() {
  set -m
  "$repo/scripts/engine-tables.sh" tables >"$tmp/out" 2>&1 &
  script=$!
  set +m
  status=0 && { wait "$script" || status=$?; }
}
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
