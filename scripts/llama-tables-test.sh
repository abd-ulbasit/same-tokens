#!/usr/bin/env bash
# Runs llama-tables.sh in a made-up copy of the repository, with stand-ins for go and for the tool it builds.
# It checks which files a run removes and leaves, its exit code and the commands. No model, no network.
# What would go wrong if it were wrong: a change to the script could let an old file pass for a new result.
# shellcheck disable=SC2329,SC2016 # checks are passed to "is" by name; conditions for a trap stay unexpanded
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)

tmp=$(mktemp -d)
trap '[[ $? == 0 ]] || ended=1; rm -rf "$tmp"; [[ ${ended-} ]] || exit 1' EXIT
case $(uname -s) in Darwin) machine=mac ;; *) machine=runner ;; esac
repo=$tmp/repo out=$tmp/repo/results/$machine failed=0
server=.cache/llama/bin/llama-b13647/llama-server

mkdir -p "$repo/scripts" "$tmp/bin"
cp "$here/llama-tables.sh" "$repo/scripts/"
# The stand-in tool notes its command, writes the file after -o and ends with the code in $CODES/WHAT.
cat >"$tmp/tool" <<'TOOL'
#!/usr/bin/env bash
echo "$*" >>"$CALLS"
if [[ -e $CODES/wait ]]; then # says it is up, waits to be told to end, takes a while; more TERMs change nothing
  lost=${LOST:-0} # so many TERMs are lost before
  # Ignored before the fork: a sleeper that had to ignore them itself could be hit before it had.
  trap '' TERM HUP
  sleep 20 >/dev/null 2>&1 &
  trap '((lost-- > 0)) || { trap "" TERM; kill -9 $!; sleep 1; echo ended >>"$CODES/got"; exit 2; }' TERM
  trap : HUP # as the real tool, it outlives a signal to everything, and so does what it started
  echo $$ >"$CODES/up"
  while kill -0 $! 2>/dev/null; do wait $!; done
  exit 0
fi
[[ -z ${SLOW:-} ]] || { sleep 3 >/dev/null 2>&1; touch "$CODES/ran-on"; }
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
[[ ! -e $CODES/go ]] || exit 1
cp "$TOOL" "$3" && chmod +x "$3"
GO
# uname answers $OS when set; caffeinate tells the test through a pipe.
cat >"$tmp/bin/uname" <<'UNAME'
#!/bin/sh
if [ -n "$OS" ]; then echo "$OS"; else exec /usr/bin/uname "$@"; fi
UNAME
cat >"$tmp/bin/caffeinate" <<'AWAKE'
#!/bin/sh
[ -z "$AWAKE" ] || echo "$*" >"$AWAKE"
AWAKE
# With $RMHIT, that signal reaches the script and the "rm" of one file at once, as one sent to the group does.
# With $RMFAIL, the "rm" of one file fails.
cat >"$tmp/bin/rm" <<'RM'
#!/bin/sh
[ -z "$RMHIT" ] || [ $# != 2 ] || kill "-$RMHIT" "$PPID" $$
[ -z "$RMFAIL" ] || [ $# != 2 ] || exit 1
exec /bin/rm "$@"
RM
chmod +x "$tmp/bin"/*
export PATH=$tmp/bin:$PATH TOOL=$tmp/tool CALLS=$tmp/calls CODES=$tmp/codes
unset TRY OS AWAKE BASH_ENV AT SLOW RMHIT RMFAIL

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
asked() { diff <(printf '%s\n' "$@") "$CALLS"; } # the whole list of calls, in order
gone() { [[ ! -e $1 ]]; }

fresh && rm "$repo/$server" && run tables
is "without the server it says what to do" says "run 'make models'" "$tmp/out"
is "and ends with 2, old files untouched" test "$status $(cat "$out/q8_0-one.txt")" = "2 old"

fresh && run tables
is "tables ends with 0" test "$status" = 0
is "four runs" ran 4
is "no old table is left" none_old "$out"/*-normal.* "$out"/*-one.*
is "the speed files are not its own" says old "$out/q8_0-speed.json"
c="-- $server -lv 4 -m .cache/gguf"
d="--device none -ngl 0 -t 4 -np 8 -kvu -ub {limit} --metrics --port {port} -c {memory}"
r=results/$machine l=.cache/logs
n="-memory 4096 -length 128 -limit 512 -low-memory 768 -cuts 32,64,96"
o="-memory 4096 -length 128 -limit 1 -low-memory 768 -cuts 32,64,96"
is "tables asks for exactly the design's four runs" asked \
  "run -o $r/q8_0-normal.json -logs $l/q8_0-normal $n $c/q8_0.gguf $d" \
  "run -o $r/q8_0-one.json -logs $l/q8_0-one $o $c/q8_0.gguf $d" \
  "run -o $r/f16-normal.json -logs $l/f16-normal $n $c/f16.gguf $d" \
  "run -o $r/f16-one.json -logs $l/f16-one $o $c/f16.gguf $d"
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

fresh && run tables && : >"$CALLS" && run speed
is "speed ends with 0" test "$status" = 0
is "the price goes under the one-token table" says "price of $(basename "$repo/results")/$machine/q8_0-speed.json" "$out/q8_0-one.txt"
is "speed leaves the tables' results alone" says new "$out/q8_0-normal.json"
s="-memory 4096 -length 128 -limit 512"
is "speed measures both formats, then joins the prices" asked \
  "speed -o $r/q8_0-speed.json -logs $l/q8_0-speed $s $c/q8_0.gguf $d" \
  "speed -o $r/f16-speed.json -logs $l/f16-speed $s $c/f16.gguf $d" \
  "show -speed $r/q8_0-speed.json $r/q8_0-one.json" \
  "show -speed $r/f16-speed.json $r/f16-one.json"
is "and says whose table gets the price, and of when" grep -q "$r/f16-one.txt.*$r/f16-one.json.*[0-9]:[0-9][0-9]" "$tmp/out"
is "only the files of the design are in the folder" test "$(cd "$out" && echo *)" = \
  "$(cd "$out" && echo {f16,q8_0}-{normal.json,normal.txt,one.json,one.txt,speed.json})"
is "the printed price is kept with the logs" says "table of q8_0-speed" "$repo/.cache/logs/q8_0-speed/price.txt"
is "speed has its own logs" test -e "$repo/.cache/logs/f16-speed/server-1.log"

fresh && run tables && echo 1 >"$CODES/show" && run speed q8_0
is "a refused price ends with 1" test "$status" = 1
is "and the table is written all the same" says "table with the price" "$out/q8_0-one.txt"
is "one format leaves the other alone" says old "$out/f16-speed.json"

fresh && run speed q8_0
is "a one-token file that was not made here gets no price" ran 1
is "and it says so" says "results/$machine/q8_0-one.json was not made here" "$tmp/out"
is "and keeps no old table" gone "$out/q8_0-one.txt"

fresh && run tables q8_0 && echo other >"$out/q8_0-one.json" && : >"$CALLS" && run speed q8_0
is "nor one that changed since it was made" ran 1

fresh && echo 2 >"$CODES/q8_0-speed" && run speed q8_0
is "a failed speed run leaves no old speed file" gone "$out/q8_0-speed.json"

fresh && rm "$repo/.cache/gguf/f16.gguf" && run tables
is "a missing model file starts nothing" test "$status $(grep -c . "$CALLS") $(cat "$out/q8_0-one.txt")" = "2 0 old"
is "and says the files are not from this machine" says "not from this machine" "$tmp/out"

fresh && touch "$repo/.cache/gguf/q4.gguf" && run tables q4
is "an unknown format starts nothing" test "$status $(grep -c . "$CALLS")" = "2 0"
is "and is named" says "there is no format 'q4'" "$tmp/out"

fresh && mkdir -p "$repo/.cache/bin" && cp "$TOOL" "$repo/.cache/bin/sametokens" &&
  chmod +x "$repo/.cache/bin/sametokens" && touch "$CODES/go" && run tables
is "a failed build stops with 2, and no older build runs" test "$status $(grep -c . "$CALLS")" = "2 0"

# The larger model: one run, into results/larger on every machine.
big=$repo/results/larger
with_larger() {
  fresh && mkdir -p "$big" "$repo/.cache/logs/q8_0-normal" && touch "$repo/.cache/gguf/large.gguf" &&
    echo old >"$big/q8_0-normal.json" && echo old >"$big/q8_0-normal.txt" &&
    echo small >"$repo/.cache/logs/q8_0-normal/server-1.log"
}
with_larger && run larger
is "larger ends with 0" test "$status" = 0
is "larger is one run, the normal setting at cut 64" asked \
  "run -o results/larger/q8_0-normal.json -logs $l/larger-q8_0-normal -memory 4096 -length 128 -limit 512 -low-memory 768 -cuts 64 $c/large.gguf $d"
is "and writes over the old files of results/larger" none_old "$big"/*
is "and leaves the small model's tables alone" says old "$out/q8_0-normal.txt"
is "and the logs of its runs" says small "$repo/.cache/logs/q8_0-normal/server-1.log"
with_larger && rm "$repo/.cache/gguf/large.gguf" && run larger
is "without large.gguf nothing starts" test "$status $(grep -c . "$CALLS") $(cat "$big/q8_0-normal.txt")" = "2 0 old"
is "and it says what to run" says "run 'make larger'" "$tmp/out"
with_larger && rm "$repo/$server" && run larger
is "without the server it says the same" says "run 'make larger'" "$tmp/out"
with_larger && run larger f16
is "larger takes no format" test "$status $(grep -c . "$CALLS") $(cat "$big/q8_0-normal.txt")" = "2 0 old"
with_larger && echo 1 >"$CODES/q8_0-normal" && run larger
is "a refused row of the larger model ends with 1" test "$status" = 1
with_larger && echo 2 >"$CODES/q8_0-normal" && run larger
is "a failed run of the larger model leaves no old file" test "$status" = 2 -a \
  ! -e "$big/q8_0-normal.json" -a ! -e "$big/q8_0-normal.txt"
with_larger && TRY=1 run larger
is "a trial of the larger model is short" says "-length 16 -limit 512 -low-memory 768 -cuts 8 --" "$CALLS"
is "and writes under .cache/try" test -f "$repo/.cache/try/larger/q8_0-normal.json"
is "and touches nothing under results" says old "$big/q8_0-normal.txt"

fresh && rm "$out/q8_0-one.txt" && mkdir "$out/q8_0-one.txt" && run tables
is "a file that cannot be removed stops with 2" test "$status $(grep -c . "$CALLS")" = "2 0"
fresh && rm -rf "$repo/.cache/bin" && touch "$repo/.cache/bin" && run tables
is "a folder that cannot be made stops with 2" test "$status $(grep -c . "$CALLS")" = "2 0"

mkfifo "$tmp/awake"
exec 9<>"$tmp/awake"
fresh && OS=Darwin AWAKE=$tmp/awake run tables q8_0
awake= && read -r -t 10 -u 9 awake || true
is "a Mac is kept awake while the script runs" grep -qE '^-i -w [0-9]+$' <<<"$awake"
is "and writes to results/mac" test -f "$repo/results/mac/q8_0-one.json"

# signalled SIGNAL [group]: sends it while the tool is at work, to the script alone, or as an impatient reader
# does with Ctrl-C: several times, and to everything the script has started.
signalled() {
  fresh && touch "$CODES/wait" && mkfifo "$CODES/up"
  set -m # without it a background script starts with INT ignored
  "$repo/scripts/llama-tables.sh" tables >"$tmp/out" 2>&1 &
  script=$!
  set +m
  read -r toolpid <"$CODES/up"
  kill "-$1" "$script"
  if [[ ${2:-} == group ]]; then
    for _ in 1 2 3 4 5; do sleep 0.3 && kill "-$1" -- "-$script" 2>/dev/null || :; done
  fi
  status=0 && wait "$script" || status=$?
  alive=no
  ! kill -0 "$toolpid" 2>/dev/null || { alive=yes && kill "$toolpid"; } # one that was left behind
}
for signal in TERM INT HUP; do
  # A signal ignored when this test started (INT in a background job, HUP under nohup) cannot be tried.
  [[ -n $(bash -c "trap : $signal; trap -p $signal") ]] || { echo "SKIP    $signal is ignored here"; continue; }
  signalled $signal
  is "$signal to the script ends the tool before the script ends" test "$alive $(cat "$CODES/got")" = "no ended"
  is "and the script ends with 2, after that one run" test "$status $(grep -c . "$CALLS")" = "2 1"
  is "and leaves no table" test ! -e "$out/q8_0-normal.txt"
  LOST=2 signalled $signal group
  is "$signal again and again ends neither of them early" test "$status $alive $(cat "$CODES/got")" = "2 no ended"
  fresh && echo 2 >"$CODES/q8_0-normal" && RMHIT=$signal run tables
  is "$signal while a stopped run's table is removed: it is gone, and the exit code is 2" \
    test "$status" = 2 -a ! -e "$out/q8_0-normal.txt"
done
LOST=2 signalled TERM
is "TERM is sent again until the tool has gone" test "$status $alive $(cat "$CODES/got")" = "2 no ended"
fresh && echo 2 >"$CODES/q8_0-normal" && RMFAIL=1 run tables
is "a table that cannot be removed ends with 2, not with the 1 of a refused row" test "$status" = 2
is "and the message names the file" grep -q "removing results/.*/q8_0-normal.txt failed" "$tmp/out"

# Outside a run of the tool: the script sends itself TERM before the first command that matches $AT, by a
# trap that bash reads from BASH_ENV, which also notes every start of the tool.
cat >"$tmp/at" <<'AT'
set -T # the trap holds inside functions too; $0 is the script's name only once it runs
trap 'if [[ $0 == */llama-tables.sh ]]; then
    if [[ $BASH_COMMAND == "pid=\$!" ]]; then echo >>"$CODES/started"; fi
    if [[ -n $AT ]] && eval "$AT"; then AT=; kill -TERM $$; fi; fi' DEBUG
AT
# signal_at MEANING WANT CONDITION: WANT is the exit code and the number of starts of the tool.
signal_at() {
  fresh && AT=$3 BASH_ENV=$tmp/at run tables
  is "$1" test "$status $(cat "$CODES/started" 2>/dev/null | wc -l | tr -d ' ')" = "$2" -a ! -e "$CODES/ran-on"
}
signal_at "TERM during the build ends with 2, and the tool is never started" "2 0" '[[ $BASH_COMMAND == "go build"* ]]'
signal_at "TERM after the last run ends with 2" "2 4" '[[ $BASH_COMMAND == shasum* && $format == f16 ]]'
# This trap runs before the script knows the tool's pid: only the look after that can stop the tool.
SLOW=1 signal_at "TERM as the tool starts stops that tool" "2 1" '[[ $BASH_COMMAND == "pid=\$!" ]]'
fresh && TRY=1 run tables q8_0
is "a trial is short" says "-length 16 -limit 512 -low-memory 768 -cuts 8 --" "$CALLS"
is "and writes under .cache/try" test -f "$repo/.cache/try/$machine/q8_0-one.json"
is "and touches nothing under results" says old "$out/q8_0-one.txt"
is "and says the gate refuses it" says "The gate refuses" "$tmp/out"
fresh && TRY=yes run tables
is "a mistyped TRY starts nothing" test "$status $(grep -c . "$CALLS")" = "2 0"
ended=1
exit "$failed"
