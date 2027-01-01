#!/usr/bin/env bash
# The second server of milestone 5: vLLM's two tables, and the rehearsal before them. The command is that of
# docs/milestones/5-interfaces.md, which "gate vllm" asks for.
# Usage: vllm-table.sh float32|auto    one table, about two hours
#        vllm-table.sh rehearsal       both formats with eight questions; keeps codes, sizes, times and why a
#                                      run stopped. No answers, and no number of changed answers.
# It needs Linux on amd64 with /dev/shm, uv, curl, go, g++ and libnuma1.
#
# Why: the tables are long to make and public, so they are made the same way everywhere, by one script.
# What would go wrong if it were wrong: a package or a model other than the pinned one could answer, a refused
# table could pass for a result, a table could be made again until somebody likes it, a rehearsal could give
# away what the tables will say, or a server could be left running.
#
# A table in which every row counts goes to results/vllm. One with a refused row goes to docs/evidence/vllm and
# stays there under a number of its own. A table that is in results/vllm is never made again. The tables go to
# files and not to the screen.
#
# Exit code 0: it counts. 1: something is refused, and all was made. 2: could not run, or stopped.
set -euo pipefail
# With CDPATH set, cd could go to another folder of the same name.
CDPATH='' cd "$(dirname "${BASH_SOURCE[0]}")/.."
root=$PWD

stop() {
  echo "vllm-table: $*" >&2 || true # the code matters more than the words
  exit 2
}
# Standard output that cannot be written to means nothing was told: that is 2, not the 1 of a failed echo.
say() { echo "$@" || stop "writing to standard output failed"; }

[[ $# == 1 && ($1 == float32 || $1 == auto || $1 == rehearsal) ]] || stop "usage: vllm-table.sh float32|auto|rehearsal"
what=$1

# What is pinned. "gate vllm" holds the files against the same.
python_version=3.12.12
memory=128 low_memory=29 cuts=32,64,96
vllm_wheel=vllm-0.36.0+cpu-cp311-abi3-manylinux_2_39_x86_64.whl
vllm_url=https://github.com/vllm-project/vllm/releases/download/v0.36.0/${vllm_wheel//+/%2B}
vllm_sha256=e1e801079127b367afb9404728bc55ad78134ad55d0e1b0c463f64e72e08f083
triton_wheel=triton-3.8.0+cpu-cp312-abi3-manylinux_2_27_x86_64.manylinux_2_28_x86_64.whl
triton_url=https://github.com/triton-lang/triton-cpu/releases/download/v3.8.0/$triton_wheel
triton_sha256=693f657501e6d791e889d5fd880d3b84a9bf4d8f3087dbb685534bb8533361fa
torch_wheel=torch-2.14.0+cpu-cp312-cp312-manylinux_2_28_x86_64.whl
torch_url=https://download.pytorch.org/whl/cpu/${torch_wheel//+/%2B}
torch_sha256=a09987c95ec4cffdb6df798d3d641558110a334cfccce22f2f046d83142bc260

# Before anything is made.
machine=$(uname -sm) || stop "asking uname what kind of machine this is failed"
[[ $machine == "Linux x86_64" ]] || stop "the second server needs Linux on amd64, and this is $machine. Nothing was made."
for tool in uv curl go g++ ldconfig; do
  command -v "$tool" >/dev/null || stop "$tool is not on the PATH. Nothing was made."
done
libraries=$(ldconfig -p) || stop "asking ldconfig for the libraries failed"
[[ $libraries == *libnuma.so.1* ]] || stop "libnuma.so.1 is not there: install libnuma1. Nothing was made."
# vLLM's processes talk through it, and do not start on a full one.
shm=/dev/shm
shm_free() { df -Pk "$shm" | awk 'NR == 2 { print $4 }'; }
free=$(shm_free) && [[ $free =~ ^[0-9]+$ ]] || stop "reading the free space of $shm failed"
((free >= 1024)) || stop "$shm is full: $free KiB are free. Nothing was made."

# Settings from outside could change what is installed, built or served, where no sha256 would show it.
for name in $(compgen -e); do
  case $name in
    VLLM_* | HF_* | HUGGING* | UV_* | PIP_* | PYTHON* | TORCH* | OMP_* | MKL_* | ONEDNN_* | DNNL_* | ATEN_* | CUDA_*) unset "$name" ;;
  esac
done
unset LD_PRELOAD LD_LIBRARY_PATH GOMAXPROCS GOGC GOMEMLIMIT GODEBUG GOFLAGS GOOS GOARCH GOAMD64 GOEXPERIMENT
export GOENV=off CGO_ENABLED=0

# As in engine-tables.sh: the program in front runs in a group of its own, so that one signal reaches all it
# started. TERM makes the tool stop its servers.
group='' locked='' secret=''
child() {
  local status=0
  set -m
  "$@" </dev/null &
  group=$!
  set +m
  wait "$group" || status=$?
  group=''
  return "$status"
}
# shellcheck disable=SC2329 # the trap calls it
leave() {
  local status=$? left i
  [[ $status != 0 || ${ended-} ]] || status=2 # stopped half way
  trap '' INT TERM HUP PIPE # a second Ctrl-C must not end this before the servers and the lock are gone
  # jobs -p: a signal can come when a program is running and its number is not kept yet.
  for left in $group $(jobs -p); do
    for ((i = 0; i < 50; i++)); do
      kill -TERM -- "-$left" 2>/dev/null || break
      sleep 0.1
    done
    kill -KILL -- "-$left" 2>/dev/null || true
    wait "$left" 2>/dev/null || true
  done
  # A rehearsal's answers must not outlive it.
  [[ -z $secret ]] || rm -rf "${secret:?}"
  [[ -z $locked ]] || rm -f "${locked:?}"
  exit "$status"
}
trap leave EXIT
trap 'exit 2' INT TERM HUP
trap '' PIPE # a reader that leaves must not end this before the servers are gone: the write fails, and says 2

lock=.cache/engine.lock
mkdir -p .cache || stop "making .cache failed"
# A file made with set -C: only one process can make it (see together.sh, where this is from). Signals are held
# until it is known whose the file is: one between the two would leave it behind.
halted=''
trap 'halted=1' INT TERM HUP
if ! why=$({ trap '' INT TERM HUP && set -C && : >"$lock"; } 2>&1); then
  [[ -e $lock ]] || stop "making $lock failed: $why"
  stop "$lock is there: one of 'make engine', 'make engine-speed', 'make engine-tables', \
'make engine-price', 'make together', 'make kills' and 'make second-server' is running. If none is, remove it: rm -r $lock"
fi
locked=$lock
trap 'exit 2' INT TERM HUP
[[ -z $halted ]] || stop "stopped by a signal."

# A table that is there is the result. It is not made again, not for other numbers and not for another machine.
if [[ $what != rehearsal ]]; then
  if [[ -e results/vllm/$what.json && -e results/vllm/$what.txt ]]; then
    say "vllm-table: results/vllm/$what.json and .txt are there. A table that counts is not made again."
    ended=1
    exit 0
  fi
  [[ ! -e results/vllm/$what.json && ! -e results/vllm/$what.txt ]] ||
    stop "results/vllm holds only one of $what.json and $what.txt. Look why. Nothing was made."
  for name in "docs/evidence/vllm/$what"-refused-*.txt; do
    [[ ! -e $name ]] || say "vllm-table: note: $name was refused. Only a named fault that was mended is a reason to make it again."
  done
fi

work=.cache/vllm-table
venv=$work/venv
wheels=$work/wheels
mkdir -p "$work" "$wheels" || stop "making $work failed"
export UV_CACHE_DIR=$root/.cache/uv UV_PYTHON_INSTALL_DIR=$root/.cache/python UV_NO_CONFIG=1

# wheel FILE URL SHA256: a file that is there is not fetched again, and never with another sha256.
wheel() {
  local file=$wheels/$1 got
  if [[ ! -e $file ]]; then
    child curl -sSfL -o "$file.part" "$2" || stop "fetching $2 failed"
    mv "$file.part" "$file" || stop "renaming $file.part failed"
  fi
  got=$(shasum -a 256 "$file" | cut -d' ' -f1) || stop "reading $file failed"
  [[ $got == "$3" ]] || stop "$file has the sha256 $got, pinned is $3. Look why, then remove it."
}
wheel "$vllm_wheel" "$vllm_url" "$vllm_sha256"
wheel "$triton_wheel" "$triton_url" "$triton_sha256"
wheel "$torch_wheel" "$torch_url" "$torch_sha256"

# A new venv each time, so that nothing of an earlier install is in it.
rm -rf "${venv:?}" || stop "removing $venv failed"
child uv venv -q --python "$python_version" --python-preference only-managed "$venv" || stop "making $venv failed"
# The three wheels by file, with the sha256 that was just checked. A space would end the URL.
here=${root// /%20}/$wheels
printf '%s @ file://%s/%s --hash=sha256:%s\n' \
  vllm "$here" "$vllm_wheel" "$vllm_sha256" triton "$here" "$triton_wheel" "$triton_sha256" \
  torch "$here" "$torch_wheel" "$torch_sha256" >"$work/wheels.txt" || stop "writing $work/wheels.txt failed"
# Nothing that is not listed with its sha256, and nothing built here: a build fetches packages of its own.
child uv pip install -q -p "$venv/bin/python" --require-hashes --no-deps --only-binary :all: \
  --index-url https://pypi.org/simple -r scripts/vllm.lock -r "$work/wheels.txt" ||
  stop "installing with the hashes of scripts/vllm.lock failed"

# The model, at the commit and with the sha256 of the reference.
want=$(sed -n 's/^ *"sha256": "\([0-9a-f]\{64\}\)",$/\1/p' reference/tokens.json) && [[ -n $want ]] ||
  stop "reading the sha256 of the model in reference/tokens.json failed"
commit=$(sed -n 's/^ *"commit": "\([0-9a-f]\{40\}\)",$/\1/p' reference/tokens.json) && [[ -n $commit ]] ||
  stop "reading the commit of the model in reference/tokens.json failed"
export HF_HUB_CACHE=$root/.cache/hf/hub HF_HUB_DISABLE_TELEMETRY=1 DO_NOT_TRACK=1
child "$venv/bin/python" -c 'import sys; from huggingface_hub import snapshot_download
print(snapshot_download("HuggingFaceTB/SmolLM2-135M", revision=sys.argv[1],
    allow_patterns=["*.json", "merges.txt", "model.safetensors"]))' "$commit" >"$work/model-folder" ||
  stop "fetching the model failed"
model=$(tail -n 1 "$work/model-folder") && [[ -f $model/model.safetensors ]] || stop "there is no model in '$model'"
got=$(shasum -a 256 "$model/model.safetensors" | cut -d' ' -f1) || stop "reading the model failed"
[[ $got == "$want" ]] || stop "the model has the sha256 $got, pinned is $want"

rm -rf "${work:?}/bin" || stop "removing the old programs in $work/bin failed"
mkdir -p "$work/bin" || stop "making $work/bin failed"
commands=(sametokens)
[[ $what != rehearsal ]] || commands+=(rowcodes)
for command in "${commands[@]}"; do
  child go build -trimpath -buildvcs=false -o "$work/bin/$command" "./cmd/$command" || stop "building cmd/$command failed"
done
# A folder of its own for each call: what is refused stays, whatever is run later.
records=$(mktemp -d "$work/$what-XXXXXX") || stop "making a folder for the records failed"
say "vllm-table: what is kept of this call is in $records"

# What the machine and the two libraries say of themselves. No log of vLLM has it.
{
  g++ --version | head -n 1
  ldconfig -p | grep libnuma.so.1
} >"$records/asked.txt" || stop "asking for the versions of g++ and libnuma failed"
child "$venv/bin/python" -c 'import torch
from vllm.v1.attention.backends.cpu_attn import _get_attn_isa
c = torch.cpu
print("torch", torch.__version__, "capability", torch.backends.cpu.get_cpu_capability(), "avx512",
      c._is_avx512_supported(), "avx512_bf16", c._is_avx512_bf16_supported(), "amx", c._is_amx_tile_supported())
for d in (torch.float32, torch.bfloat16):
    print("attention kernels for", d, "block 32, head 64:", _get_attn_isa(d, 32, 64))' >>"$records/asked.txt" ||
  stop "asking torch and vLLM what the processor can do failed"

# Nothing leaves the machine, the cache takes 1 GiB, and a crash leaves no file of gigabytes.
export HF_HUB_OFFLINE=1 VLLM_NO_USAGE_STATS=1 VLLM_HOST_IP=127.0.0.1 VLLM_CPU_KVCACHE_SPACE=1
ulimit -c 0 || stop "switching core files off failed"
export PATH=$root/$venv/bin:$PATH # the command says "python", as the design does

# shm_say FILE WHEN: how many entries there are, and the space used and free.
shm_say() {
  local entries used
  entries=$(find "$shm" -mindepth 1 | wc -l) || stop "reading $shm failed"
  used=$(df -Pk "$shm" | awk 'NR == 2 { print $3 }') || stop "reading $shm failed"
  free=$(shm_free) || stop "reading $shm failed"
  echo "$2: $((entries)) entries, $used KiB used, $free KiB free" >>"$1" || stop "writing $1 failed"
}

# measure DTYPE QUESTIONS OUT LOGS TABLE: one run of the tool. It returns 0 or 1.
# Every start gets an hour, and the first can need it: vLLM then compiles small programs and keeps them for the later
# ones. On an AMD EPYC 7763 one of them takes half an hour in bfloat16. Stopped before its end, it begins again.
measure() {
  local status=0
  child "$work/bin/sametokens" run -server vllm -questions "$2" -cuts "$cuts" -memory "$memory" \
    -low-memory "$low_memory" -start-limit 1h -also "$wheels/$vllm_wheel" -also "$wheels/$triton_wheel" -also "$wheels/$torch_wheel" \
    -also "$model/model.safetensors" -o "$3" -logs "$4" -- \
    python -m vllm.entrypoints.cli.main serve "$model" --host 127.0.0.1 --port '{port}' --served-model-name m \
    --dtype "$1" --seed 0 --no-enable-prefix-caching --enable-logging-iteration-details --max-num-batched-tokens 2048 \
    --no-async-scheduling --block-size 32 --max-model-len 256 --num-gpu-blocks-override '{memory}' >"$5" || status=$?
  return "$status"
}

refused=0
if [[ $what == rehearsal ]]; then
  # The last eight questions of 48.json, which are long enough to push each other out.
  questions=$records/questions-8.json
  {
    sed -n '1,/"questions"/p' questions/48.json
    grep '{"number":' questions/48.json | tail -n 8 |
      awk '{ sub(/"number": [0-9]+/, "\"number\": " NR); sub(/},?[ ]*$/, NR < 8 ? "}," : "}"); print }'
    printf '  ]\n}\n'
  } >"$questions" || stop "writing $questions failed"
  [[ $(grep -c '{"number":' "$questions") == 8 ]] || stop "questions/48.json did not give eight questions"
  for dtype in float32 auto; do
    # Outside the repository and outside what is uploaded.
    secret=$(mktemp -d "${TMPDIR:-/tmp}/vllm-rehearsal.XXXXXX") || stop "making a temporary folder failed"
    mkdir "$secret/logs" || stop "making $secret/logs failed"
    shm_say "$records/$dtype-shm.txt" before
    started=$SECONDS status=0
    say "== rehearsal, $dtype, $(date +%H:%M:%S)"
    measure "$dtype" "$questions" "$secret/$dtype.json" "$secret/logs" "$secret/table.txt" || status=$?
    shm_say "$records/$dtype-shm.txt" after
    echo "seconds: $((SECONDS - started))" >"$records/$dtype-times.txt" || stop "writing the time failed"
    if ((status > 1)) || [[ ! -s $secret/$dtype.json ]]; then
      # No table was made, so the servers' logs hold no comparison, and they say why.
      mkdir "$records/$dtype-logs" && find "$secret/logs" -name 'server-*.log' -exec cp {} "$records/$dtype-logs/" \; || true
      stop "$dtype: the tool ended with $status. Stopped here."
    fi
    child "$work/bin/rowcodes" "$secret/$dtype.json" >"$records/$dtype-codes.txt" || stop "$dtype: reading the codes failed"
    rm -rf "${secret:?}" || stop "removing $secret failed"
    secret=''
    ((status == 0)) || refused=1
    cat "$records/$dtype-codes.txt" "$records/$dtype-shm.txt" "$records/$dtype-times.txt" ||
      stop "writing to standard output failed"
  done
else
  shm_say "$records/shm.txt" before
  ran=0 shown=0
  say "== $what, $(date +%H:%M:%S)"
  measure "$what" questions/48.json "$records/$what.json" "$records/logs" "$records/$what.run.txt" || ran=$?
  shm_say "$records/shm.txt" after
  ((ran <= 1)) || stop "$what: the tool ended with $ran. Stopped here."
  [[ -s $records/$what.json ]] || stop "$what: the tool ended with $ran and left no $records/$what.json"
  child "$work/bin/sametokens" show "$records/$what.json" >"$records/$what.txt" || shown=$?
  ((shown <= 1)) && [[ -s $records/$what.txt ]] || stop "$what: show ended with $shown. The files are in $records."
  folder=results/vllm name=$what
  if ((ran || shown)); then
    refused=1 folder=docs/evidence/vllm n=1
    while [[ -e $folder/$what-refused-$n.json || -e $folder/$what-refused-$n.txt ]]; do n=$((n + 1)); done
    name=$what-refused-$n
  fi
  mkdir -p "$folder" docs/evidence/vllm || stop "making $folder failed"
  # Both or neither, and no stop between the two.
  trap 'halted=1' INT TERM HUP
  if ! cp "$records/$what.json" "$folder/$name.json" || ! cp "$records/$what.txt" "$folder/$name.txt" ||
    ! cp "$records/asked.txt" "docs/evidence/vllm/$name-asked.txt"; then
    trap '' INT TERM HUP # a second Ctrl-C must not stop the taking back
    left=''
    for file in "$folder/$name.json" "$folder/$name.txt" "docs/evidence/vllm/$name-asked.txt"; do
      rm -f "${file:?}" || left+=" $file"
    done
    stop "copying to $folder failed. The files are in $records.${left:+ Could not remove, do it by hand:$left}"
  fi
  trap 'exit 2' INT TERM HUP
  [[ -z $halted ]] || stop "stopped by a signal."
  if ((refused)); then
    say "vllm-table: $what is refused. It is in $folder/$name.json and .txt, with its reason."
  else
    say "vllm-table: $what counts: $folder/$name.json and .txt"
  fi
fi
say "== done, $(date +%H:%M:%S)"
ended=1
exit "$refused"
