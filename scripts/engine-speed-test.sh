#!/usr/bin/env bash
# Runs "engine.sh speed" in copies of the repository, with a made-up engine and the real judge. The machine is
# made up too, so this runs anywhere.
# What would go wrong if it were wrong: a slow run could be replaced, or stopped without a trace.
# Checks are passed to "is" by name, and variables are shared with engine-test-lib.sh.
# shellcheck disable=SC2329,SC2154,SC2034
set -euo pipefail
# shellcheck source=/dev/null
. "$(dirname "$0")/engine-test-lib.sh"

# A made-up run of the real reference: 16 answers of 64 tokens. LAST is about the seconds per answer. With
# $CODES/wrong one token is wrong, with $CODES/die the engine leaves no file ($CODES/die-at: only in that run),
# and with $CODES/hold the first run waits to be told to go on.
judge "$tmp/fast"
cat >"$tmp/fast/engine" <<'FAST'
#!/usr/bin/env bash
echo "engine $*" >>"$CALLS"
env | grep ^GO >>"$CODES/env"
[[ ! -e $CODES/die && $8 != *"-$(cat "$CODES/die-at" 2>/dev/null).json" ]] || exit 2
[[ ! -e $CODES/hold ]] || { mv "$CODES/hold" "$CODES/held"; echo up >"$CODES/up"; read -r _ <"$CODES/go-on"; }
[[ ! -e $8 ]] || exit 2
prints=$(printf '"0000000000000000",%.0s' {1..64})
number=${8##*-} number=${number%.json} # in the times: the judge takes runs with the same ones for a copy
{
  printf '{"sha256":"%s",\n"threads":1,\n"largest_step":1,\n"load":1.25,\n"answers":[\n' "$(shasum -a 256 "$2" | cut -d' ' -f1)"
  sed -n 's/.*"answer": \[\([^]]*\)\].*/\1/p' reference/tokens.json | tr -d ' ' |
    { if [[ -e $CODES/wrong ]]; then sed '1s/^[0-9]*,/1,/'; else cat; fi; } |
    sed "s/.*/{\"tokens\":[&],\"fingerprints\":[${prints%,}],\"first\":1,\"last\":${LAST:-5}.${number}},/; \$s/,\$/],/"
  printf '"values":[]}\n'
} >"$8"
FAST
chmod +x "$tmp/fast/engine"

# The speed rule wants the real reference; only the sha256 is that of a made-up model file.
echo "not a model" >"$tmp/model"
madeup=$(shasum -a 256 "$tmp/model" | cut -d' ' -f1)
for f in tokens values; do
  sed "s/\"sha256\": \"[0-9a-f]*\"/\"sha256\": \"$madeup\"/" "$here/reference/$f.json" >"$tmp/$f.json"
done
speed() { repo=$tmp/speed STUB=$tmp/fast && copy "$repo" "$tmp/tokens.json" "$tmp/values.json" "$tmp/model"; }

f=docs/evidence/engine-speed
kept() { (cd "$repo/$f" && shasum -a 256 -- *); }
started() { grep -c . "$repo/$f-starts.txt"; }
there() { (cd "$repo/$f" && echo *); }
files() { find "$repo/$f" -type f | wc -l | tr -d ' '; }
# take NUMBER...: removes those runs from the copy.
take() { local n; for n; do rm "${repo:?}/${f:?}/speed-00${n:?}.json"; done; }
untouched() { test ! -e "$repo/docs" -a "$(grep -c . "$CALLS")" = 0; }
# A start line as it is printed again after the verdict.
printed() { grep -qxF -- "$(grep " run $1 " "$repo/$f-starts.txt" | head -1)" "$tmp/out"; }

if part rule; then
speed && run speed
is "three runs, then the rule" ends 0 "fast enough:"
is "it says to leave the machine alone, with the load" \
  says "LEAVE THE MACHINE ALONE until this ends. Every run is kept, also a slow one. Load now: 1.25"
is "three files" test "$(there)" = "speed-001.json speed-002.json speed-003.json"
is "each on 1 thread, as many rows as fit" test "$(grep ^engine "$CALLS" | sed 's/.* -threads/-threads/' | uniq -c | tr -s ' ')" = \
  " 3 -threads 1 -piece 0"
sha=$(shasum -a 256 "$tmp/fast/engine" | cut -d' ' -f1)
is "a line for each start, with time, number, load, processor and the program's sha256" test "$(grep -cE \
  "^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:]{8}Z run 00[123] load 1\.25 processor Apple M1 Pro engine $sha$" \
  "$repo/$f-starts.txt")" = 3
is "with every start followed by its run, none is listed" test "$(grep -c 'no run of their own' "$tmp/out")" = 0
before=$(kept)
LAST=6 run speed
is "a second call adds three" test "$status $(started) $(there | wc -w | tr -d ' ')" = "0 6 6"
is "and changes no run that was there" test "$(kept | head -3)" = "$before"
LAST=8 run speed
is "a slow run on a quiet machine stops" ends 1 "too slow: stop"

fi
if part settings; then
speed && spoiled run speed
is "settings from outside reach neither the build nor the engine" clean "$CODES/goenv"
is "nor the runs" clean "$CODES/env"

fi
if part machine; then
# The machine. Each is refused before anything is built or written.
speed && PROCESSOR="Apple M1 Max" run speed
is "another processor is refused" ends 2 "the processor here is 'Apple M1 Max'. 'make engine' prints the seconds"
is "and nothing is started or written" untouched
speed && PROCESSOR=fail run speed
is "a processor that cannot be read is refused" ends 2 "the processor here is 'not to be read'"
is "and nothing is started or written then" untouched
speed && LOWPOWER=1 run speed
is "Low Power Mode is refused" ends 2 "does not show lowpowermode 0"
is "and nothing is started or written so" untouched
speed && LOWPOWER='' run speed
is "no word of Low Power Mode is refused too" ends 2 "does not show lowpowermode 0"

fi
if part errors; then
speed && echo "no load here" >"$CODES/uptime" && run speed
is "a load that is no number stops with 2" ends 2 "reading the load gave 'no'"
is "before any start" test ! -e "$repo/$f-starts.txt" -a "$(engines)" = 0
speed && echo fail >"$CODES/uptime" && run speed
is "an uptime that fails stops with 2" ends 2 "uptime failed"
speed && : >"$CODES/crash" && run speed
is "a judge that ends with another code gives 2" test "$status" = 2

fi
if part folder; then
speed && run speed && take 2 && : >"$CALLS" && run speed
is "a run taken out of the middle is not filled in" ends 2 "speed-002.json is not there"
is "and nothing runs" test "$(engines) $(started)" = "0 3"
speed && run speed && : >"$repo/$f/speed-004.json.tmp-123" && : >"$CALLS" && run speed
is "a half-written file is named for what it is" \
  ends 2 "speed-004.json.tmp-123 was left by the engine while it saved a run"
is "and nothing runs beside it" test "$(engines)" = 0

# cut_off MEANING NAME: the call with that run file in the folder is refused, before anything runs.
cut_off() {
  : >"$CALLS"
  run speed
  is "$1" ends 2 "$2 does not end with '}' and a new line"
  is "and nothing runs or is started then" test "$(engines) $(started)" = "0 3"
}
speed && run speed && : >"$repo/$f/speed-004.json"
cut_off "an empty run file is named" speed-004.json
speed && run speed && head -c 200 "$repo/$f/speed-003.json" >"$repo/$f/speed-004.json"
cut_off "half a run file is named" speed-004.json
# One byte short: the last line is whole but for its newline.
speed && run speed && text=$(cat "$repo/$f/speed-002.json") && printf '%s' "$text" >"$repo/$f/speed-002.json"
cut_off "a run file without its last newline is named" speed-002.json
speed && run speed && printf '{"values":[\n' >"$repo/$f/speed-002.json"
cut_off "a run file cut after a line is named" speed-002.json
# The first run of a three has no run beside it that the judge would look at.
speed && mkdir -p "$repo/$f" && : >"$repo/$f/speed-001.json" && run speed
is "an empty first run file stops it too" ends 2 "speed-001.json does not end with"
is "before any start" test ! -e "$repo/$f-starts.txt" -a "$(engines)" = 0
# The runs that are kept for good must all pass the look.
status=0
(
  stop() { echo "$*" && exit 2; }
  # shellcheck source=/dev/null
  . "$here/scripts/engine-speed.sh"
  folder=$here/$f
  count_runs && ((runs > 0))
) >"$tmp/out" 2>&1 || status=$?
is "every committed run file passes" test "$status" = 0

fi
if part cut; then
speed && run speed && take 2 3 && : >"$CALLS" && run speed
is "a three that was cut short is filled up, not begun anew" test "$(engines) $(there)" = \
  "2 speed-001.json speed-002.json speed-003.json"
is "and it says so" says "filling it up"
is "but runs that were started twice are not three in a row" \
  ends 1 "not three in a row: run 002 was started 2 times. Run it again for three more."
LAST=6 run speed
is "three more, each started once, pass" ends 0 "fast enough:"
is "and the old starts are still listed" printed 002
is "with their whole lines, two of them" test "$(grep -c ' run 00[23] load' "$tmp/out")" = 2

mkdir "$tmp/changed"
judge "$tmp/changed"
{ cat "$tmp/fast/engine" && echo "# changed"; } >"$tmp/changed/engine"
chmod +x "$tmp/changed/engine"
speed && run speed && take 3 && before=$(kept) && cp "$repo/$f-starts.txt" "$tmp/starts" && : >"$CALLS" &&
  STUB=$tmp/changed && run speed
is "another program does not finish the three" ends 2 "the three was begun with another engine"
is "and says what it needs" says "A new folder needs a pull request that says why."
is "and nothing runs" test "$(engines)" = 0
is "and nothing changes" test "$(kept)" = "$before" -a "$(cat "$tmp/starts")" = "$(cat "$repo/$f-starts.txt")"
# Two threes of two programs: the second is filled up with its own, which only the last start line knows.
speed && run speed && STUB=$tmp/changed && run speed && take 5 6 && : >"$CALLS" && run speed
is "the last start says which program began the three" test "$(engines) $(files)" = "2 6"

fi
if part starts; then
# damaged MEANING TEXT: the call after a damage to the list of starts is refused, and starts and writes nothing.
listed() { { cat "$repo/$f-starts.txt" 2>/dev/null || true; } | shasum; }
damaged() {
  local before
  before=$(listed) && : >"$CALLS" && run speed
  is "$1" ends 2 "$2"
  is "and nothing runs or is written then" test "$(engines) $(listed)" = "0 $before"
}
speed && run speed && printf '2026-12-24T10:00:00Z run 0' >>"$repo/$f-starts.txt"
damaged "a start that was cut off is refused" "does not end with a newline"
is "and the advice keeps the starts that git does not have yet" ends 2 "Keep every other line"
speed && run speed && text=$(cat "$repo/$f-starts.txt") && printf '%s' "$text" >"$repo/$f-starts.txt"
damaged "a whole last line with no newline is refused too" "does not end with a newline"
speed && run speed && { printf '2026-12-24T10:00:00Z run 0' && tail -n 1 "$repo/$f-starts.txt"; } >"$tmp/joined" &&
  cat "$tmp/joined" >>"$repo/$f-starts.txt"
damaged "two starts in one line are refused" "line 4 of docs/evidence/engine-speed-starts.txt is not a start"
speed && run speed && sed 1d "$repo/$f-starts.txt" >"$tmp/starts" && cp "$tmp/starts" "$repo/$f-starts.txt"
damaged "a run whose start is lost is refused" "run 001 is in the folder, but"
speed && run speed && rm "${repo:?}/${f:?}-starts.txt"
damaged "a list of starts that is gone beside a whole three is refused" "run 001 is in the folder, but"

fi
if part stopped; then
speed && echo 003 >"$CODES/die-at" && run speed
rm "${CODES:?}/die-at" && run speed
is "a stop in the last run of a three breaks the row too" ends 1 "not three in a row: run 003 was started 2 times."
speed && : >"$CODES/die" && run speed
is "a run that fails ends with 2" ends 2 "the engine failed in run 001"
is "and its start stays, with no run file" test "$(started) $(files)" = "1 0"
rm "${CODES:?}/die" && run speed
is "the next call does not pass with that three" ends 1 "not three in a row: run 001 was started 2 times."
is "and prints the start that left no run" printed 001
is "that one alone" test "$(grep -c ' run 00[0-9] load' "$tmp/out")" = 1
speed && : >"$CODES/die" && run speed
rm "${CODES:?}/die" && LAST=8 run speed
is "too slow stays too slow" ends 1 "too slow: stop"
is "and says nothing of a row" test "$(grep -c 'in a row' "$tmp/out")" = 0
is "but still prints the start" printed 001

fi
if part refused; then
speed && : >"$CODES/wrong" && run speed
is "a run with a wrong token is refused" ends 2 "speed-001.json: question 1: token 1 is 1"
is "and stays" test -f "$repo/$f/speed-003.json"
is "and the script says what it needs" says "a run that is refused stays"
rm "${CODES:?}/wrong" && : >"$CALLS" && run speed
is "nothing is added to a folder that is refused" ends 2 "are refused already"
is "and nothing runs" test "$(engines) $(started)" = "0 3"

fi
# held: a call that waits inside its first run, in a process group of its own.
held() {
  speed && : >"$CODES/hold" && mkfifo "$CODES/up" "$CODES/go-on"
  # Open both ways, so that a script or engine that ends too soon cannot leave this test waiting for ever.
  exec 8<>"$CODES/go-on" 9<>"$CODES/up"
  set -m # a group of its own, to stop it as Ctrl-C stops everything in front
  "$repo/scripts/engine.sh" speed >"$tmp/first" 2>&1 &
  first=$!
  set +m
  read -r -t 60 -u 9 _ || true
}
over() { status=0 && wait "$first" || status=$?; }

if part held; then
held && run speed
is "a second call while one runs is turned away" ends 2 "is running"
is "and adds no start and no run" test "$(engines) $(started)" = "1 1"
echo >&8 && over
is "and the first one ends well, with its own three" test "$status $(started)" = "0 3"
is "and gives up the lock" test ! -e "$repo/.cache/engine.lock"

held && kill -TERM -- "-$first" && over
is "a run that is stopped ends with 2" test "$status $(started) $(files)" = "2 1 0"
is "and gives up the lock too" test ! -e "$repo/.cache/engine.lock"
run speed
is "and the call after it does not pass" ends 1 "not three in a row: run 001 was started 2 times."

# TERM to the script alone: it waits for the engine, which still runs, and ends with 2.
held && kill -TERM "$first" && echo >&8 && over
is "TERM to the script alone lets the run end, and then ends with 2" test "$status $(files)" = "2 1"
fi
finish
