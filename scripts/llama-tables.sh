#!/usr/bin/env bash
# Makes the real tables of milestone 1 with llama.cpp and the two model files of get-llama.sh.
# Usage: llama-tables.sh tables|speed [q8_0|f16 ...]. Results go to results/mac or results/runner.
# TRY=1 is a short trial into .cache/try, to see in minutes that everything works.
#
# Why: the results are long to make and public, so they are made the same way everywhere, by one script.
# What would go wrong if it were wrong: a file from git or from an earlier run could stand in for a run that
# did not happen, or a refused row could end green. So the files a run makes are removed before it starts.
#
# Exit code 0: every row counts. 1: something is refused, and all was made. 2: the run stopped.
# The tables go to files and not to the screen: nobody has to see a result to make it.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

stop() {
  echo "llama-tables: $*" >&2
  exit 2
}

what=${1:-}
[[ $what == tables || $what == speed ]] || stop "usage: llama-tables.sh tables|speed [q8_0|f16 ...]"
shift
formats=("$@")
((${#formats[@]})) || formats=(q8_0 f16)

server=.cache/llama/bin/llama-b13647/llama-server
[[ -f $server ]] || stop "$server is not there: run 'make models'"
for format in "${formats[@]}"; do
  [[ $format == q8_0 || $format == f16 ]] || stop "there is no format '$format', only q8_0 and f16"
  [[ -f .cache/gguf/$format.gguf ]] || stop ".cache/gguf/$format.gguf is not there: run 'make models'"
done

case $(uname -s) in
  Darwin) out=results/mac ;;
  Linux) out=results/runner ;;
  *) stop "no results folder for $(uname -s): only macOS and Linux" ;;
esac
length=128 cuts=32,64,96
case ${TRY:-} in
  "") ;;
  1)
    out=.cache/try/${out#results/} length=16 cuts=8
    echo "TRY=1: a short trial in $out. The gate refuses these files."
    ;;
  *) stop "TRY is '$TRY', want 1 or nothing" ;;
esac

if [[ $(uname -s) == Darwin ]]; then
  caffeinate -i -w $$ >/dev/null 2>&1 & # ends with this script
  echo "The Mac is kept awake. Leave the lid open."
fi
[[ $what != speed ]] || echo "Run nothing else until this ends: other work changes the speed."

mine=()
for format in "${formats[@]}"; do
  if [[ $what == tables ]]; then
    mine+=("$out/$format-normal".{json,txt} "$out/$format-one".{json,txt})
  else
    # The one-token table holds the price, so an old one goes too.
    mine+=("$out/$format-speed.json" "$out/$format-one.txt")
  fi
done
echo "Removing first, so that no old file passes for this run: ${mine[*]}"
rm -f "${mine[@]}"

tool=.cache/bin/sametokens
mkdir -p "$out" .cache/bin
go build -o "$tool" ./cmd/sametokens || stop "building the command failed"

refused=0
# keep NAME FILE COMMAND...: COMMAND's standard output is FILE. Ends the script when the tool could not run.
keep() {
  local name=$1 file=$2 status=0
  shift 2
  "$@" >"$file" || status=$?
  if ((status > 1)); then
    rm -f "$file"
    stop "$name: the tool ended with $status. Stopped here."
  fi
  if ((status == 1)); then
    refused=1
    echo "$name: something is refused, see $file"
  fi
}

# measure FORMAT KIND VERB FLAG...: one run of the tool, with the design's command of the server.
measure() {
  local format=$1 name=$1-$2 verb=$3
  shift 3
  local logs=.cache/logs/$name table=$out/$name.txt
  # The results folders hold no speed.txt: the price goes under the one-token table. The gate knows the list.
  [[ $verb == run ]] || table=$logs/price.txt
  # Only the servers' logs: after a full disk the tool may have left a result in this folder.
  rm -f "$logs"/price.txt "$logs"/server-*.log # the tool numbers them from 1 in every run
  mkdir -p "$logs"
  echo "== $name, $(date +%H:%M:%S), load average: $(uptime | sed 's/.*averages*: //')"
  keep "$name" "$table" "$tool" "$verb" -o "$out/$name.json" -logs "$logs" -memory 4096 -length "$length" "$@" -- \
    "$server" -lv 4 -m ".cache/gguf/$format.gguf" --device none -ngl 0 -t 4 -np 8 -kvu -ub '{limit}' \
    --metrics --port '{port}' -c '{memory}'
}

for format in "${formats[@]}"; do
  if [[ $what == tables ]]; then
    measure "$format" normal run -limit 512 -low-memory 768 -cuts "$cuts"
    measure "$format" one run -limit 1 -low-memory 768 -cuts "$cuts"
    continue
  fi
  measure "$format" speed speed -limit 512
  if [[ -f $out/$format-one.json ]]; then
    keep "$format-one" "$out/$format-one.txt" "$tool" show -speed "$out/$format-speed.json" "$out/$format-one.json"
  else
    echo "There is no $out/$format-one.json yet, so no table gets this price. 'make tables', then 'make speed'."
  fi
done
echo "== done, $(date +%H:%M:%S). The files are in $out."
exit "$refused"
