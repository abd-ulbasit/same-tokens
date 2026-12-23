#!/usr/bin/env bash
# Runs llama-tables.sh in a made-up copy of the repository, with stand-ins for go and for the tool it builds.
# It checks which files a run removes and leaves, its exit code and the commands. No model, no network.
# What would go wrong if it were wrong: a change to the script could let an old file pass for a new result.
# shellcheck disable=SC2329 # the checks below are passed to "is" by name
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
case $(uname -s) in Darwin) machine=mac ;; *) machine=runner ;; esac
repo=$tmp/repo out=$tmp/repo/results/$machine failed=0
server=.cache/llama/bin/llama-b13647/llama-server

mkdir -p "$repo/scripts" "$tmp/bin"
cp "$here/llama-tables.sh" "$repo/scripts/"
# The stand-in tool notes its command, writes the file after -o and ends with the code in $CODES/WHAT.
cat >"$tmp/tool" <<'TOOL'
#!/usr/bin/env bash
echo "$*" >>"$CALLS"
if [[ $1 == show ]]; then what=show; echo "table with the price of $3"
else
  what=$(basename "$3" .json)
  logs=$5; mkdir -p "$logs"; [[ ! -e $logs/server-1.log ]] || echo "old log in $logs"; touch "$logs/server-1.log"
  echo "table of $what"
  [[ $(cat "$CODES/$what" 2>/dev/null) == 2 ]] || echo new >"$3"
fi
exit "$(cat "$CODES/$what" 2>/dev/null || echo 0)"
TOOL
cat >"$tmp/bin/go" <<'GO'
#!/usr/bin/env bash
cp "$TOOL" "$3" && chmod +x "$3"
GO
chmod +x "$tmp/bin/go"
export PATH=$tmp/bin:$PATH TOOL=$tmp/tool CALLS=$tmp/calls CODES=$tmp/codes
unset TRY

fresh() { # files from "git", no earlier calls, every command ends with 0
  rm -rf "$repo/.cache" "$repo/results" "$CODES" "$CALLS"
  mkdir -p "$repo/.cache/gguf" "$repo/.cache/llama/bin/llama-b13647" "$out" "$CODES"
  touch "$repo/.cache/gguf/q8_0.gguf" "$repo/.cache/gguf/f16.gguf" "$repo/$server" "$CALLS"
  local f
  for f in q8_0-normal q8_0-one q8_0-speed f16-normal f16-one f16-speed; do # speed has no .txt
    echo old >"$out/$f.json"
    [[ $f == *-speed ]] || echo old >"$out/$f.txt"
  done
}
run() { status=0; "$repo/scripts/llama-tables.sh" "$@" >"$tmp/out" 2>&1 || status=$?; }
is() { # is MEANING command...
  local meaning=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "pass    $meaning"; else
    echo "FAIL    $meaning"
    sed 's/^/        /' "$tmp/out" "$CALLS"
    failed=1
  fi
}
says() { grep -qF -- "$1" "$2"; }
none_old() { ! grep -lx old "$@"; }
ran() { [[ $(grep -c . "$CALLS") == "$1" ]]; }
gone() { [[ ! -e $1 ]]; }

fresh && rm "$repo/$server" && run tables
is "without the server it says what to do" says "run 'make models'" "$tmp/out"
is "and ends with 2, old files untouched" test "$status $(cat "$out/q8_0-one.txt")" = "2 old"

fresh && run tables
is "tables ends with 0" test "$status" = 0
is "four runs" ran 4
is "no old table is left" none_old "$out"/*-normal.* "$out"/*-one.*
is "the speed files are not its own" says old "$out/q8_0-speed.json"
is "the command is the design's" says \
  "-memory 4096 -length 128 -limit 512 -low-memory 768 -cuts 32,64,96 -- $server -lv 4 -m .cache/gguf/q8_0.gguf \
--device none -ngl 0 -t 4 -np 8 -kvu -ub {limit} --metrics --port {port} -c {memory}" "$CALLS"
is "each run has its own logs" test "$(echo "$repo"/.cache/logs/*/server-1.log | wc -w)" -eq 4
echo kept >"$repo/.cache/logs/q8_0-one/result.tmp"
run tables
is "a result the tool left among the logs stays" says kept "$repo/.cache/logs/q8_0-one/result.tmp"
is "old server logs go before a run" test "$(grep -c 'old log' "$out"/*.txt | grep -vc ':0')" = 0

fresh && echo 2 >"$CODES/q8_0-normal" && run tables
is "a run that fails stops everything with 2" test "$status" = 2
is "after that one run" ran 1
is "and leaves no old file, and no table of the failed run" test ! -e "$out/q8_0-normal.json" -a \
  ! -e "$out/q8_0-normal.txt" -a ! -e "$out/q8_0-one.txt" -a ! -e "$out/f16-one.json"

fresh && echo 1 >"$CODES/q8_0-one" && run tables
is "a refused row ends with 1" test "$status" = 1
is "after all four runs" ran 4
is "and keeps the refused table" says "table of q8_0-one" "$out/q8_0-one.txt"

fresh && echo new >"$out/q8_0-one.json" && echo new >"$out/f16-one.json" && run speed
is "speed ends with 0" test "$status" = 0
is "the price goes under the one-token table" says "price of $(basename "$repo/results")/$machine/q8_0-speed.json" "$out/q8_0-one.txt"
is "speed leaves the tables' results alone" says old "$out/q8_0-normal.json"
is "speed asks with the memory of the tables" says "-memory 4096 -length 128 -limit 512 -- $server" "$CALLS"
is "only the files of the design are in the folder" test "$(cd "$out" && echo *)" = \
  "$(cd "$out" && echo {f16,q8_0}-{normal.json,normal.txt,one.json,one.txt,speed.json})"
is "the printed price is kept with the logs" says "table of q8_0-speed" "$repo/.cache/logs/q8_0-speed/price.txt"
is "speed has its own logs" test -e "$repo/.cache/logs/f16-speed/server-1.log"

fresh && echo new >"$out/q8_0-one.json" && echo 1 >"$CODES/show" && run speed q8_0
is "a refused price ends with 1" test "$status" = 1
is "and the table is written all the same" says "table with the price" "$out/q8_0-one.txt"
is "one format leaves the other alone" says old "$out/f16-speed.json"

fresh && rm "$out/q8_0-one.json" && run speed q8_0
is "with no one-token results it says so" says "no results/$machine/q8_0-one.json yet" "$tmp/out"
is "and keeps no old table" gone "$out/q8_0-one.txt"

fresh && TRY=1 run tables q8_0
is "a trial is short" says "-length 16 -limit 512 -low-memory 768 -cuts 8 --" "$CALLS"
is "and writes under .cache/try" test -f "$repo/.cache/try/$machine/q8_0-one.json"
is "and touches nothing under results" says old "$out/q8_0-one.txt"
is "and says the gate refuses it" says "The gate refuses" "$tmp/out"

fresh && TRY=yes run tables
is "a mistyped TRY starts nothing" test "$status $(grep -c . "$CALLS")" = "2 0"

exit "$failed"
