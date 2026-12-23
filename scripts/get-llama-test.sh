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
expect "not even the temporary file" ok "" absent "$tmp/b.part"

curl() { while [[ $1 != -o ]]; do shift; done; printf 'the who' >"$2"; return 18; }
expect "an interrupted download fails" fail "download of $url failed" fetch "$url" "$tmp/c" "$good"
expect "and leaves no file under the real name" ok "" absent "$tmp/c"
unset -f curl
printf 'the who' >"$tmp/c.part" # what a killed run leaves behind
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

mkdir -p "$tmp/fresh/d" && cp "$tmp/served" "$tmp/fresh/d/lib" && ln -s lib "$tmp/fresh/d/link"
cp -R "$tmp/fresh" "$tmp/kept"
expect "an unchanged folder passes" ok "" same_tree "$tmp/fresh" "$tmp/kept"
flip "$tmp/kept/d/lib"
expect "one flipped byte in an unpacked file is named" fail "$(sum_of "$tmp/kept/d/lib")  ./d/lib" \
  same_tree "$tmp/fresh" "$tmp/kept"
cp "$tmp/served" "$tmp/kept/d/lib" && cp "$tmp/served" "$tmp/kept/d/extra"
expect "an extra file in an unpacked folder is named" fail "./d/extra" same_tree "$tmp/fresh" "$tmp/kept"

uname() { if [[ $1 == -s ]]; then echo Linux; else echo aarch64; fi; }
expect "another kind of machine is refused" fail "no llama.cpp build for 'Linux aarch64'" main
unset -f uname

exit "$failed"
