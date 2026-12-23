#!/usr/bin/env bash
# Puts llama.cpp and the two model files that milestone 1 tests under .cache/llama and .cache/gguf.
#
# Why: a table of answers means something only if everyone ran the same program on the same file. So every
# download and every file made here is compared with a sha256, on every run. If a check here were wrong,
# two machines could compare answers from different files and blame the server.
#
# A file gets its real name only after its sum matched, so an interrupted run leaves nothing a later run trusts.
# A file that does not match is deleted and the script fails. Run it again to fetch or make it afresh.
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

# fetch URL DEST WANT: downloads only when DEST is not there.
fetch() {
  if [[ -f $2 ]]; then
    check "$2" "$3"
    return
  fi
  if ! curl -fsSL --retry 3 -o "$2.part" "$1"; then
    rm -f "$2.part"
    echo "get-llama: download of $1 failed" >&2
    return 1
  fi
  check "$2.part" "$3" "$2" && mv "$2.part" "$2"
}

# produce DEST WANT COMMAND...: like fetch, but COMMAND writes the file whose name is added as its last word.
produce() {
  local dest=$1 want=$2
  shift 2
  if [[ -f $dest ]]; then
    check "$dest" "$want"
    return
  fi
  if ! "$@" "$dest.part"; then
    rm -f "$dest.part"
    echo "get-llama: making $dest failed" >&2
    return 1
  fi
  check "$dest.part" "$want" "$dest" && mv "$dest.part" "$dest"
}

tree_sums() {
  (
    cd "$1" || exit 1
    find . \( -type f -o -type l \) ! -name .DS_Store | LC_ALL=C sort | while read -r f; do
      if [[ -L $f ]]; then echo "link to $(readlink "$f")  $f"; else shasum -a 256 "$f"; fi
    done
  )
}

# same_tree WANT GOT: names every file of GOT that differs, with the sum expected (<) and found (>).
same_tree() {
  local differences
  differences=$(diff <(tree_sums "$1") <(tree_sums "$2")) && return
  echo "WRONG   ${2#"$ROOT"/} is not what the archive holds (< expected, > found):" >&2
  echo "$differences" >&2
  return 1
}

# The unpacked program is compared with a fresh unpacking of the checked archive.
unpack_program() { # ARCHIVE FRESH_DIR KEPT_DIR
  mkdir -p "$2" && tar -xzf "$1" -C "$2" || return 1
  if [[ -d $3 ]]; then
    same_tree "$2/llama-$TAG" "$3" && return
    rm -rf "$3"
    echo "get-llama: ${3#"$ROOT"/} deleted" >&2
    return 1
  fi
  mkdir -p "$(dirname "$3")" && mv "$2/llama-$TAG" "$3"
}

uv_python() {
  UV_CACHE_DIR=${UV_CACHE_DIR:-$ROOT/.cache/uv} \
    UV_PROJECT_ENVIRONMENT=${UV_PROJECT_ENVIRONMENT:-$ROOT/.cache/venv} \
    UV_PYTHON_INSTALL_DIR=${UV_PYTHON_INSTALL_DIR:-$ROOT/.cache/python} \
    UV_PYTHON_PREFERENCE=only-managed PYTHONDONTWRITEBYTECODE=1 \
    uv run --project "$ROOT/reference" --locked --group convert python "$@"
}

# convert TYPE OUTFILE, using $source_archive, $work and $model from main.
convert() {
  local log=$ROOT/.cache/gguf/$1.log
  if [[ ! -d $work/src ]]; then
    mkdir "$work/src" && tar -xzf "$source_archive" -C "$work/src" || return 1
  fi
  echo "making  $1.gguf (log: ${log#"$ROOT"/})"
  # Without --model-name the name of the input folder goes into the file, and so changes its sum.
  if ! HF_HUB_OFFLINE=1 OMP_NUM_THREADS=4 uv_python "$work/src/llama.cpp-$TAG/convert_hf_to_gguf.py" "$model" \
    --model-name SmolLM2-135M --outtype "$1" --outfile "$2" >"$log" 2>&1; then
    tail -20 "$log" >&2
    return 1
  fi
}

main() {
  local asset asset_sum system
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
  mkdir -p "$llama/dl" "$gguf"
  work=$(mktemp -d "$ROOT/.cache/get-llama.XXXXXX")
  trap 'rm -rf "$work"' EXIT

  source_archive=$llama/dl/llama.cpp-$TAG.tar.gz
  fetch "$REPO/releases/download/$TAG/$asset" "$llama/dl/$asset" "$asset_sum" || return 1
  fetch "$REPO/archive/refs/tags/$TAG.tar.gz" "$source_archive" "$SOURCE_SUM" || return 1
  unpack_program "$llama/dl/$asset" "$work/program" "$llama/bin/llama-$TAG" || return 1

  # reference.py holds the model's pin and checks the model file. It fetches only what is missing.
  model=$(uv_python -c 'import sys; sys.path.insert(0, sys.argv[1]); from reference import download; print(download())' \
    "$ROOT/reference") || return 1

  # Both are tried even when one is wrong, so that one run shows every sum.
  local bad=0
  produce "$gguf/f16.gguf" "$F16_SUM" convert f16 || bad=1
  produce "$gguf/q8_0.gguf" "$Q8_SUM" convert q8_0 || bad=1
  return $bad
}

# get-llama-test.sh loads the functions without running anything.
if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
  main
fi
