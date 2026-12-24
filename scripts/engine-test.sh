#!/usr/bin/env bash
# Runs "engine.sh check" in copies of the repository, with the tiny model through the real engine and judge.
# What would go wrong if it were wrong: engine.sh could end green without the judge, or reuse an old file.
# Checks are passed to "is" by name, and variables are shared with engine-test-lib.sh.
# shellcheck disable=SC2329,SC2154,SC2034
set -euo pipefail
# shellcheck source=/dev/null
. "$(dirname "$0")/engine-test-lib.sh"
(cd "$here" && "$realgo" build -o "$tmp/real-engine" ./cmd/engine)

# The tiny model through the real engine. $CODES/again, fail and token break the second run.
judge "$tmp/tiny"
cat >"$tmp/tiny/engine" <<TINY
#!/usr/bin/env bash
echo "engine \$*" >>"\$CALLS"
env | grep ^GO >>"\$CODES/env"
args=("\${@//smollm2/tiny}") out=\${8}
second=0; [[ \$(grep -c ^engine "\$CALLS") != 2 ]] || second=1
[[ \$second == 0 || ! -e \$CODES/fail ]] || exit 2
# As the first run: 1 thread, whole.
[[ \$second == 0 || ! -e \$CODES/again ]] || args=("\${args[@]:0:8}" -threads 1 -piece 0)
GOMAXPROCS=4 "$tmp/real-engine" "\${args[@]}" 2>/dev/null || exit
if [[ \$second == 1 && -e \$CODES/token ]]; then
  sed '/"tokens":/s/\[[0-9]*,/[63,/' "\$out" >"\$out.new" && mv "\$out.new" "\$out"
fi
TINY
chmod +x "$tmp/tiny/engine"
tiny() {
  repo=$tmp/check STUB=$tmp/tiny
  copy "$repo" "$here/reference/tiny/tokens.json" "$here/reference/tiny/values.json" "$here/reference/tiny/model.safetensors"
}

if part runs; then
tiny && run check
is "an honest engine passes" ends 0 "ok      verdict runs"
is "the programs are built without paths, so that their sha256 means something" \
  grep -q "^go build -trimpath -buildvcs=false -o .cache/engine/bin/engine ./cmd/engine$" "$CALLS"
is "whole on 1 thread, then pieces of 7 on 4" diff <(grep ^engine "$CALLS" | sed 's/.* -threads/-threads/') \
  <(printf '%s\n' "-threads 1 -piece 0" "-threads 4 -piece 7")
is "and the lock is gone" test ! -e "$repo/.cache/engine.lock"
: >"$CALLS" && echo old >"$repo/.cache/engine/whole.json" && run check
is "old files are removed first, so a second call passes too" ends 0 "ok      verdict runs"

tiny && spoiled run check
is "settings from outside reach neither the build nor the engine" clean "$CODES/goenv"
is "nor the runs" clean "$CODES/env"
is "go is told to read no settings file and to use no C" \
  test "$(grep -cxE 'GOENV=off|CGO_ENABLED=0' "$CODES/goenv")" = 4

tiny && mkdir -p "$tmp/cdpath/scripts" && status=0 &&
  { (cd "$repo" && CDPATH=$tmp/cdpath scripts/engine.sh check) >"$tmp/out" 2>&1 || status=$?; }
is "CDPATH does not lead it to another folder" ends 0 "ok      verdict runs"

fi
if part start; then
tiny && PROCESSORS=2 run check
is "a machine with too few processors is told at the start" \
  ends 2 "there are 2 processors here, and the run in pieces needs 4."
is "and starts nothing" test "$(grep -c . "$CALLS")" = 0
tiny && PROCESSOR="Apple M9" LOWPOWER=1 run check
is "the check runs on any processor" ends 0 "ok      verdict runs"
tiny && rm "${repo:?}/reference/tokens.json" && run check
is "no reference ends with 2, not 1" ends 2 "reading reference/tokens.json failed"
tiny && rm "${repo:?}/.cache/hf/hub/m/snapshots/c/model.safetensors" && run check
is "no model file: it says what to run" ends 2 "(0 model files with another one): run 'make reference'"
is "and starts nothing" test "$(engines)" = 0
tiny && echo x >>"$repo/.cache/hf/hub/m/blobs/it" && run check
is "a model with another sha256 is not taken" ends 2 "(1 model files with another one): run 'make reference'"
is "and starts nothing" test "$(engines)" = 0

fi
if part judged; then
tiny && : >"$CODES/token" && run check
is "one token changed in a run is not passed" ends 1 "second run: question 1: token 1 is 63"
tiny && : >"$CODES/again" && run check
is "the engine run twice in the same way is not passed" ends 1 "both runs had 1 threads at most, they must differ"
tiny && : >"$CODES/fail" && run check
is "an engine that fails in the second run ends with 2" ends 2 "the engine failed in the second run"
is "and nothing is judged" test ! -e "$repo/.cache/engine/pieces.json" -a "$(grep -c 'verdict runs' "$tmp/out")" = 0
tiny && : >"$CODES/go" && run check
is "a build that fails ends with 2" ends 2 "building cmd/engine failed"
tiny && : >"$CODES/crash" && run check
is "a judge that ends with another code gives 2" test "$status" = 2
fi
finish
