#!/usr/bin/env bash
# Runs together.sh in copies of the repository, with the tiny model through the real engine and judge. The
# judge wants 16 questions of 64 tokens, so this test makes such a reference for the tiny model first: the
# prompts have the lengths of the real ones, the answers are the engine's own. No download.
# What would go wrong if it were wrong: together.sh could end green without the fast path having failed,
# and milestone 3 would be called done on a run that shows nothing.
# Checks are passed to "is" by name, and variables are shared with engine-test-lib.sh.
# shellcheck disable=SC2329,SC2154,SC2034
set -euo pipefail
# shellcheck source=/dev/null
. "$(dirname "$0")/engine-test-lib.sh"
(cd "$here" && "$realgo" build -o "$tmp/real-engine" ./cmd/engine)
model=$here/reference/tiny/model.safetensors

# The reference: the real prompts, each token taken modulo 64, the size of the tiny vocabulary.
prompts=$(sed -n 's/.*"prompt": \(\[[0-9, ]*\]\).*/\1/p' "$here/reference/tokens.json" |
  awk -F'[][ ,]+' '{ s = ""; for (i = 2; i < NF; i++) s = s (s == "" ? "" : ",") $i % 64; print "[" s "]" }')
{
  printf '{"length":64,\n"questions":[\n%s],\n' "$(sed '$!s/$/,/' <<<"$prompts")"
  printf '"watch":[\n{"question":1,"position":0},\n{"question":1,"position":63}]}\n'
} >"$tmp/first-ask.json"
"$tmp/real-engine" -model "$model" -sizes tiny -ask "$tmp/first-ask.json" -out "$tmp/first.json" 2>/dev/null
sha=$(sed -n 's/^{"sha256":"\([0-9a-f]*\)",$/\1/p' "$tmp/first.json")
{
  printf '{\n  "sha256": "%s",\n  "numbers": "float32",\n  "made_on": "a test",\n' "$sha"
  printf '  "smallest_gap": {"gap": 0, "question": 1, "step": 1},\n  "questions": [\n'
  paste -d'|' <(printf '%s\n' "$prompts") \
    <(sed -n 's/^{"tokens":\(\[[0-9,]*\]\).*/\1/p' "$tmp/first.json") |
    sed 's/^\(.*\)|\(.*\)$/{"prompt": \1, "answer": \2, "gaps": [0]},/; $s/,$//'
  printf '  ]\n}\n'
} >"$tmp/tokens.json"
{
  printf '{"sha256": "%s", "tolerance": 5e-06, "values": [\n' "$sha"
  awk '/^"values":\[/ { on = 1; next } on { print } on && /\]}\]/ { exit }' "$tmp/first.json" |
    sed 's/\(\]}\)\].*/\1/'
  printf ']}\n'
} >"$tmp/values.json"

# The stand-in engine is the real one with the tiny model. A file in $CODES, holding the number of a run,
# changes that run: fail, silent (no file), stop-TERM or stop-INT (the signal to the script), safe (no
# -break-rule-1), fast (with it), fingerprint (one is another), unsaid (the file does not say "broken").
# Also slow (it takes a second longer) and stop-HUP. $CODES/blocks and $CODES/together hold another number for the runs with several requests.
judge "$tmp/tiny"
cat >"$tmp/tiny/engine" <<TINY
#!/usr/bin/env bash
echo "engine \$*" >>"\$CALLS"
env | grep ^GO >>"\$CODES/env"
n=\$(grep -c ^engine "\$CALLS")
here() { [[ -e \$CODES/\$1 && \$(<"\$CODES/\$1") == *\$n* ]]; }
! here fail || exit 2
! here slow || sleep 1
for signal in TERM INT HUP; do ! here stop-\$signal || kill -\$signal \$PPID; done
! here silent || exit 0
args=("\${@//smollm2/tiny}")
for i in "\${!args[@]}"; do
  for name in blocks together; do
    [[ \${args[i]} != -\$name || ! -e \$CODES/\$name ]] || args[i + 1]=\$(<"\$CODES/\$name")
  done
  [[ \${args[i]} != -break-rule-1 ]] || ! here safe || unset "args[i]"
done
! here fast || args+=(-break-rule-1)
# The engine gives the same file for the same flags, so each set is run once and copied after that. Not over a
# file that is there: the engine refuses that, and so must this.
out=\${8}
kept=$tmp/run-\$(printf '%s ' "\${args[@]}" | sed 's/ -out [^ ]*//' | cksum | tr ' ' -)
if [[ -e \$kept && ! -e \$out ]]; then
  cp "\$kept" "\$out"
else
  GOMAXPROCS=4 "$tmp/real-engine" "\${args[@]}" 2>/dev/null || exit
  cp "\$out" "\$kept"
fi
change() { sed "\$1" "\$out" >"\$out.new" && mv "\$out.new" "\$out"; }
! here fingerprint || change '1,/"fingerprints"/s/"fingerprints":\["[0-9a-f]*"/"fingerprints":["ffffffffffffffff"/'
! here unsaid || change '/^"broken":"rule 1",$/d'
TINY
chmod +x "$tmp/tiny/engine"
# $CODES/code-1 and code-2: the judge does its work and then ends with that code, for one of its comparisons.
mv "$tmp/tiny/verdict" "$tmp/tiny/judge"
cat >"$tmp/tiny/verdict" <<VERDICT
#!/usr/bin/env bash
[[ \$1 != together ]] || echo "verdict \$*" >>"\$CALLS"
"$tmp/tiny/judge" "\$@"
status=\$?
n=\$(grep -c ^verdict "\$CALLS")
[[ \$1 != together || ! -e \$CODES/code-\$n ]] || status=\$(<"\$CODES/code-\$n")
exit "\$status"
VERDICT
chmod +x "$tmp/tiny/verdict"

tiny() {
  repo=$tmp/check STUB=$tmp/tiny
  copy "$repo" "$tmp/tokens.json" "$tmp/values.json" "$model"
  cp "$here/scripts/together.sh" "$repo/scripts/"
}
with() { echo "$2" >"$CODES/$1"; } # with NAME WHAT: sets one of the files above
run() { status=0; "$repo/scripts/together.sh" >"$tmp/out" 2>&1 || status=$?; }
unlocked() { test ! -e "$repo/.cache/engine.lock"; }
# So many blocks that nobody is pushed out.
no_push_blocks=200
passed="together: passed"
files=.cache/together
safe_no="together: the safe path did not pass"
fast_no="together: the fast path was not caught"

if part passes; then
tiny && run
is "an honest engine passes" ends 0 "$passed"
is "the programs are built without paths" \
  grep -q "^go build -trimpath -buildvcs=false -o .cache/together/bin/engine ./cmd/engine$" "$CALLS"
is "the four runs are the design's" diff <(grep ^engine "$CALLS" | sed 's/.*\.json -out [^ ]* //') <(printf '%s\n' \
  "-piece 1 -threads 4" "-piece 7 -threads 2" "-together 8 -blocks 32 -piece 32 -threads 4" \
  "-together 8 -blocks 32 -piece 32 -threads 4 -break-rule-1")
is "the judge compares the safe run, then the fast one" diff <(grep ^verdict "$CALLS" | sed 's/.* //') \
  <(printf '%s\n' .cache/together/together.json .cache/together/fast.json)
is "the headings are in order, each run's and then each judgement's" diff <(grep '^== ' "$tmp/out") <(printf '== %s\n' \
  "run 1 of 4: each question alone, one row a step, on 4 threads" \
  "run 2 of 4: each question alone again, 7 rows a step, on 2 threads" \
  "run 3 of 4: together, up to 8 questions at once, 32 blocks, 32 rows a step" \
  "run 4 of 4: together again, on the fast path that breaks rule 1 on purpose" \
  "judging the safe path: not one bit may differ from alone" \
  "judging the fast path: 'differ' is what we want to see here: it shows that the fast path is caught")
is "the judge's lines stand under their own headings, to the last one" diff \
  <(sed -n '/^== judging/,$p' "$tmp/out" | grep -E '^(== |path: |ok  |differ  )' | sed 's/^\(== judging the [a-z]* path\).*/\1/') \
  <(printf '%s\n' "== judging the safe path" "path: the safe one" \
    "ok      verdict together $files/alone.json $files/again.json $files/together.json" "== judging the fast path" \
    "path: the one that breaks rule 1 on purpose" "differ  verdict together $files/alone.json $files/again.json $files/fast.json")
is "each run's time and the load are told" test "$(grep -c '^took [0-9]* s, load before: 1.25 1.50 1.75$' "$tmp/out")" = 4
is "the four run files stay" test -s "$repo/.cache/together/alone.json" -a -s "$repo/.cache/together/again.json" \
  -a -s "$repo/.cache/together/together.json" -a -s "$repo/.cache/together/fast.json"
is "and the lock is gone" unlocked
: >"$CALLS" && with slow 1 && run
is "a run that takes a second is not told as 0 s" grep -q -m1 '^took [1-9][0-9]* s' "$tmp/out"
is "old files are removed first, so a second call passes too" ends 0 "$passed"
: >"$CALLS" && with silent 3 && run
is "an old file of an earlier run does not stand in for this one" ends 2 ".cache/together/together.json: no such file"
fi

if part start; then
tiny && PROCESSORS=2 run
is "a machine with too few processors is told at the start" ends 2 "there are 2 processors here"
is "and starts nothing" test "$(grep -c . "$CALLS")" = 0
tiny && status=0 && { "$repo/scripts/together.sh" fast >"$tmp/out" 2>&1 || status=$?; }
is "an argument is refused" ends 2 "usage: together.sh"
is "and starts nothing" test "$(grep -c . "$CALLS")" = 0
tiny && mkdir -p "$repo/$files" && : >"$repo/.cache/engine.lock" && echo old >"$repo/$files/alone.json" && run
is "a call while make engine runs is turned away" ends 2 "is running"
is "and starts nothing, and leaves the other's lock" test "$(grep -c . "$CALLS")" = 0 -a -f "$repo/.cache/engine.lock"
is "nor removes what may be the other's files" test -s "$repo/$files/alone.json"
tiny && echo x >>"$repo/.cache/hf/hub/m/blobs/it" && run
is "a model with another sha256 is not taken" ends 2 "(1 model files with another one): run 'make reference'"
is "and starts nothing" test "$(engines)" = 0
tiny && : >"$CODES/go" && run
is "a build that fails ends with 2" ends 2 "building cmd/engine failed"
tiny && spoiled run
is "settings from outside reach neither the build nor the engine" clean "$CODES/goenv"
is "nor the runs" clean "$CODES/env"
is "go is told to read no settings file and to use no C" \
  test "$(grep -cxE 'GOENV=off|CGO_ENABLED=0' "$CODES/goenv")" = 4
tiny && mkdir -p "$tmp/cdpath/scripts" && status=0 &&
  { (cd "$repo" && CDPATH=$tmp/cdpath scripts/together.sh) >"$tmp/out" 2>&1 || status=$?; }
is "CDPATH does not lead it to another folder" ends 0 "$passed"
fi

if part lock; then
lock_tests together.sh
fi

if part safe; then
tiny && with fingerprint 3 && run
is "one fingerprint changed in the run together is not passed" ends 1 "$safe_no"
tiny && with fast 3 && run
is "a safe run that is the fast one is not passed" ends 1 "$safe_no"
tiny && with code-1 1 && run
is "the judge's 1 for the safe run is not passed" ends 1 "$safe_no"
tiny && with code-1 2 && run
is "the judge's 2 for the safe run ends with 2" ends 2 "together: the safe path could not be judged"
tiny && with blocks "$no_push_blocks" && run
is "$no_push_blocks blocks, so that nobody is pushed out, is refused" ends 2 "0 push-outs in an answer"
tiny && with together 1 && run
is "one request at a time is refused" ends 2 "want at least 2, 1, 1 and 1"
tiny && with code-1 3 && run
is "a judge that ends with another code gives 2" test "$status" = 2
fi

if part fast; then
tiny && with safe 4 && run
is "a fast run that is really the safe one is not passed" ends 1 "$fast_no"
tiny && with unsaid 4 && run
is "a fast run that does not say it broke rule 1 is not passed" ends 1 "does not say that it broke rule 1"
tiny && with code-2 0 && run
is "the judge's 0 for the fast run is not passed" ends 1 "$fast_no"
tiny && with code-2 2 && run
is "a fast run that is refused is no proof" ends 2 "together: the fast path could not be judged"
tiny && with code-1 1 && with code-2 2 && run
is "the worse of the two decides" test "$status" = 2
fi

if part broken; then
names=(first second third fourth)
for n in 1 2 3 4; do
  tiny && with fail "$n" && run
  is "an engine that fails in run $n ends with 2" ends 2 "the engine failed in the ${names[n - 1]} run"
  is "and nothing is judged, and the lock is gone" test "$(grep -c ^verdict "$CALLS")" = 0 -a ! -e "$repo/.cache/engine.lock"
done
# Started with bash and not through "env" in its first line: the env of Ubuntu 26.04 puts /dev/null in the place of
# a closed output, and then there is nothing left to notice.
tiny && status=0 && { bash "$repo/scripts/together.sh" >&- 2>"$tmp/out" || status=$?; }
is "with standard output closed nothing is judged, and it ends with 2" ends 2 "writing to standard output failed"
is "and gives up the lock" unlocked
tiny && status=0 && { bash "$repo/scripts/together.sh" >&- 2>&- || status=$?; }
is "with both outputs closed it still ends with 2" test "$status" = 2
tiny && with code-1 2 && status=0 && { bash "$repo/scripts/together.sh" >"$tmp/out" 2>&- || status=$?; }
is "and so does a refused run whose reason nobody can read" test "$status" = 2
for signal in TERM INT HUP; do
  tiny && with "stop-$signal" 1 && run
  is "stopped with $signal: it ends with 2" test "$status" = 2
  is "without the next run" test "$(engines)" = 1
  is "and gives up the lock" unlocked
done
fi
finish
