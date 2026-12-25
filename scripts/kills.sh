#!/usr/bin/env bash
# The kills of processes: that an answer carried on from a killed engine to another one changes no token and
# no fingerprint, with the tiny model.
# Usage: kills.sh processes   179 kills with the right version and 20 with each of the two wrong ones, each
#                             run held against the reference by the judge. No download and no Docker.
#
# Why: the judge looks at one record. Somebody has to make the three records the same way each time, and to say
# which end of the judge each of them must have.
# What would go wrong if it were wrong: a run that was refused, or a wrong version that was not caught, could
# end green. So it passes only when the judge ends with exactly 0 for the right version and with exactly 1 for
# each wrong one. A run is never tried again: its record stays, to be looked at.
#
# Records: each call writes into a new folder under .cache/kills. When all three were as wanted, that folder
# becomes .cache/kills/passed, in place of the one before. Else it stays under its own name.
#
# Exit code 0: passed. 1: judged and not as wanted. 2: could not run, or the judge refused a run.
set -euo pipefail
# With CDPATH set, cd could go to another folder of the same name.
CDPATH='' cd "$(dirname "${BASH_SOURCE[0]}")/.."

stop() {
  echo "kills: $*" >&2 || true # the code matters more than the words
  exit 2
}
# Standard output that cannot be written to means nothing was told: that is 2, not the 1 of a failed echo.
say() { echo "$@" || stop "writing to standard output failed"; }
[[ $# == 1 && $1 == processes ]] || stop "usage: kills.sh processes"
where=$1

# As in together.sh: settings from outside could build another program.
unset GOMAXPROCS GOGC GOMEMLIMIT GODEBUG GOFLAGS GOOS GOARCH GOAMD64 GOARM64 GOEXPERIMENT GOTMPDIR
export GOENV=off CGO_ENABLED=0

# Each program runs in a group of its own, so that one signal reaches all it started: a build its compilers,
# the program that kills its engines and its router. Ctrl-C then reaches only this script, which stops them.
# It waits only with "wait", which ends at once when a signal comes.
tmp='' group=''
child() {
  local status=0
  set -m
  "$@" </dev/null &
  group=$!
  set +m
  wait "$group" || status=$?
  kill -KILL -- "-$group" 2>/dev/null || true # what it left behind
  group=''
  return "$status"
}
# TERM first, so that the program can end what it started. After 5 seconds what is still there is killed.
# shellcheck disable=SC2329 # the trap calls it
leave() {
  local left i
  trap '' INT TERM HUP # a second Ctrl-C must not end this before the folder is gone
  # jobs -p: a signal can come when a program is running and its number is not kept yet.
  for left in $group $(jobs -p); do
    kill -TERM -- "-$left" 2>/dev/null || true
    for ((i = 0; i < 50; i++)); do
      kill -0 -- "-$left" 2>/dev/null || break
      sleep 0.1
    done
    kill -KILL -- "-$left" 2>/dev/null || true
    wait "$left" 2>/dev/null || true
  done
  [[ -z $tmp ]] || rm -rf "$tmp"
}
trap leave EXIT
trap 'exit 2' INT TERM HUP
trap '' TTOU # a program in another group may write to the terminal

tmp=$(mktemp -d "${TMPDIR:-/tmp}/kills.XXXXXX") || stop "making a temporary folder failed"
export TMPDIR=$tmp # what go build leaves behind when it is stopped goes too
# Without paths and version control in it, the same source gives the same program.
for command in engine router kills verdict; do
  child go build -trimpath -buildvcs=false -o "$tmp/$command" "./cmd/$command" || stop "building cmd/$command failed"
done

# A folder of its own for each call, so that two calls at once do not mix their records.
mkdir -p .cache/kills || stop "making .cache/kills failed"
records=$(mktemp -d ".cache/kills/$where-XXXXXX") || stop "making a folder for the records failed"
say "kills: the records and what is said are written to $records"

worst=0 unwanted=()
# not_as_wanted CODE TEXT: keeps it for the end. The worst code wins.
not_as_wanted() {
  worst=$(($1 > worst ? $1 : worst))
  unwanted+=("$2")
}
shown() { cat "$1" || stop "writing $1 to standard output failed"; }

# run NAME WANT KILLS [FLAG]: one record of KILLS kills, and the judge's look at it, which must end with WANT.
# NAME is "right", or the word the judge knows the wrong version by.
run() {
  local name=$1 want=$2 kills=$3 broken=() flags=() made=0 judged=0 started=$SECONDS load
  local record=$records/$name.json
  if [[ $name != right ]]; then
    broken=("$name") flags=("-break-$name")
  fi
  load=$(LC_ALL=C uptime | sed 's/.*averages*: *//') || load='not read: uptime failed'
  say "== $name: $kills kills with signal 9, load before: $load"
  child "$tmp/kills" -engine "$tmp/engine" -router "$tmp/router" -model reference/tiny/model.safetensors \
    -sizes tiny -tokens reference/tiny/tokens.json -sampled reference/tiny/sampled.json -kills "$kills" \
    -out "$record" ${flags[@]+"${flags[@]}"} >"$records/$name.log" 2>&1 || made=$?
  shown "$records/$name.log"
  if ((made != 0)) || [[ ! -s $record ]]; then
    not_as_wanted 2 "$name: no record: the program that kills ended with $made"
    return
  fi
  child "$tmp/verdict" kills "$where" ${broken[@]+"${broken[@]}"} reference/tiny/tokens.json \
    reference/tiny/sampled.json "$record" >"$records/$name.txt" 2>&1 || judged=$?
  shown "$records/$name.txt"
  say "took $((SECONDS - started)) s"
  ((judged == want)) && return
  # 0 and 1 are verdicts. Every other code means that there is none.
  not_as_wanted $((judged <= 1 ? 1 : 2)) "$name: the judge ended with $judged, want $want"
}

run right 0 179
run rule-1 1 20
run rule-4 1 20

for text in ${unwanted[@]+"${unwanted[@]}"}; do
  echo "kills: not as wanted: $text" >&2 || true
done
((worst)) || say "kills: passed: the judge ended with 0 for the right version and with 1 for each wrong one"

# A run that passed takes the place of the one that passed before: nothing in them is left to explain, and
# they are large. One that did not pass stays for good. Only one call at a time may change "passed": a file
# made with set -C can be made by one only. A call that does not get it keeps its own folder.
if ((!worst)); then
  trap '' INT TERM HUP # nothing runs any more, and the lock must not be left behind
  lock=.cache/kills/passed.lock
  if (set -C && : >"$lock") 2>/dev/null; then
    moved=0
    { rm -rf .cache/kills/passed && mv "$records" .cache/kills/passed; } || moved=$?
    rm "$lock"
    ((moved == 0)) || stop "moving $records to .cache/kills/passed failed"
    records=.cache/kills/passed
  else
    say "kills: $lock is there, so the records keep their own folder. If no other call is running, remove it."
  fi
fi
say "kills: the records and what was said are in $records"
exit "$worst"
