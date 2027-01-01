#!/usr/bin/env bash
# Puts llama.cpp and the model files that milestone 1 tests under .cache/llama and .cache/gguf.
# Usage: get-llama.sh [larger]. Without the word: the two files of the small model. With it: large.gguf.
#
# Why: a table of answers means something only if everyone ran the same program on the same file. So every
# download and every file made here is compared with a sha256, on every run. If a check here were wrong,
# two machines could compare answers from different files and blame the server.
#
# A file gets its real name only after its sum matched, so an interrupted run leaves nothing a later run trusts.
# A file that does not match is deleted and the script fails. Run it again to fetch or make it afresh.
# One run at a time: the file .cache/get-llama.lock is the lock. Everything temporary lives in the folder
# .cache/get-llama.work, which is emptied by the run that takes the lock: a killed run can leave half a file
# there. A killed run also leaves the lock, and the next run stops until someone removes it. The unpacked
# program is not checked but replaced, every run, by a fresh unpacking of the checked archive.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
TAG=b13647
REPO=https://github.com/ggml-org/llama.cpp

# GitHub's published digests of the release files.
MACOS_SUM=f216bd59b934a7a8843be47e730abfa6fcfcfd663dfa1f479edff513990ef960
LINUX_SUM=91618a9732a0d50d06b08a7ba666b92a1592cbe8a8b74d2614b6d80b02ee0ab8
# GitHub makes source archives when asked and does not promise the same bytes for ever. If this sum stops
# matching, do not just copy in the new one: unpack both archives (an old one is in .cache/llama/dl of any
# earlier checkout) and compare them. Change the sum only if the files inside are the same as at the tag.
SOURCE_SUM=0716ba911401acd25b94c6f855d98a4ceee60dc5598552c20e055b0559cc68d8
# Made by this script with the converter of the same tag. reference/reference.py pins the model they come from.
F16_SUM=cc9da17fe7f77d4a5dcab73ac30e07cf2ee5cfa26da83fac1edcd2db4470e2bd
Q8_SUM=d10e0fc0c7a6a36f6014b27b31a254d84ca2bfc5ce47d1714f55c939c6ef1809

# The larger model. Its five tokenizer files (merges, special_tokens_map, tokenizer, tokenizer_config,
# vocab) have the same bytes as those of SmolLM2-135M at reference.py's commit. It matters: the 48
# questions are token numbers, made with the small model's tokenizer.
LARGE_URL=https://huggingface.co/HuggingFaceTB/SmolLM2-1.7B/resolve/effd688a12921b4cc83e3312b6feb579f70f9c71
LARGE_FILES="\
33397f6af8090f7290f27ce6fb1cd23a95fd0915a5c648dfd10b6002aaf7fc48 config.json
2056c988e990b0d13670f63f2f3b87b3b6d07edaf7a3416998ba27dab2d8a059 generation_config.json
0b54e8aa4e53d5383e2e4bc635a56b43f9647f7b13832d5d9ecd8f82dac4f510 merges.txt
e786b595b9a23148bf1630df78d9037a048ea671e48bfd3549a1e3c233742bb3 special_tokens_map.json
9ca9acddb6525a194ec8ac7a87f24fbba7232a9a15ffa1af0c1224fcd888e47c tokenizer.json
4bb9af56a342753d39374f4016a16574cab299fe088e896f425ce3c433f61424 tokenizer_config.json
82b84012e3add4d01d12ba14442026e49b8cbbaead1f79ecf3d919784f82dc79 vocab.json
1193528982f4ac0c0b707ce36fd7dc03a0ef6f3e1a432deb886dce2e90c300c0 model.safetensors"
# Made like the two above. The same bytes in two runs on GitHub's runner and in one on an M1 Pro.
LARGE_SUM=b19cac80a78022eb7a563c4b2a1ad4ada57f7f49fae94109b8759d649e63e742

sum_of() { shasum -a 256 "$1" | cut -d' ' -f1; }

# check FILE WANT [NAME]: prints the sum that was found. A wrong file is deleted.
check() {
  local found name=${3:-$1}
  found=$(sum_of "$1") || return 1
  if [[ $found != "$2" ]]; then
    rm -f "$1"
    echo "WRONG   ${name#"$ROOT"/}: sha256 expected $2, found $found. File deleted." >&2
    return 1
  fi
  echo "ok      $found  ${name#"$ROOT"/}"
}

# A rename onto an existing folder would put the new thing inside it, so that is refused.
rename() {
  if [[ -d $2 ]]; then
    echo "get-llama: cannot rename ${1#"$ROOT"/} to ${2#"$ROOT"/}: a folder is there" >&2
    return 1
  fi
  mv "$1" "$2"
}

# take_lock: makes the file $lock, or says why not. With set -C only one process can make it. Not mkdir: that
# of Ubuntu 26.04 (uutils 0.10.0) sometimes lets two make the same folder. A folder of this name, left by an
# earlier version, is refused too.
take_lock() {
  local why
  why=$( (set -C && : >"$lock") 2>&1) && return 0
  if [[ ! -e $lock ]]; then
    echo "get-llama: cannot make ${lock#"$ROOT"/}: $why" >&2
  else
    echo "get-llama: ${lock#"$ROOT"/} is there. Another run is busy, or an earlier one was killed." >&2
    echo "get-llama: if no run is busy, remove it and run again: rm -r ${lock#"$ROOT"/}" >&2
  fi
  return 1
}

# fetch URL DEST WANT: downloads only when DEST is not there. The half file lives in $work.
fetch() {
  local part
  part=$work/$(basename "$2").part
  if [[ -f $2 ]]; then
    check "$2" "$3"
    return
  fi
  if ! curl -fsSL --retry 3 -o "$part" "$1"; then
    echo "get-llama: download of $1 failed" >&2
    return 1
  fi
  check "$part" "$3" "$2" && rename "$part" "$2"
}

# produce DEST WANT COMMAND...: like fetch, but COMMAND writes the file whose name is added as its last word.
produce() {
  local dest=$1 want=$2 part
  part=$work/$(basename "$1").part
  shift 2
  if [[ -f $dest ]]; then
    check "$dest" "$want"
    return
  fi
  if ! "$@" "$part"; then
    echo "get-llama: making ${dest#"$ROOT"/} failed" >&2
    return 1
  fi
  check "$part" "$want" "$dest" && rename "$part" "$dest"
}

# unpack_program ARCHIVE KEPT_DIR: the old folder goes, whatever it holds, and a fresh one takes its place.
unpack_program() {
  mkdir "$work/program" || return 1
  if ! tar -xzf "$1" -C "$work/program"; then
    echo "get-llama: unpacking ${1#"$ROOT"/} failed" >&2
    return 1
  fi
  rm -rf "$2" && mkdir -p "$(dirname "$2")" && rename "$work/program/llama-$TAG" "$2"
}

# Not the environment of make reference: sentencepiece must not be importable there.
uv_python() {
  UV_CACHE_DIR=${UV_CACHE_DIR:-$ROOT/.cache/uv} \
    UV_PROJECT_ENVIRONMENT=$ROOT/.cache/venv-convert \
    UV_PYTHON_INSTALL_DIR=${UV_PYTHON_INSTALL_DIR:-$ROOT/.cache/python} \
    UV_PYTHON_PREFERENCE=only-managed PYTHONDONTWRITEBYTECODE=1 \
    uv run --project "$ROOT/reference" --locked --group convert python "$@"
}

# convert TYPE OUTFILE, using $source_archive and $work from main, and $model and $model_name.
convert() {
  local file log
  file=$(basename "$2" .part)
  log=$ROOT/.cache/gguf/${file%.gguf}.log
  if [[ ! -d $work/src ]]; then
    mkdir "$work/src" && tar -xzf "$source_archive" -C "$work/src" || return 1
  fi
  echo "making  $file (log: ${log#"$ROOT"/})"
  # Without --model-name the name of the input folder goes into the file, and so changes its sum.
  if ! HF_HUB_OFFLINE=1 OMP_NUM_THREADS=4 uv_python "$work/src/llama.cpp-$TAG/convert_hf_to_gguf.py" "$model" \
    --model-name "$model_name" --outtype "$1" --outfile "$2" >"$log" 2>&1; then
    tail -20 "$log" >&2
    return 1
  fi
}

small_models() {
  # reference.py holds the model's pin and checks the model file. It fetches only what is missing.
  model=$(uv_python -c 'import sys; sys.path.insert(0, sys.argv[1]); from reference import download; print(download())' \
    "$ROOT/reference") || return 1
  model_name=SmolLM2-135M

  # Both are tried even when one is wrong, so that one run shows every sum.
  local bad=0
  produce "$gguf/f16.gguf" "$F16_SUM" convert f16 || bad=1
  produce "$gguf/q8_0.gguf" "$Q8_SUM" convert q8_0 || bad=1
  return $bad
}

# The 3.4 GB file is needed once. A large.gguf that is there is only checked, and nothing is downloaded.
larger_model() {
  local sum file
  model=$ROOT/.cache/large-model model_name=SmolLM2-1.7B
  if [[ ! -f $gguf/large.gguf ]]; then
    echo "get-llama: the larger model downloads 3.4 GB, and Python packages if they are not there." \
      "The model takes 5.2 GB of disk while it is converted, and 1.8 GB after."
    mkdir -p "$model" || return 1
    while read -r sum file; do
      fetch "$LARGE_URL/$file" "$model/$file" "$sum" || return 1
    done <<<"$LARGE_FILES"
  fi
  produce "$gguf/large.gguf" "$LARGE_SUM" convert q8_0 || return 1
  rm -f "$model/model.safetensors"
}

main() {
  local asset asset_sum system which=${1:-}
  [[ -z $which || $which == larger ]] || { echo "usage: get-llama.sh [larger]" >&2; return 1; }
  system="$(uname -s) $(uname -m)"
  case $system in
    "Darwin arm64") asset=llama-$TAG-bin-macos-arm64.tar.gz asset_sum=$MACOS_SUM ;;
    "Linux x86_64") asset=llama-$TAG-bin-ubuntu-x64.tar.gz asset_sum=$LINUX_SUM ;;
    *)
      echo "get-llama: no llama.cpp build for '$system'. Only macOS on arm64 and Linux on x86-64 work." >&2
      return 1
      ;;
  esac
  local llama=$ROOT/.cache/llama gguf=$ROOT/.cache/gguf
  mkdir -p "$llama/dl" "$gguf" || return 1
  lock=$ROOT/.cache/get-llama.lock work=$ROOT/.cache/get-llama.work
  take_lock || return 1
  # The work folder first: once the lock is gone, the folder can be the next run's.
  trap '[[ $? == 0 ]] || ended=1; rm -rf "$work" && rm "$lock"; [[ ${ended-} ]] || exit 1' EXIT
  # Without this, bash drops a Ctrl-C when the running command handles it and exits by itself.
  trap 'exit 130' INT

  rm -rf "$work" && mkdir "$work" || return 1
  source_archive=$llama/dl/llama.cpp-$TAG.tar.gz
  fetch "$REPO/releases/download/$TAG/$asset" "$llama/dl/$asset" "$asset_sum" || return 1
  fetch "$REPO/archive/refs/tags/$TAG.tar.gz" "$source_archive" "$SOURCE_SUM" || return 1
  unpack_program "$llama/dl/$asset" "$llama/bin/llama-$TAG" || return 1

  if [[ $which == larger ]]; then larger_model; else small_models; fi
  local result=$?
  ended=1
  return "$result"
}

# get-llama-test.sh loads the functions without running anything.
if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
  main "$@"
fi
