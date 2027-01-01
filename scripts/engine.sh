#!/usr/bin/env bash
# The checks of our engine with the real model, which decide whether milestone 2 is done.
# Usage: engine.sh check   two runs, as many rows as fit into a step on 1 thread and in pieces of 7
#                          on 4 threads, then the judge, then the first run against the fingerprints
#                          kept in reference/fingerprints.json
#        engine.sh speed   speed runs on 1 thread in docs/evidence/engine-speed, then the PRD's rule
#                          (engine-speed.sh)
#
# Why: the engine never judges itself, so a script has to put the programs together the same way each time.
# What would go wrong if it were wrong: a file of an earlier run could stand in for this one, a slow run
# could be replaced or stopped without a trace, or a run that did not pass could end green. So a check
# removes its old files first.
#
# The kept fingerprints are from one type of processor, Darwin arm64. There, other bits do not pass. On any
# other one they are a result, printed and not counted. A comparison that could not judge fails everywhere.
# Exit code 0: passed. 1: judged and not passed. 2: could not run.
set -euo pipefail
# With CDPATH set, cd could go to another folder of the same name.
CDPATH='' cd "$(dirname "${BASH_SOURCE[0]}")/.."

stop() {
  echo "engine: $*" >&2
  exit 2
}

what=${1:-}
[[ $# == 1 && ($what == check || $what == speed) ]] || stop "usage: engine.sh check|speed"

# Settings from outside could build another program, or change its speed where no sha256 would show it.
unset GOMAXPROCS GOGC GOMEMLIMIT GODEBUG GOFLAGS GOOS GOARCH GOAMD64 GOARM64 GOEXPERIMENT
export GOENV=off CGO_ENABLED=0

# The engine refuses more threads than processors. Said here, and not after the first run.
if [[ $what == check ]]; then
  processors=$(nproc 2>/dev/null || getconf _NPROCESSORS_ONLN) || stop "counting the processors failed"
  ((processors >= 4)) || stop "there are $processors processors here, and the run in pieces needs 4."
  machine=$(uname -sm) || stop "asking uname what kind of machine this is failed"
else
  # shellcheck source=/dev/null
  . scripts/engine-speed.sh
  this_machine # before anything is made
fi

# One at a time: two would number their runs alike, and each would slow the other down.
lock=.cache/engine.lock
mkdir -p .cache || stop "making .cache failed"
# A file made with set -C: only one process can make it. A folder made with mkdir is no lock, because that of
# Ubuntu 26.04 (uutils 0.10.0) sometimes lets two make the same one. A folder of this name, left by an earlier
# version, is refused too.
if ! why=$( (set -C && : >"$lock") 2>&1); then
  [[ -e $lock ]] || stop "making $lock failed: $why"
  stop "$lock is there: one of 'make engine', 'make engine-speed', 'make engine-tables', \
'make engine-price', 'make together', 'make kills' and 'make second-server' is running. If none is, remove it: rm -r $lock"
fi
trap '[[ $? == 0 ]] || ended=1; rm "$lock"; [[ ${ended-} ]] || exit 1' EXIT
# The trap waits for the program in front to end, so the lock is not given up while an engine still runs.
trap 'exit 2' INT TERM HUP

sum() { shasum -a 256 "$1" | cut -d' ' -f1; }

# The model is known by its sha256, not by where the library keeps it.
want=$(sed -n 's/^ *"sha256": "\([0-9a-f]\{64\}\)",$/\1/p' reference/tokens.json) ||
  stop "reading reference/tokens.json failed"
[[ -n $want ]] || stop "no sha256 of the model in reference/tokens.json"
model='' others=0
while IFS= read -r file; do
  if [[ $(sum "$file") == "$want" ]]; then
    model=$file
    break
  fi
  others=$((others + 1))
done < <([[ ! -d .cache/hf ]] || find -L .cache/hf -type f -name model.safetensors)
[[ -n $model ]] || stop "no model with sha256 $want under .cache/hf ($others model files with another one): run 'make reference'"

work=.cache/engine
rm -rf "${work:?}" || stop "removing the old files in $work failed"
mkdir -p "$work/bin" || stop "making $work failed"
# Without paths and version control in it, the same source gives the same program.
for command in engine verdict; do
  go build -trimpath -buildvcs=false -o "$work/bin/$command" "./cmd/$command" || stop "building cmd/$command failed"
done
reference=(reference/tokens.json reference/values.json)
"$work/bin/verdict" ask "${reference[@]}" >"$work/ask.json" || stop "writing the ask file failed"
# answer OUT THREADS PIECE: one run of the engine.
answer() {
  "$work/bin/engine" -model "$model" -sizes smollm2 -ask "$work/ask.json" -out "$1" -threads "$2" -piece "$3"
}
# judged COMMAND ARG...: the verdict's own exit code, and 2 for any it does not have.
judged() {
  local status=0
  "$work/bin/verdict" "$@" || status=$?
  ((status <= 2)) || status=2
  return "$status"
}

if [[ $what == check ]]; then
  echo "== as many rows as fit into a step, on 1 thread"
  answer "$work/whole.json" 1 0 || stop "the engine failed in the first run, on 1 thread"
  echo "== pieces of 7 on 4 threads"
  answer "$work/pieces.json" 4 7 || stop "the engine failed in the second run, in pieces of 7 on 4 threads"
  status=0
  judged runs "${reference[@]}" "$work/whole.json" "$work/pieces.json" || status=$?
  # Also after a run that did not pass: on another processor this says where the bits part.
  kept=0
  judged processors reference/fingerprints.json "$work/whole.json" || kept=$?
  if [[ $kept == 1 && $machine != "Darwin arm64" ]]; then
    echo "engine: on $machine, not Darwin arm64: other bits than the kept ones are a result, not a failure"
    kept=0
  fi
  # The worse of the two.
  ended=1
  exit $((status > kept ? status : kept))
fi

speed_runs
ended=1
