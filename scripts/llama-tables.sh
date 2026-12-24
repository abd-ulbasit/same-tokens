#!/usr/bin/env bash
# Makes the real tables of milestone 1 with llama.cpp and the model files of get-llama.sh.
# Usage: llama-tables.sh tables|speed [q8_0|f16 ...]. Results go to results/mac or results/runner.
#        llama-tables.sh larger. One table of the larger model, on either system, into results/larger.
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
usage="usage: llama-tables.sh tables|speed [q8_0|f16 ...], or llama-tables.sh larger"
[[ $what == tables || $what == speed || $what == larger ]] || stop "$usage"
shift
formats=("$@")
get="make models"
if [[ $what == larger ]]; then
  (($# == 0)) || stop "$usage"
  formats=(q8_0) get="make larger" # the gate wants this format of the larger model and no other
fi
((${#formats[@]})) || formats=(q8_0 f16)
# model FORMAT: the file the server loads. The larger model has a name of its own, which the gate asks for.
model() { if [[ $what == larger ]]; then echo .cache/gguf/large.gguf; else echo ".cache/gguf/$1.gguf"; fi; }

server=.cache/llama/bin/llama-b13647/llama-server
# Without this, "make gate" after a run that never began looks like the gate of an own run.
none="Nothing was run: any files in results/ are not from this run, maybe not from this machine."
[[ -f $server ]] || stop "$server is not there: run '$get'. $none"
for format in "${formats[@]}"; do
  [[ $format == q8_0 || $format == f16 ]] || stop "there is no format '$format', only q8_0 and f16"
  [[ -f $(model "$format") ]] || stop "$(model "$format") is not there: run '$get'. $none"
done

case $(uname -s) in
  Darwin) out=results/mac ;;
  Linux) out=results/runner ;;
  *) stop "no results folder for $(uname -s): only macOS and Linux" ;;
esac
length=128 cuts=32,64,96 logs_of=''
# Its table has a folder and logs of its own: q8_0-normal is also the name of a run of the small model.
[[ $what != larger ]] || out=results/larger cuts=64 logs_of=larger-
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
  if [[ $what == larger ]]; then
    mine+=("$out/$format-normal".{json,txt})
  elif [[ $what == tables ]]; then
    mine+=("$out/$format-normal".{json,txt} "$out/$format-one".{json,txt})
  else
    # The one-token table holds the price, so an old one goes too.
    mine+=("$out/$format-speed.json" "$out/$format-one.txt")
  fi
done
echo "Removing first, so that no old file passes for this run: ${mine[*]}"
rm -f "${mine[@]}" || stop "removing the old files failed"

# A background job ignores Ctrl-C, and a TERM to this script alone would leave the tool and its server
# running. So a signal is passed on to the tool as TERM, which makes it stop its server. A signal that was
# ignored when the script started, as HUP under nohup, stays ignored.
pid='' halted=''
halt() {
  halted=1
  # Until it has gone: a child that was only just forked still has this trap, and loses a signal.
  while [[ -n $pid ]] && kill -TERM "$pid" 2>/dev/null; do sleep 1 || :; done
}
trap halt INT TERM HUP
unhalted() { [[ -z $halted ]] || stop "stopped by a signal."; }
tool=.cache/bin/sametokens
made=.cache/made # the sum of each one-token file that was made here
mkdir -p "$out" .cache/bin "$made/$out" || stop "making the folders for the results and the tool failed"
go build -o "$tool" ./cmd/sametokens || stop "building the command failed"

refused=0
# keep NAME FILE COMMAND...: COMMAND's standard output is FILE. Ends the script when the tool could not run.
keep() {
  local name=$1 file=$2 status=0
  shift 2
  unhalted
  "$@" >"$file" &
  pid=$!
  [[ -z $halted ]] || halt # the signal came before pid was known
  while :; do # a trapped signal ends "wait" early, so wait until the tool has gone
    status=0
    wait "$pid" || status=$?
    kill -0 "$pid" 2>/dev/null || break
  done
  pid=''
  if [[ -n $halted ]] || ((status > 1)); then
    # From here the run is over. A further signal must not end "rm" and leave half a table.
    trap '' INT TERM HUP
    rm -f "$file" || stop "$name: the tool ended with $status, and removing $file failed"
    unhalted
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
  local logs=.cache/logs/$logs_of$name table=$out/$name.txt
  # The results folders hold no speed.txt: the price goes under the one-token table. The gate knows the list.
  [[ $verb == run ]] || table=$logs/price.txt
  # Only the servers' logs: after a full disk the tool may have left a result in this folder.
  # The tool numbers the server logs from 1 in every run.
  rm -f "$logs"/price.txt "$logs"/server-*.log || stop "removing the old logs in $logs failed"
  mkdir -p "$logs" || stop "making $logs failed"
  echo "== $name, $(date +%H:%M:%S), load average: $(uptime | sed 's/.*averages*: //')"
  keep "$name" "$table" "$tool" "$verb" -o "$out/$name.json" -logs "$logs" -memory 4096 -length "$length" "$@" -- \
    "$server" -lv 4 -m "$(model "$format")" --device none -ngl 0 -t 4 -np 8 -kvu -ub '{limit}' \
    --metrics --port '{port}' -c '{memory}'
}

for format in "${formats[@]}"; do
  if [[ $what == speed ]]; then
    measure "$format" speed speed -limit 512
  else
    measure "$format" normal run -limit 512 -low-memory 768 -cuts "$cuts"
    [[ $what != larger ]] || continue # one token per step is not asked of the larger model
    measure "$format" one run -limit 1 -low-memory 768 -cuts "$cuts"
    shasum -a 256 "$out/$format-one.json" >"$made/$out/$format-one" || stop "noting what was made failed"
  fi
done
# Prices are joined only when every format is measured, and only to a table that was made here: a one-token
# file from git may be another processor's, and a new price does not belong under a published table.
for format in "${formats[@]}"; do
  [[ $what == speed ]] || break
  one=$out/$format-one.json
  if shasum -a 256 -c "$made/$out/$format-one" >/dev/null 2>&1; then
    echo "The price goes under $out/$format-one.txt, the table of $one of $(date -r "$one" '+%F %T')."
    keep "$format-one" "$out/$format-one.txt" "$tool" show -speed "$out/$format-speed.json" "$one"
  else
    echo "$one was not made here by 'make tables', so it gets no price: 'make tables', then 'make speed'."
  fi
done
unhalted
echo "== done, $(date +%H:%M:%S). The files are in $out."
exit "$refused"
