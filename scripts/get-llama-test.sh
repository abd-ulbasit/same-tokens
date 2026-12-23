#!/usr/bin/env bash
# Plants mistakes in small made-up files and checks that get-llama.sh's checks refuse them.
# No network and no large download. Run: scripts/get-llama-test.sh
# shellcheck disable=SC2329 # the stand-ins below are passed by name, or replace a command get-llama.sh calls

set -euo pipefail
cd "$(dirname "$0")"
# shellcheck source=/dev/null
source ./get-llama.sh

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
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
mkdir -p "$lock"
rm -f "$tmp/calls" && touch "$tmp/calls"
expect "a second run stops at the lock" fail "Another run is busy" steps none
expect "and leaves the other run's lock alone" ok "" test -d "$lock"

uname() { if [[ $1 == -s ]]; then echo Linux; else echo aarch64; fi; }
expect "another kind of machine is refused" fail "no llama.cpp build for 'Linux aarch64'" main
unset -f uname

exit "$failed"
