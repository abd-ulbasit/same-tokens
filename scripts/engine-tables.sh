#!/usr/bin/env bash
# Makes the results of milestone 5 for our engine: the two tables, on the safe and on the fast path, and the
# price of the safe path. The commands are those of docs/milestones/5-interfaces.md, which the gate asks for.
# Usage: engine-tables.sh tables|price [FOLDER]. Without FOLDER the files go to results/engine-mac or
#        results/engine-runner. A FOLDER that is not absolute starts at the top of the repository.
#        "tables" makes safe and fast and copies both or neither: they count only as a pair, made by one call.
#
# Why: the results are long to make and public, so they are made the same way everywhere, by one script.
# What would go wrong if it were wrong: a file of an earlier run could stand in for one that did not happen, a
# refused table could be published, or an engine could be left running beside the next run. So the old files are
# removed before anything is made, each call writes into a folder of its own under .cache/engine-tables, and
# only what counts is copied from there. What is refused stays there, to be looked at: of the two tables, both
# stay there when one of them is refused, and neither is published.
#
# The tables go to files and not to the screen: nobody has to see a result to make it.
# The lock is that of engine.sh: each of them takes most of the processors, and a price wants them all.
# The price is started once. The script waits for a quiet machine before that, and the tool decides.
#
# Exit code 0: it counts. 1: something is refused, and all was made. 2: could not run, or stopped.
set -euo pipefail
# With CDPATH set, cd could go to another folder of the same name.
CDPATH='' cd "$(dirname "${BASH_SOURCE[0]}")/.."

stop() {
  echo "engine-tables: $*" >&2 || true # the code matters more than the words
  exit 2
}
# Standard output that cannot be written to means nothing was told: that is 2, not the 1 of a failed echo.
say() { echo "$@" || stop "writing to standard output failed"; }

usage="usage: engine-tables.sh tables|price [FOLDER]"
[[ $# == 1 || ($# == 2 && -n ${2:-}) ]] || stop "$usage"
what=$1
[[ $what == tables || $what == price ]] || stop "$usage"

# Settings from outside could build another program, or change its speed where no sha256 would show it.
unset GOMAXPROCS GOGC GOMEMLIMIT GODEBUG GOFLAGS GOOS GOARCH GOAMD64 GOARM64 GOEXPERIMENT
export GOENV=off CGO_ENABLED=0

# The engine refuses more threads than processors. Said here, and not after an hour.
processors=$(nproc 2>/dev/null || getconf _NPROCESSORS_ONLN) || stop "counting the processors failed"
((processors >= 4)) || stop "there are $processors processors here, and the engine runs on 4 threads."
machine=$(uname -sm) || stop "asking uname what kind of machine this is failed"
out=${2:-}
if [[ -z $out ]]; then
  case $machine in
    Darwin*) out=results/engine-mac ;;
    Linux*) out=results/engine-runner ;;
    *) stop "no results folder for $machine: only macOS and Linux. Name one." ;;
  esac
fi

# The program in front runs in a group of its own, so that one signal reaches all it started, and a signal to
# this script alone is not held back until that program ends by itself. TERM makes the tool stop its engines.
group='' locked=''
child() {
  local status=0
  set -m
  "$@" </dev/null &
  group=$!
  set +m
  wait "$group" || status=$?
  group=''
  return "$status"
}
# shellcheck disable=SC2329 # the trap calls it
leave() {
  local status=$? left i
  [[ $status != 0 || ${ended-} ]] || status=2 # stopped half way
  trap '' INT TERM HUP PIPE # a second Ctrl-C must not end this before the engines and the lock are gone
  # jobs -p: a signal can come when a program is running and its number is not kept yet.
  for left in $group $(jobs -p); do
    # Sent again and again: a child that was only just forked can lose one.
    for ((i = 0; i < 50; i++)); do
      kill -TERM -- "-$left" 2>/dev/null || break
      sleep 0.1
    done
    kill -KILL -- "-$left" 2>/dev/null || true
    wait "$left" 2>/dev/null || true
  done
  [[ -z $locked ]] || rm -f "${locked:?}"
  exit "$status"
}
trap leave EXIT
trap 'exit 2' INT TERM HUP
trap '' PIPE # a reader that leaves must not end this before the engines are gone: the write fails, and says 2

lock=.cache/engine.lock
mkdir -p .cache || stop "making .cache failed"
# A file made with set -C: only one process can make it (see together.sh, where this is from).
# Signals are held until it is known whose the file is: one between the two would leave it behind.
halted=''
trap 'halted=1' INT TERM HUP
# The process of $( ) itself ignores them: one in between would die of a signal to the whole group.
if ! why=$({ trap '' INT TERM HUP && set -C && : >"$lock"; } 2>&1); then
  [[ -e $lock ]] || stop "making $lock failed: $why"
  stop "$lock is there: one of 'make engine', 'make engine-speed', 'make engine-tables', \
'make engine-price', 'make together', 'make kills' and 'make second-server' is running. If none is, remove it: rm -r $lock"
fi
locked=$lock
[[ -z $halted ]] || stop "stopped by a signal."

# Before anything that can fail: from here on, no file of an earlier run can pass for one of this run.
names=(safe fast)
[[ $what == tables ]] || names=(price)
stale=()
for name in "${names[@]}"; do
  stale+=("${out:?}/${name:?}.json" "${out:?}/${name:?}.txt")
done
# One removal that no stop cuts in two: half of an earlier pair must not stay. The script holds the signal,
# and the process of rm ignores it, also one to the whole group.
(trap '' INT TERM HUP && rm -f "${stale[@]}") || stop "removing the old files in $out failed"
trap 'exit 2' INT TERM HUP
[[ -z $halted ]] || stop "stopped by a signal."

# The model is known by its sha256, not by where the library keeps it.
want=$(sed -n 's/^ *"sha256": "\([0-9a-f]\{64\}\)",$/\1/p' reference/tokens.json) && [[ -n $want ]] ||
  stop "reading the sha256 of the model in reference/tokens.json failed"
model='' others=0
while IFS= read -r file; do
  if [[ $(shasum -a 256 "$file" | cut -d' ' -f1) == "$want" ]]; then
    model=$file
    break
  fi
  others=$((others + 1))
done < <([[ ! -d .cache/hf ]] || find -L .cache/hf -type f -name model.safetensors)
[[ -n $model ]] || stop "no model with sha256 $want under .cache/hf ($others model files with another one): run 'make reference'"

if [[ $machine == Darwin* ]]; then
  # Ends with this script. Never a job of it, not for a moment: "leave" would wait for it, and it for the script.
  (caffeinate -i -w $$ >/dev/null 2>&1 &)
  say "The Mac is kept awake. Leave the lid open."
fi

work=.cache/engine-tables
rm -rf "${work:?}/bin" || stop "removing the old programs in $work/bin failed"
mkdir -p "$work/bin" "$out" || stop "making $work/bin and $out failed"
# Without paths and version control in it, the same source gives the same program.
for command in engine sametokens; do
  child go build -trimpath -buildvcs=false -o "$work/bin/$command" "./cmd/$command" || stop "building cmd/$command failed"
done
# A folder of its own for each call: what is refused stays, whatever is run later.
records=$(mktemp -d "$work/$what-XXXXXX") || stop "making a folder for the records failed"
say "engine-tables: what is made is written to $records, and what counts is copied to $out"

tool=$work/bin/sametokens
server=("$work/bin/engine" -serve '127.0.0.1:{port}' -model "$model" -sizes smollm2 -together 8 -blocks '{memory}' -threads 4)
ask=(-server engine -questions questions/48-apart.json -memory 256)

# tool_run NAME FILE ARGUMENT...: the tool, with its standard output in FILE. It returns 0 or 1, and ends the
# script for any other code, or when FILE is empty.
tool_run() {
  local name=$1 file=$2 status=0
  shift 2
  child "$tool" "$@" >"$file" || status=$?
  ((status <= 1)) || stop "$name: the tool ended with $status. Stopped here."
  [[ -s $file ]] || stop "$name: the tool ended with $status and left no $file"
  return "$status"
}

refused=0
# publish NAME...: copies both files of every name. All of them or none: a part must not stay.
publish() {
  local name file left='' halted=''
  trap 'halted=1' INT TERM HUP # not between the files
  for name in "$@"; do
    if ! cp "$records/$name.json" "$out/$name.json" || ! cp "$records/$name.txt" "$out/$name.txt"; then
      trap '' INT TERM HUP # a second Ctrl-C must not stop the taking back
      for file in "${@/%/.json}" "${@/%/.txt}"; do
        rm -f "${out:?}/${file:?}" || left+=" $out/$file"
      done
      stop "copying to $out failed. The files are in $records.${left:+ Could not remove, do it by hand:$left}"
    fi
  done
  trap 'exit 2' INT TERM HUP
  [[ -z $halted ]] || stop "stopped by a signal."
  for name in "$@"; do say "engine-tables: $name counts: $out/$name.json and $name.txt"; done
}

# shown NAME CODE: makes the text from the results file, as "show" does. It sets "code" to the worse of the two
# codes, and says so when that one refuses.
shown() {
  local name=$1 made=$2 status=0
  [[ -s $records/$name.json ]] || stop "$name: the tool ended with $made and left no $records/$name.json"
  tool_run "show-$name" "$records/$name.txt" show "$records/$name.json" || status=$?
  code=$((made > status ? made : status))
  ((code == 0)) || say "engine-tables: $name is refused."
}

# table NAME [FLAG...] -- [ENGINE-FLAG...]: one run and its table. It sets "code".
table() {
  local name=$1 flags=() made=0
  shift
  while [[ $1 != -- ]]; do
    flags+=("$1")
    shift
  done
  shift
  say "== $name, $(date +%H:%M:%S), load: $(LC_ALL=C uptime | sed 's/.*averages*: *//')"
  tool_run "$name" "$records/$name.run.txt" run "${ask[@]}" -low-memory 80 ${flags[@]+"${flags[@]}"} \
    -o "$records/$name.json" -logs "$records/logs-$name" -- "${server[@]}" "$@" || made=$?
  shown "$name" "$made"
}

# Waits up to 15 minutes for a load under 2 in the last minute, which the build alone can be above. Whether the
# machine is too busy is the tool's to say.
quiet() {
  local i load
  for ((i = 0; i < 30; i++)); do
    load=$(LC_ALL=C uptime | sed 's/.*averages*: *//; s/[ ,].*//') && [[ $load =~ ^[0-9]+(\.[0-9]+)?$ ]] ||
      stop "reading the load failed"
    [[ ! $load =~ ^[01](\.|$) ]] || return 0
    ((i)) || say "engine-tables: the load is $load. Waiting up to 15 minutes for one under 2."
    child sleep 30 || stop "waiting for a quiet machine failed"
  done
}

if [[ $what == tables ]]; then
  table safe --
  safe=$code
  table fast -cuts 64 -- -break-rule-1
  if ((safe || code)); then
    refused=1
    say "engine-tables: safe and fast count only as a pair, so neither is in $out. Both are in $records."
  else
    publish safe fast
  fi
else
  say "Run nothing else until this ends: other work changes the speed."
  quiet
  made=0
  tool_run price "$records/price.run.txt" price "${ask[@]}" -length 64 -switch=-break-rule-1 \
    -o "$records/price.json" -logs "$records/logs-price" -- "${server[@]}" || made=$?
  shown price "$made"
  if ((code)); then
    refused=1
    say "engine-tables: the files of the price are in $records, and not in $out."
  else
    publish price
  fi
fi
say "== done, $(date +%H:%M:%S)"
ended=1
exit "$refused"
