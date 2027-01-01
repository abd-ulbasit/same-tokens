#!/usr/bin/env bash
# Plants mistakes in small made-up files and checks that get-llama.sh's checks refuse them.
# No network and no large download. Run: scripts/get-llama-test.sh
# shellcheck disable=SC2329 # the stand-ins below are passed by name, or replace a command get-llama.sh calls

set -euo pipefail
cd "$(dirname "$0")"
# shellcheck source=/dev/null
source ./get-llama.sh

tmp=$(mktemp -d)
trap '[[ $? == 0 ]] || ended=1; rm -rf "$tmp"; [[ ${ended-} ]] || exit 1' EXIT
work=$tmp/work # where fetch and produce put half files
mkdir "$work"
failed=0
expect() { # expect MEANING ok|fail TEXT command...
  local meaning=$1 want=$2 text=$3 got=ok
  shift 3
  "$@" >"$tmp/out" 2>&1 || got=fail
  if [[ $got == "$want" ]] && { [[ -z $text ]] || grep -qF -- "$text" "$tmp/out"; }; then
    echo "pass    $meaning"
  else
    echo "FAIL    $meaning (wanted $want with '$text', got $got)"
    sed 's/^/        /' "$tmp/out"
    failed=1
  fi
}
flip() { printf 'X' | dd of="$1" bs=1 seek=3 conv=notrunc 2>/dev/null; } # changes the fourth byte
absent() { [[ ! -e $1 ]] || { echo "still there: $1"; return 1; }; }

printf 'the whole file\n' >"$tmp/served"
good=$(sum_of "$tmp/served")
wrong=${good//[0-9a-f]/0}
url="file://$tmp/served"

expect "a good download is kept" ok "ok      $good" fetch "$url" "$tmp/a" "$good"
expect "a second run downloads nothing" ok "ok      $good" fetch "file://$tmp/nowhere" "$tmp/a" "$good"

flip "$tmp/a"
flipped=$(sum_of "$tmp/a")
expect "one flipped byte is refused" fail "a: sha256 expected $good, found $flipped" fetch "$url" "$tmp/a" "$good"
expect "and the file is deleted" ok "" absent "$tmp/a"

expect "a wrong sum in the script is refused" fail "expected $wrong, found $good" fetch "$url" "$tmp/b" "$wrong"
expect "and nothing is left" ok "" absent "$tmp/b"

curl() { while [[ $1 != -o ]]; do shift; done; printf 'the who' >"$2"; return 18; }
expect "an interrupted download fails" fail "download of $url failed" fetch "$url" "$tmp/c" "$good"
expect "and leaves no file under the real name" ok "" absent "$tmp/c"
unset -f curl
printf 'the who' >"$work/c.part" # what a killed download leaves behind
expect "a half file from a killed run is not trusted" ok "ok      $good" fetch "$url" "$tmp/c" "$good"

writes() { cat "$tmp/served" >"$1"; }
dies() { printf 'the who' >"$1"; return 1; }
expect "a made file is checked" ok "ok      $good" produce "$tmp/m" "$good" writes
flip "$tmp/m"
expect "one flipped byte in a made file is refused" fail "m: sha256 expected $good" produce "$tmp/m" "$good" writes
expect "and it is deleted" ok "" absent "$tmp/m"
expect "a made file with a wrong sum is not kept" fail "expected $wrong, found $good" produce "$tmp/m" "$wrong" writes
expect "under any name" ok "" absent "$tmp/m"
expect "a maker that dies leaves nothing to trust" fail "making $tmp/n failed" produce "$tmp/n" "$good" dies
expect "not under the real name" ok "" absent "$tmp/n"

mkdir "$tmp/folder"
expect "nothing is renamed onto a folder" fail "a folder is there" rename "$tmp/served" "$tmp/folder"

# A tiny program archive, and a folder left by an earlier run with a changed file and one too many.
mkdir -p "$tmp/src/llama-$TAG" "$tmp/kept"
cp "$tmp/served" "$tmp/src/llama-$TAG/lib"
tar -czf "$tmp/program.tar.gz" -C "$tmp/src" "llama-$TAG"
cp "$tmp/served" "$tmp/kept/lib" && flip "$tmp/kept/lib" && cp "$tmp/served" "$tmp/kept/extra"
unpack() { rm -rf "$work" && mkdir "$work" && unpack_program "$@"; }
expect "an old program folder is replaced" ok "" unpack "$tmp/program.tar.gz" "$tmp/kept"
expect "by exactly what the archive holds" ok "" diff -r "$tmp/src/llama-$TAG" "$tmp/kept"
expect "a first unpacking works" ok "" unpack "$tmp/program.tar.gz" "$tmp/bin/llama-$TAG"
expect "and does not nest" ok "" absent "$tmp/bin/llama-$TAG/llama-$TAG"
head -c 20 "$tmp/program.tar.gz" >"$tmp/cut.tar.gz"
expect "a broken archive is refused" fail "unpacking $tmp/cut.tar.gz failed" unpack "$tmp/cut.tar.gz" "$tmp/none"
expect "and makes no program folder" ok "" absent "$tmp/none"

# main with every step replaced. The step named $1 fails; the steps that ran are printed.
# With "ctrl-c" the first model file is interrupted the way Ctrl-C does it: the command handles the
# signal and ends by itself, and the script gets the signal too.
run_main() (
  # shellcheck disable=SC2034 # main reads it
  ROOT=$tmp/repo failing=$1
  rm -f "$tmp/calls"
  step() {
    echo "$1" >>"$tmp/calls"
    [[ ! -e $ROOT/.cache/get-llama.work/stale ]] || echo stale >>"$tmp/calls"
    if [[ $failing == ctrl-c && $1 == f16 ]]; then sh -c 'kill -INT $PPID; exit 1'; return; fi
    [[ $1 != "$failing" ]]
  }
  fetch() { case $1 in */releases/*) step program ;; *) step source ;; esac; }
  unpack_program() { step unpack; }
  uv_python() { step model; }
  produce() { step "$4"; }
  main
)
# main sets its own EXIT trap, so the list of steps is read here.
steps() {
  local status=0
  run_main "$1" || status=$?
  echo "ran: $(tr '\n' ' ' <"$tmp/calls")."
  return "$status"
}
lock=$tmp/repo/.cache/get-llama.lock
all="program source unpack model f16 q8_0"
expect "every step runs when none fails" ok "ran: $all ." steps none
expect "and the lock is removed" ok "" absent "$lock"
expect "a failed program download stops the run" fail "ran: program ." steps program
expect "a failed source download stops the run" fail "ran: program source ." steps source
expect "a failed unpacking stops the run" fail "ran: program source unpack ." steps unpack
expect "a failed model download stops the run" fail "ran: program source unpack model ." steps model
expect "a wrong f16 file fails the run, after q8_0" fail "ran: $all ." steps f16
expect "a wrong q8_0 file fails the run" fail "ran: $all ." steps q8_0
expect "and the lock is removed after a failure" ok "" absent "$lock"
expect "Ctrl-C stops the run" fail "ran: program source unpack model f16 ." steps ctrl-c
expect "and the lock is removed after Ctrl-C" ok "" absent "$lock"
working=$tmp/repo/.cache/get-llama.work
expect "and the work folder too" ok "" absent "$working"
# What a killed run left is emptied, so that its half unpacked source is not trusted.
mkdir -p "$working" && : >"$working/stale"
expect "an old work folder is emptied before the first step" ok "ran: $all ." steps none
# Once the lock is gone, the next run can make the work folder, so it must not be removed after that. rm is
# watched, and still does its work.
removals() (
  rm() { echo "${*: -1}" >>"$tmp/removed"; command rm "$@"; }
  steps none >/dev/null && tail -n 2 "$tmp/removed" | sed 's|.*/||' | tr '\n' ' '
)
expect "the work folder is removed before the lock" ok "get-llama.work get-llama.lock " removals
# A lock is a file. A folder of that name is what an earlier version left, which was lock and work folder in one.
for kind in file folder; do
  if [[ $kind == file ]]; then : >"$lock"; else rm -f "$lock" && mkdir "$lock"; fi
  mkdir -p "$working" && : >"$working/theirs"
  rm -f "$tmp/calls" && touch "$tmp/calls"
  expect "a second run stops at a lock that is a $kind" fail "Another run is busy" steps none
  cp "$tmp/out" "$tmp/said"
  expect "and says how to remove the $kind" ok "" grep -qF "rm -r .cache/get-llama.lock" "$tmp/said"
  expect "and bash says nothing of its own about the $kind" fail "" grep -qF 'cannot overwrite' "$tmp/said"
  expect "and leaves the $kind alone" ok "" test -e "$lock"
  expect "and the other run's work" ok "" test -e "$working/theirs"
done
rm -rf "$lock" "$working"
chmod a-w "$tmp/repo/.cache"
expect "a lock that cannot be made is not read as one that is taken" fail "cannot make .cache/get-llama.lock:" steps none
expect "and the cause is told" fail "Permission denied" steps none
chmod u+w "$tmp/repo/.cache"
# 20 times 4 processes take the lock at the same instant, and none gives it up. The pipe holds them back until
# all 4 are started, so nothing here depends on time. With mkdir this cannot fail on a Mac, where mkdir works.
one_takes() (
  lock=$tmp/once.lock
  mkfifo "$tmp/gate" && exec 8<>"$tmp/gate" && rm "$tmp/gate"
  for ((round = 1; round <= 20; round++)); do
    rm -rf "$lock" "$tmp/got" && : >"$tmp/got"
    for _ in 1 2 3 4; do
      (read -r -n 1 -u 8 && take_lock && echo got >>"$tmp/got") &
    done
    printf xxxx >&8
    wait
    got=$(grep -c got "$tmp/got" || true)
    ((got == 1)) || { echo "round $round: $got of 4 got the lock"; return 1; }
  done
)
expect "of 4 at once one takes the lock" ok "" one_takes

expect "without the word nothing of the larger model is made" ok "" absent "$tmp/repo/.cache/large-model"
# "larger", with the real fetch, produce and convert: only curl, tar and uv are stand-ins. A download writes
# its own address, so the sums of the model's files are made up to match. $1 is the address that fails.
run_larger() (
  # shellcheck disable=SC2034 # main reads ROOT
  ROOT=$tmp/repo failing=${1:-}
  rm -f "$tmp/calls" && touch "$tmp/calls"
  fetch_real=$(declare -f fetch) && eval "${fetch_real/fetch/real_fetch}"
  fetch() { case $1 in *huggingface*) echo "$3 $1" >>"$tmp/pins" && real_fetch "$1" "$2" "$(echo "$1" | shasum -a 256 | cut -d' ' -f1)" ;; esac; }
  curl() {
    while [[ $1 != -o ]]; do shift; done
    echo "curl ${3##*/}" >>"$tmp/calls"
    [[ $3 != *"$failing" || -z $failing ]] || return 18
    echo "$3" >"$2"
  }
  tar() { :; }
  unpack_program() { :; }
  uv_python() {
    echo "uv $*" >>"$tmp/calls"
    [[ $failing != converter ]] || return 1
    while [[ $1 != --outfile ]]; do shift; done
    echo converted >"$2"
  }
  # shellcheck disable=SC2034 # get-llama.sh reads it
  LARGE_SUM=${SUM:-$(echo converted | shasum -a 256 | cut -d' ' -f1)}
  main larger
)
large=$tmp/repo/.cache/gguf/large.gguf weights=$tmp/repo/.cache/large-model/model.safetensors
fresh_larger() { rm -rf "$tmp/repo" "$tmp/pins"; }
asked() { grep -c "^$1" "$tmp/calls" || :; }

fresh_larger
expect "larger makes large.gguf" ok "ok      " run_larger
cp "$tmp/out" "$tmp/said"
expect "and says before it starts what it takes" ok "" grep -q 'downloads 3.4 GB.*disk' "$tmp/said"
expect "from eight files" ok "8" asked curl
expect "as q8_0 under the model's own name" ok "" grep -qE -- '--model-name SmolLM2-1.7B --outtype q8_0 ' "$tmp/calls"
expect "and leaves the small model alone" ok "0" asked 'uv -c'
expect "and then deletes the 3.4 GB file" ok "" absent "$weights"
# The pins, spelled out: the commit, and the sum of the model that docs/milestones/1-interfaces.md has.
hf=https://huggingface.co/HuggingFaceTB/SmolLM2-1.7B/resolve/effd688a12921b4cc83e3312b6feb579f70f9c71
expect "every file is asked for at the pinned commit" ok "8" grep -c " $hf/" "$tmp/pins"
expect "the model with the sum of the design" ok "" grep -qx \
  "1193528982f4ac0c0b707ce36fd7dc03a0ef6f3e1a432deb886dce2e90c300c0 $hf/model.safetensors" "$tmp/pins"
expect "a second run only checks large.gguf" ok "ok      " run_larger
expect "it downloads and converts nothing" ok "0" asked '\(curl\|uv\)'
flip "$large"
expect "a changed large.gguf is refused" fail "large.gguf: sha256 expected" run_larger
expect "and deleted" ok "" absent "$large"

fresh_larger
SUM=$wrong expect "a converted file with another sum is not kept" fail "found " run_larger
expect "not as large.gguf" ok "" absent "$large"
expect "and the download stays for another try" ok "" test -f "$weights"
fresh_larger
expect "a failed download stops before converting" fail "vocab.json failed" run_larger vocab.json
expect "nothing is converted" ok "0" asked uv
expect "and no large.gguf" ok "" absent "$large"
fresh_larger
expect "a failed conversion fails the run" fail "making .cache/gguf/large.gguf failed" run_larger converter
expect "and keeps the download" ok "" test -f "$weights"

uname() { if [[ $1 == -s ]]; then echo Linux; else echo aarch64; fi; }
expect "another kind of machine is refused" fail "no llama.cpp build for 'Linux aarch64'" main
# Asked on that machine, so that a script which took the word would stop here and fetch nothing.
expect "an unknown word is refused" fail "usage: get-llama.sh [larger]" main large
unset -f uname

# Run as a script, not loaded: the word must get to main. Without it main would stop at the made-up machine.
as_script() ( uname() { echo other; }; export -f uname; ./get-llama.sh "$@"; )
expect "the script hands its word to main" fail "usage: get-llama.sh [larger]" as_script large

ended=1
exit "$failed"
