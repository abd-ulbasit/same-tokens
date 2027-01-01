#!/usr/bin/env bash
# Runs vllm-table.sh in copies of the repository, with played uv, curl, python, go and tool, three small files
# for the wheels and a made-up model: nothing is installed, no vLLM, no network.
# What would go wrong if it were wrong: another package or model could answer, a refused table could pass, a
# table could be made twice, a rehearsal could keep what it must not, or a server could be left running.
# Usage: vllm-table-test.sh [PART]. All parts without it: a plant needs only the part that catches it. Checks
# are passed to "is" by name, and variables are shared with engine-test-lib.sh.
# shellcheck disable=SC2329,SC2154,SC2034,SC2016
set -euo pipefail
# shellcheck source=/dev/null
. "$(dirname "$0")/engine-test-lib.sh"
export MACHINE="Linux x86_64"
unset DO_NOT_TRACK # the script has to set it
# How long a played program waits before it gives up, in seconds. It is long, so that a slow machine does not
# fail the test. A plant sets it short, and the test then stops at its first failure: a mistake that leaves a
# program running is seen when the program gives up, and every case would wait that long.
export GUARD=${GUARD:-120}

echo "a made-up model" >"$tmp/model"
printf '{\n  "commit": "%040d",\n  "sha256": "%s",\n}\n' 7 "$(shasum -a 256 "$tmp/model" | cut -d' ' -f1)" >"$tmp/tokens.json"
# The three wheels, as the played curl writes them, and the script with their sums in place of the real ones.
names=(vllm triton torch) pinned=''
for name in "${names[@]}"; do
  sum=$(echo "wheel $name" | shasum -a 256 | cut -d' ' -f1)
  pinned+="s/^${name}_sha256=.*/${name}_sha256=$sum/;"
done
sed "$pinned s#^shm=/dev/shm\$#shm=$tmp/shm#" "$here/scripts/vllm-table.sh" >"$tmp/vllm-table.sh"
chmod +x "$tmp/vllm-table.sh"
mkdir -p "$tmp/shm" "$tmp/stub"
STUB=$tmp/stub

# What a played program does when $CODES/hang-AT is there: it says that it waits, and gives up only after $GUARD
# seconds, so that a script that stops nothing fails and does not hang. On TERM it notes a lock given up early.
cat >"$tmp/held" <<'HELD'
held() {
  [[ -e $CODES/hang-$1 ]] || return 0
  : >"$CODES/untold" # TERM takes it away
  trap '[[ -e $REPO/.cache/engine.lock ]] || : >"$CODES/unlocked-early"; rm -f "${CODES:?}/untold"; exit 2' TERM
  [[ $(<"$CODES/hang-$1") != deaf ]] || trap '' TERM
  sleep "$GUARD" &
  echo "$$ $!" >"$CODES/pids"
  echo there >"$CODES/ready"
  wait
  : >"$CODES/ran-out"
}
HELD
# made NAME: a played program, from standard input.
made() {
  { printf '#!/usr/bin/env bash\n. %q\n' "$tmp/held" && cat; } >"$1"
  chmod +x "$1"
}
made "$tmp/bin/curl" <<'CURL'
echo "curl $*" >>"$CALLS"
file=$3 url=$4
held curl
[[ ! -e $CODES/curl ]] || { echo half >"$file"; exit 22; }
name=${url##*/} && name=${name%%-*}
echo "wheel $name" >"$file"
[[ ! -e $CODES/byte-$name ]] || printf 'x' >>"$file"
CURL
made "$tmp/bin/uv" <<'UV'
echo "uv $*" >>"$CALLS"
env | grep -E '^(UV|PIP|PYTHON)' | sort >>"$CODES/uvenv"
if [[ $1 == venv ]]; then
  held venv
  [[ ! -e $CODES/venv ]] || exit 1
  mkdir -p "${*: -1}/bin" && ln "$STUB/python" "${*: -1}/bin/python"
else
  held pip
  [[ ! -e $CODES/pip ]] || exit 1
  cp "${*: -1}" "$CODES/wheels.txt"
fi
UV
made "$STUB/python" <<'PYTHON'
if [[ $2 == *snapshot_download* ]]; then
  echo "python fetch $3 offline=${HF_HUB_OFFLINE-unset}" >>"$CALLS"
  held fetch
  [[ ! -e $CODES/fetch ]] || exit 1
  folder=$HF_HUB_CACHE/models--x/snapshots/c
  mkdir -p "$folder" && cp "$CODES/../model" "$folder/model.safetensors"
  [[ ! -e $CODES/byte-model ]] || printf 'x' >>"$folder/model.safetensors"
  echo "$folder"
else
  echo "python asked" >>"$CALLS"
  held asked
  [[ ! -e $CODES/asked ]] || exit 1
  echo "torch played capability"
fi
PYTHON
# The played tool. $CODES/WHAT holds the code it ends with, WHAT being float32, auto, or show-float32. Every
# thing it writes holds a number that a rehearsal must not keep.
made "$STUB/sametokens" <<'TOOL'
echo "sametokens $*" >>"$CALLS"
env | grep -E '^(VLLM|HF|HUGGING|UV|PIP|PYTHON|TORCH|OMP|MKL|ONEDNN|DNNL|ATEN|CUDA|GO|LD_|DO_NOT)[A-Z0-9_]*=' | sort >>"$CODES/env"
echo "core=$(ulimit -c) python=$(command -v python)" >>"$CODES/env"
verb=$1 out='' logs=''
if [[ $verb == show ]]; then out=$2; else
  for ((i = 1; i < $#; i++)); do
    j=$((i + 1))
    [[ ${!i} != -o ]] || out=${!j}
    [[ ${!i} != -logs ]] || logs=${!j}
    [[ ${!i} != -questions ]] || cp "${!j}" "$CODES/questions"
  done
fi
name=${out##*/} && name=${name%.json}
what=$name && [[ $verb != show ]] || what=show-$name
code=0 && [[ ! -e $CODES/$what ]] || code=$(<"$CODES/$what")
if [[ $verb == run ]]; then
  mkdir -p "$logs" && echo "a server's log" >"$logs/server-1.log"
  echo "PLANTED 4242" >"$logs/1-$name.json" # as the tool does when the results file cannot be written
fi
held "$what"
[[ $verb == show || -e $CODES/nofile-$what ]] || ((code == 2)) || echo "json of $name PLANTED 4242" >"$out"
[[ -e $CODES/notable-$what ]] || echo "table of $name by $verb PLANTED 4242"
exit "$code"
TOOL
made "$STUB/rowcodes" <<'CODES'
echo "rowcodes $*" >>"$CALLS"
held rowcodes
[[ ! -e $CODES/rowcodes ]] || exit 2
printf 'alone\tcounts\n'
CODES
mv "$tmp/bin/go" "$tmp/go-lib"
made "$tmp/bin/go" <<GO
held go
exec "$tmp/go-lib" "\$@"
GO
made "$tmp/bin/df" <<'DF'
free=5000000 && [[ ! -e $CODES/shm-free ]] || free=$(<"$CODES/shm-free")
printf 'Filesystem 1024-blocks Used Available Capacity Mounted\nshm 9000000 %s %s 1%% /dev/shm\n' 12 "$free"
DF
made "$tmp/bin/ldconfig" <<'LDCONFIG'
[[ -e $CODES/no-numa ]] || echo "  libnuma.so.1 (libc6,x86-64) => /lib/libnuma.so.1"
LDCONFIG
made "$tmp/bin/g++" <<'GXX'
echo "g++ (played) 13"
GXX
cat >"$tmp/bin/cp" <<'CP'
#!/usr/bin/env bash
to=${*: -1}
[[ ! -e $CODES/cp || $to != */$(<"$CODES/cp") ]] || { echo half >"$to"; exit 1; }
[[ ! -e $CODES/cp-signal || $to != */$(<"$CODES/cp-signal") ]] || kill -TERM "$PPID"
exec /bin/cp "$@"
CP
chmod +x "$tmp/bin/cp"
# $CODES/stop-at-rm: TERM to the script while it removes the old environment, when it runs no program in a group.
# $CODES/stop-taking-back: TERM to the whole group when a copy that failed is taken back, as a terminal sends it.
# $CODES/rm-fails holds the name of a file that cannot be removed then.
cat >"$tmp/bin/rm" <<'RM'
#!/usr/bin/env bash
if [[ -e $CODES/stop-at-rm && ${*: -1} == */venv ]]; then
  /bin/rm "$CODES/stop-at-rm"
  kill -TERM "$PPID"
fi
if [[ -e $CODES/stop-taking-back && $# == 2 && ${*: -1} == */float32.json ]]; then
  /bin/rm "$CODES/stop-taking-back"
  kill -TERM 0
fi
[[ ! -e $CODES/rm-fails || $# != 2 || ${*: -1} != */$(<"$CODES/rm-fails") ]] || exit 1
exec /bin/rm "$@"
RM
chmod +x "$tmp/bin/rm"

# tiny: a new copy of the repository.
tiny() {
  repo="$tmp/a repo"
  rm -rf "${repo:?}" "${CODES:?}" "${CALLS:?}" "${tmp:?}/t"
  mkdir -p "$repo/scripts" "$repo/reference" "$repo/questions" "$repo/.cache" "$CODES" "$tmp/t"
  : >"$CALLS"
  /bin/cp "$tmp/vllm-table.sh" "$repo/scripts/"
  /bin/cp "$tmp/tokens.json" "$repo/reference/tokens.json"
  /bin/cp "$here/questions/48.json" "$repo/questions/"
  /bin/cp "$here/scripts/vllm.lock" "$repo/scripts/"
  export REPO=$repo
  out=$repo/results/vllm evidence=$repo/docs/evidence/vllm
}
with() { echo "${2-}" >"$CODES/$1"; }
# lock_tests calls it without an argument.
run() {
  (($#)) || set -- float32
  status=0 && { TMPDIR=$tmp/t "$repo/scripts/vllm-table.sh" "$@" >"$tmp/out" 2>&1 || status=$?; }
}
count() { grep -c "^$1" "$CALLS" || true; }
unlocked() { test ! -e "$repo/.cache/engine.lock"; }
# nothing: no program was run that fetches, installs or builds, and nothing was made in the repository.
nothing() { [[ ! -s $CALLS && -z $(ls -A "$repo/.cache") && ! -e $repo/results && ! -e $repo/docs ]]; }
# counted NAME: both files of the table are there, with what show made. grep, and not $(<file): on bash 5 a file
# that is not there ends the whole test there, without a word of which check it was.
counted() {
  grep -q "^json of $1 " "$out/$1.json" && grep -q "^table of $1 by show " "$out/$1.txt" &&
    grep -q '^torch played' "$evidence/$1-asked.txt" && grep -q '^g++' "$evidence/$1-asked.txt" &&
    grep -q libnuma "$evidence/$1-asked.txt"
}
published() { [[ -e $out/float32.json || -e $out/float32.txt ]]; }
# clear_of_answers: nothing of what the played tool wrote is left anywhere. In bin is the played tool itself.
clear_of_answers() { ! grep -rqs --exclude-dir=bin 'PLANTED' "$repo" "$tmp/out" && [[ -z $(ls -A "$tmp/t") ]]; }
all_gone() {
  local pid
  for pid in $(<"$CODES/pids"); do ! kill -0 "$pid" 2>/dev/null || return 1; done
}

if part tables; then
# A Mac allows no core file from the start, and the check of that would then pass whatever the script does.
ulimit -S -c "$(ulimit -H -c)"
tiny && run float32
is "a table that counts ends with 0" ends 0 "float32 counts"
is "it is in results/vllm, with what torch and vLLM say beside it in the evidence" counted float32
is "no table is put on the screen" eval '! says PLANTED'
is "the lock is gone" unlocked
model=$repo/.cache/hf/hub/models--x/snapshots/c
w=.cache/vllm-table/wheels
is "the command is the design's" diff \
  <(grep '^sametokens run' "$CALLS" | sed 's# -o [^ ]* -logs [^ ]*##; s#+cpu-[^ ]*\.whl#.whl#g') \
  <(echo "sametokens run -server vllm -questions questions/48.json -cuts 32,64,96 -memory 128 -low-memory 29 -start-limit 1h\
 -also $w/vllm-0.36.0.whl -also $w/triton-3.8.0.whl -also $w/torch-2.14.0.whl -also $model/model.safetensors\
 -- python -m vllm.entrypoints.cli.main serve $model --host 127.0.0.1 --port {port} --served-model-name m --dtype float32\
 --seed 0 --no-enable-prefix-caching --enable-logging-iteration-details --max-num-batched-tokens 2048\
 --no-async-scheduling --block-size 32 --max-model-len 256 --num-gpu-blocks-override {memory}")
is "the table comes from show" test "$(count 'sametokens show')" = 1
is "every package is installed with its sha256, nothing else and nothing built here" \
  grep -q '^uv pip install .*--require-hashes --no-deps --only-binary :all: --index-url https://pypi.org/simple -r scripts/vllm.lock -r ' "$CALLS"
is "into an environment of the pinned Python" \
  grep -q '^uv venv -q --python 3.12.12 --python-preference only-managed .cache/vllm-table/venv$' "$CALLS"
is "the wheels are named with their sha256, and a space in the folder does not end the name" eval \
  '[[ $(grep -c "^[a-z]* @ file://.*a%20repo.*\.whl --hash=sha256:[0-9a-f]\{64\}$" "$CODES/wheels.txt") == 3 ]]'
is "the model is fetched at the commit of the reference, while still online" \
  grep -q "^python fetch $(printf '%040d' 7) offline=unset" "$CALLS"
is "the server gets the python of the environment, and no core file" \
  grep -q '^core=0 python=.*/.cache/vllm-table/venv/bin/python$' "$CODES/env"
for setting in HF_HUB_OFFLINE=1 VLLM_NO_USAGE_STATS=1 VLLM_HOST_IP=127.0.0.1 VLLM_CPU_KVCACHE_SPACE=1 DO_NOT_TRACK=1 \
  HF_HUB_DISABLE_TELEMETRY=1; do
  is "the server gets $setting" grep -qx "$setting" "$CODES/env"
done
is "the space of the RAM disk before and after is kept" eval \
  'grep -q "^before: 0 entries, 12 KiB used, 5000000 KiB free$" "$repo"/.cache/vllm-table/*/shm.txt && grep -q "^after: " "$repo"/.cache/vllm-table/*/shm.txt'
tiny && run auto
is "the other format counts too" counted auto
is "and is asked for by its name" grep -q ' --dtype auto ' "$CALLS"
is "with an hour for a start" grep -q '^sametokens run .* -start-limit 1h .* --dtype auto ' "$CALLS"
tiny && VLLM_X=1 HF_TOKEN=x PYTHONPATH=x TORCH_X=1 OMP_NUM_THREADS=1 MKL_X=1 ONEDNN_X=1 DNNL_X=1 ATEN_X=1 CUDA_X=1 \
  UV_INDEX_URL=x PIP_INDEX_URL=x LD_LIBRARY_PATH=/x GOFLAGS=-race CGO_ENABLED=1 run float32
is "settings from outside reach neither the server nor the install nor the build" eval \
  '! grep -qE "(_X=|TOKEN|PYTHONPATH|OMP_|INDEX_URL|LD_LIB|GOFLAGS)" "$CODES/env" "$CODES/uvenv" "$CODES/goenv"'
is "go reads no settings file and uses no C" test "$(grep -cxE 'GOENV=off|CGO_ENABLED=0' "$CODES/goenv")" = 2
fi

if part refused; then
tiny && with float32 1 && with show-float32 1 && run float32
is "a refused table ends with 1" test "$status" = 1
is "it is not in results/" eval '! published'
is "it is in the evidence, with its reason" eval \
  'grep -q "by show" "$evidence/float32-refused-1.txt" && [[ -s $evidence/float32-refused-1.json && -s $evidence/float32-refused-1-asked.txt ]]'
is "and that is said" says "float32 is refused. It is in docs/evidence/vllm/float32-refused-1.json"
echo first >"$evidence/float32-refused-1.txt" && run float32
is "a second refused table stands beside the first" test -s "$evidence/float32-refused-2.json"
is "and the first is not written over" grep -qx first "$evidence/float32-refused-1.txt"
is "that one was refused before is said" says "was refused. Only a named fault"
rm "${CODES:?}/float32" "${CODES:?}/show-float32" && run float32
is "a later one that counts goes to results/" counted float32
is "and the refused one stays" grep -qx first "$evidence/float32-refused-1.txt"
tiny && with show-float32 1 && run float32
is "a table that show refuses is not published" eval 'test "$status" = 1 && ! published'
tiny && with float32 1 && run float32
is "nor one that run refused" eval 'test "$status" = 1 && ! published'
fi

if part there; then
tiny && mkdir -p "$out" && echo old >"$out/float32.json" && echo old >"$out/float32.txt" && run float32
is "a table that is there is not made again" ends 0 "is not made again"
is "nothing is fetched or run" test ! -s "$CALLS"
is "it is as it was, and the lock is gone" eval 'grep -qx old "$out/float32.json" && unlocked'
run auto
is "the other format is still made" counted auto
tiny && mkdir -p "$out" && echo old >"$out/float32.json" && run float32
is "half a table stops it" ends 2 "holds only one of float32.json and float32.txt"
tiny && mkdir -p "$out" && echo old >"$out/float32.txt" && run float32
is "and so does the other half" ends 2 "holds only one of float32.json and float32.txt"
is "with nothing run" test ! -s "$CALLS"
tiny && mkdir -p "$out" && echo old >"$out/float32.json" && echo old >"$out/float32.txt" && run rehearsal
is "a rehearsal does not mind" test "$status" = 0
fi

if part start; then
# An unset variable ends a script with 0 in the bash of macOS. "exit 0" stands for it: every bash knows that.
tiny
sed 's/^trap leave EXIT$/&; exit 0/' "$tmp/vllm-table.sh" >"$repo/scripts/vllm-table.sh"
run
is "a script that stops half way is no pass" test "$status" = 2
for args in "" "both" "float32 auto"; do
  # shellcheck disable=SC2086
  tiny && status=0 && { "$repo/scripts/vllm-table.sh" $args >"$tmp/out" 2>&1 || status=$?; }
  is "'$args' is not understood" ends 2 "usage: vllm-table.sh"
done
for machine in "Darwin arm64" "Linux aarch64" "Darwin x86_64"; do
  tiny && MACHINE=$machine run float32
  is "on $machine it says what it needs" ends 2 "needs Linux on amd64, and this is $machine. Nothing was made."
  is "and makes nothing" nothing
done
tiny && with no-numa && run float32
is "without libnuma it does not start" ends 2 "install libnuma1"
is "and makes nothing" nothing
tiny && with shm-free 0 && run float32
is "with a full /dev/shm it does not start" ends 2 "is full: 0 KiB are free"
is "and makes nothing" nothing
tiny && with shm-free nothing && run float32
is "nor when its free space cannot be read" ends 2 "reading the free space"
fi

if part install; then
for name in "${names[@]}"; do
  tiny && with "byte-$name" && run float32
  is "a $name wheel with one changed byte stops it" ends 2 ", pinned is "
  is "before anything is installed" test "$(count uv)" = 0
  is "and the file stays to be looked at" test -n "$(ls "$repo"/.cache/vllm-table/wheels/"$name"-*.whl)"
done
tiny && run float32 && rm "${out:?}/float32.json" "${out:?}/float32.txt" && : >"$CALLS" && run float32
is "a wheel that is there is not fetched again" test "$(count curl)" = 0
file=$(echo "$repo"/.cache/vllm-table/wheels/vllm-*) && printf x >>"$file" && rm "${out:?}/float32.json" "${out:?}/float32.txt" && run float32
is "and is looked at again each time" ends 2 ", pinned is "
tiny && with byte-model && run float32
is "a model with another sha256 stops it" ends 2 "the model has the sha256"
is "with no table made" test "$(count sametokens)" = 0
for what in "curl|fetching https://" "venv|making .cache/vllm-table/venv failed" "pip|installing with the hashes" \
  "fetch|fetching the model failed" "asked|asking torch and vLLM" "go|building cmd/sametokens failed"; do
  tiny && with "${what%%|*}" && run float32
  is "a failure of ${what%%|*} ends with 2" ends 2 "${what#*|}"
  is "with no table made, and no lock left" eval 'test "$(count sametokens)" = 0 && unlocked'
done
tiny && with curl && run float32 && rm "${CODES:?}/curl" && run float32
is "half a wheel of a fetch that failed does not count the next time" test "$status" = 0
fi

if part rehearsal; then
tiny && with float32 0 && run rehearsal
is "a rehearsal ends with 0 when every row counts" ends 0 "== done"
is "it says the codes, the sizes and the times" eval \
  'says "alone	counts" && says "before: 0 entries" && says "seconds: "'
is "of both formats" eval '[[ -s $(echo "$repo"/.cache/vllm-table/*/float32-codes.txt) && -s $(echo "$repo"/.cache/vllm-table/*/auto-codes.txt) ]]'
is "each measured as itself" eval \
  '[[ $(grep -c "^sametokens run .* --dtype float32 " "$CALLS") == 1 && $(grep -c "^sametokens run .* --dtype auto " "$CALLS") == 1 ]]'
is "each with an hour for a start" test "$(grep -c '^sametokens run .* -start-limit 1h ' "$CALLS")" = 2
is "with the RAM disk after each as well as before" eval \
  'grep -q "^after: " "$repo"/.cache/vllm-table/*/float32-shm.txt && grep -q "^after: " "$repo"/.cache/vllm-table/*/auto-shm.txt'
is "and nothing that the tool wrote is left or shown" clear_of_answers
is "no table and no evidence is made" test ! -e "$repo/results" -a ! -e "$repo/docs"
is "nor is one asked for from show" test "$(count 'sametokens show')" = 0
is "it asks the last eight questions of 48.json, counted from 1" diff \
  <(grep '"number"' "$CODES/questions" | sed 's/.*"text": //; s/},\{0,1\}$//') \
  <(grep '"number"' "$here/questions/48.json" | tail -n 8 | sed 's/.*"text": //; s/},\{0,1\}$//')
is "which count from 1" test "$(grep -o '"number": [0-9]*' "$CODES/questions" | tr -dc '1-8' )" = 12345678
tiny && with float32 1 && run rehearsal
is "a refused row ends with 1" test "$status" = 1
is "after both formats" test "$(count 'sametokens run')" = 2
is "and leaves nothing of the answers" clear_of_answers
for code in 2 3; do
  tiny && with float32 "$code" && run rehearsal
  is "a tool that ends with $code stops the rehearsal" ends 2 "float32: the tool ended with $code"
  is "keeps the servers' logs, which say why" test -s "$(echo "$repo"/.cache/vllm-table/*/float32-logs/server-1.log)"
  is "and nothing else that it wrote" clear_of_answers
done
tiny && with nofile-float32 && run rehearsal
is "a tool that leaves no file has not run" ends 2 "float32: the tool ended with 0"
tiny && with rowcodes && run rehearsal
is "codes that cannot be read end it with 2" ends 2 "reading the codes failed"
is "and nothing of the answers is left" clear_of_answers
fi

if part broken; then
for code in 2 3 137; do
  tiny && with float32 "$code" && run float32
  is "a tool that ends with $code ends it with 2" ends 2 "float32: the tool ended with $code"
  is "with nothing published" eval '! published && [[ ! -e $evidence ]]'
done
tiny && with nofile-float32 && run float32
is "a tool that says 0 and writes no file has not run" ends 2 "and left no"
tiny && with show-float32 2 && run float32
is "a show that cannot run ends it with 2" ends 2 "show ended with 2"
tiny && with notable-show-float32 && run float32
is "nor is a show that prints nothing taken" ends 2 "show ended with 0"
is "and nothing is published" eval '! published'
tiny && with cp float32.txt && run float32
is "a full disk at the second file ends with 2" ends 2 "copying to results/vllm failed"
is "and leaves neither half" eval '! published && [[ ! -e $evidence/float32-asked.txt ]]'
is "while the files stay in the folder of the call" test -s "$(echo "$repo"/.cache/vllm-table/*/float32.json)"
tiny && with cp float32-asked.txt && run float32
is "a full disk at the third file ends with 2" ends 2 "copying to results/vllm failed"
is "and none of the three is left" eval '! published && [[ ! -e $evidence/float32-asked.txt ]]'
# In a group of its own, so that a signal to the group stays in it.
tiny && with cp float32.txt && with stop-taking-back
set -m
"$repo/scripts/vllm-table.sh" float32 >"$tmp/out" 2>&1 &
script=$!
set +m
status=0 && { wait "$script" || status=$?; }
is "a second stop while a failed copy is taken back ends with 2" ends 2 "copying to results/vllm failed"
is "and it is all taken back" eval '! published && [[ ! -e $evidence/float32-asked.txt ]]'
tiny && with cp float32.txt && with rm-fails float32.json && run float32
is "a file that cannot be taken back is named" ends 2 "Could not remove, do it by hand: results/vllm/float32.json"
is "and the others are taken back" eval '[[ ! -e $out/float32.txt && ! -e $evidence/float32-asked.txt ]]'
tiny && with cp-signal float32.json && run float32
is "a signal while the files are copied ends with 2" test "$status" = 2
is "after all of them are there" counted float32
# Started with bash and not through "env": the env of Ubuntu 26.04 puts /dev/null in place of a closed output.
tiny && status=0 && { bash "$repo/scripts/vllm-table.sh" float32 >&- 2>"$tmp/out" || status=$?; }
is "with standard output closed it ends with 2" ends 2 "writing to standard output failed"
is "starts no tool and gives up the lock" eval 'test "$(count sametokens)" = 0 && unlocked'
# A pipe whose reader has left: a fifo whose reading end is closed. perl turns the signal of it on.
# shellcheck disable=SC2094 # one fifo, opened twice on purpose
tiny && mkfifo "$CODES/pipe" && exec 7<>"$CODES/pipe" 6>"$CODES/pipe" 7>&-
status=0 && { perl -e '$SIG{PIPE} = "DEFAULT"; exec @ARGV or exit 3' "$repo/scripts/vllm-table.sh" float32 >&6 2>"$tmp/out" || status=$?; }
exec 6>&-
is "into a pipe whose reader has left it ends with 2" ends 2 "writing to standard output failed"
is "and gives up the lock" unlocked
fi

if part lock; then
# lock_tests asks that a turned away call runs nothing, so its "run" must be one that would.
lock_tests vllm-table.sh
# A stop at the moment the lock file is made: the played ":" is what makes it, and sends TERM, to the script
# alone and to its whole group as a terminal does.
for to in '"$$"' '-- "-$$"'; do
  tiny && echo ":() { kill -TERM $to; }" >"$CODES/bash-env"
  set -m
  BASH_ENV=$CODES/bash-env "$repo/scripts/vllm-table.sh" float32 >"$tmp/out" 2>&1 &
  script=$!
  set +m
  status=0 && { wait "$script" || status=$?; }
  is "stopped as the lock is made (kill $to): it ends with 2" test "$status" = 2
  is "and no lock stays" unlocked
  is "and nothing is run" test ! -s "$CALLS"
done
fi

if part make; then
# make second-server, with a played script in the place of the real one. make turns every other code than 0
# into its own 2, so what the script ended with is read from what make says.
second() {
  tiny && /bin/cp "$here/Makefile" "$repo/" && made "$repo/scripts/vllm-table.sh" <<'PLAYED'
echo "$1" >>"$CALLS"
exit "$(cat "$CODES/$1" 2>/dev/null || echo 0)"
PLAYED
  with float32 "$1" && with auto "$2"
  status=0 && { make -C "$repo" second-server >"$tmp/out" 2>&1 || status=$?; }
}
asked() { [[ $(tr '\n' ' ' <"$CALLS") == "$1 " ]]; }
second 0 0
is "make second-server makes both tables" eval 'test "$status" = 0 && asked "float32 auto"'
second 1 0
is "the second is asked for when the first is refused, and make does not say 0" eval \
  'asked "float32 auto" && says "Error 1"'
second 0 1
is "a refused second table is not passed over" says "Error 1"
second 1 2
is "nor a second that cannot run" says "Error 2"
second 2 0
is "after a first that cannot run the second is not asked for" eval 'asked float32 && says "Error 2"'
fi

if part signals; then
# held AT WHAT: starts the script and returns when the played program AT waits, so that the signal is surely
# there. Nothing here depends on which process is faster.
start_held() {
  mkfifo "$CODES/ready" && exec 9<>"$CODES/ready"
  set -m
  # A test that is started with HUP ignored, as under nohup, would hand that on, and bash cannot undo it.
  TMPDIR=$tmp/t perl -e '$SIG{HUP} = "DEFAULT"; exec @ARGV or exit 3' "$repo/scripts/vllm-table.sh" "$2" >"$tmp/out" 2>&1 &
  script=$!
  set +m
  is "$1 is reached" read -r -t "$GUARD" -u 9
}
# The trap that holds signals back while the lock is made must be gone by now: with it a stop that comes between
# two programs is only noted, and the run goes on.
tiny && with stop-at-rm && run float32
is "a stop between two programs ends it with 2" test "$status" = 2
is "and starts no tool, and leaves no lock" eval '[[ $(count sametokens) == 0 ]] && unlocked'
# The cases that a mistake can make wait come first: with a short GUARD the loop ends at the first failure.
for stopped in "TERM deaf float32 float32" "HUP ends float32 float32" "INT ends float32 float32" \
  "TERM ends float32 float32" "-INT ends float32 float32" "TERM ends curl float32" "TERM ends venv float32" \
  "TERM ends pip float32" "TERM ends fetch float32" "TERM ends go float32" "TERM ends asked float32" \
  "TERM ends show-float32 float32" "TERM ends float32 rehearsal" "-INT ends auto rehearsal" \
  "TERM ends rowcodes rehearsal"; do
  read -r signal kind at what <<<"$stopped"
  tiny && with "hang-$at" "$kind"
  start_held "$at" "$what"
  # -INT goes to the whole group, as Ctrl-C from a terminal does.
  if [[ $signal == -* ]]; then kill "$signal" -- "-$script"; else kill -"$signal" "$script"; fi
  status=0 && { wait "$script" || status=$?; }
  is "stopped with $signal at $at of $what, a program that $kind: it ends with 2" test "$status" = 2
  is "and nothing goes on running" all_gone
  [[ $kind == deaf ]] || is "and was told with TERM, which makes the tool stop its servers" test ! -e "$CODES/untold"
  is "without waiting for the program to end by itself" test ! -e "$CODES/ran-out"
  is "and no lock stays" unlocked
  is "and the lock was held until each program was told to stop" test ! -e "$CODES/unlocked-early"
  is "and no table is in results/ or the evidence" test ! -e "$out" -a ! -e "$evidence"
  [[ $what != rehearsal ]] || is "and nothing of the answers is left" clear_of_answers
  exec 9>&-
  [[ $GUARD == 120 || $failed == 0 ]] || break
done
fi
finish
