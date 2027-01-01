#!/usr/bin/env bash
# The check of our engine with many requests, which decides whether milestone 3 is done.
# Usage: together.sh   four runs of the same 32 questions with the real model: alone, alone again, together, and
#                      together on the fast path, which breaks rule 1 on purpose. Then the judge holds each of
#                      the last two against the first.
#
# Why: the engine never judges itself, so a script has to put the programs together the same way each time.
# What would go wrong if it were wrong: a fast path that was not caught, or a file of an earlier run, could end
# green. So it passes only when the judge passes the safe run and finds bits that differ in the fast one.
#
# Much of the start is as in engine.sh. It is written twice on purpose: engine.sh and its tests stay as they are,
# and each of the two judging scripts can be read from top to bottom.
# The seconds and the load are for people. No verdict looks at them.
# Exit code 0: passed. 1: judged and not passed. 2: could not run, or the judge refused a run.
set -euo pipefail
# With CDPATH set, cd could go to another folder of the same name.
CDPATH='' cd "$(dirname "${BASH_SOURCE[0]}")/.."

stop() {
  echo "together: $*" >&2 || true # the code matters more than the words
  exit 2
}
# Standard output that cannot be written to means nothing was told: that is 2, not the 1 of a failed echo.
say() { echo "$@" || stop "writing to standard output failed"; }
[[ $# == 0 ]] || stop "usage: together.sh"

# Settings from outside could build another program, or change its speed where no sha256 would show it.
unset GOMAXPROCS GOGC GOMEMLIMIT GODEBUG GOFLAGS GOOS GOARCH GOAMD64 GOARM64 GOEXPERIMENT
export GOENV=off CGO_ENABLED=0

# The engine refuses more threads than processors. Said here, and not after the first run.
processors=$(nproc 2>/dev/null || getconf _NPROCESSORS_ONLN) || stop "counting the processors failed"
((processors >= 4)) || stop "there are $processors processors here, and the runs on 4 threads need 4."

# The lock of engine.sh: the two would slow each other down, and engine-speed measures.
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

work=.cache/together
rm -rf "${work:?}" || stop "removing the old files in $work failed"
mkdir -p "$work/bin" || stop "making $work failed"
# Without paths and version control in it, the same source gives the same program.
for command in engine verdict; do
  go build -trimpath -buildvcs=false -o "$work/bin/$command" "./cmd/$command" || stop "building cmd/$command failed"
done
reference=(reference/tokens.json reference/values.json)
"$work/bin/verdict" ask-together "${reference[@]}" >"$work/ask.json" || stop "writing the ask file failed"

# answer NAME FLAG...: one run of the engine into $work/NAME.json, and how long it took.
answer() {
  local out=$work/$1.json load started status=0
  shift
  load=$(LC_ALL=C uptime | sed 's/.*averages*: *//') || load='not read: uptime failed'
  started=$SECONDS
  "$work/bin/engine" -model "$model" -sizes smollm2 -ask "$work/ask.json" -out "$out" "$@" || status=$?
  say "took $((SECONDS - started)) s, load before: $load"
  return "$status"
}

say "== run 1 of 4: each question alone, one row a step, on 4 threads"
answer alone -piece 1 -threads 4 || stop "the engine failed in the first run, alone"
say "== run 2 of 4: each question alone again, 7 rows a step, on 2 threads"
answer again -piece 7 -threads 2 || stop "the engine failed in the second run, alone again"
together=(-together 8 -blocks 32 -piece 32 -threads 4)
say "== run 3 of 4: together, up to 8 questions at once, 32 blocks, 32 rows a step"
answer together "${together[@]}" || stop "the engine failed in the third run, together"
say "== run 4 of 4: together again, on the fast path that breaks rule 1 on purpose"
answer fast "${together[@]}" -break-rule-1 || stop "the engine failed in the fourth run, the fast path"

# judged NAME: the judge's own exit code for that run against alone, and 2 for any it does not have.
judged() {
  local status=0
  "$work/bin/verdict" together "${reference[@]}" "$work/alone.json" "$work/again.json" "$work/$1.json" || status=$?
  ((status <= 2)) || status=2
  return "$status"
}

say "== judging the safe path: not one bit may differ from alone"
safe=0
judged together || safe=$?
case $safe in
  1) echo "together: the safe path did not pass" >&2 || true ;;
  2) echo "together: the safe path could not be judged" >&2 || true ;;
esac

# Also after a safe run that did not pass: both are asked in every call.
say "== judging the fast path: 'differ' is what we want to see here: it shows that the fast path is caught"
status=0
judged fast >"$work/fast.txt" || status=$?
cat "$work/fast.txt" || stop "reading $work/fast.txt failed"
fast=0
if ((status == 2)); then
  echo "together: the fast path could not be judged" >&2 || true
  fast=2
elif ! grep -qxF 'path: the one that breaks rule 1 on purpose' "$work/fast.txt"; then
  # The judge asks for its witness only of a run that says so.
  echo "together: the fast path was not caught: the run file does not say that it broke rule 1" >&2 || true
  fast=1
elif ((status != 1)); then
  echo "together: the fast path was not caught: the judge found no bit that differs" >&2 || true
  fast=1
fi

# The worse of the two.
result=$((safe > fast ? safe : fast))
((result)) || say "together: passed: the safe path changes no bit, and the fast path is caught"
ended=1
exit "$result"
