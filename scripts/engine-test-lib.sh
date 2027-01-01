# shellcheck shell=bash
# What engine-test.sh and engine-speed-test.sh share: stand-ins on the PATH for go and for what says
# something about the machine, and copies of the repository to run engine.sh in. No download.
# A test takes the name of one of its parts, or runs all of them: a plant needs only the part that catches it.
# Variables are shared with the two tests, and the made-up programs get theirs when they run.
# shellcheck disable=SC2034,SC2154,SC2016
only=${1:-} parts=0
part() { [[ -z $only || $only == "$1" ]] && parts=$((parts + 1)); }
# A name that no part has must not pass.
finish() { ((parts)) || { echo "FAIL    there is no part '$only'"; failed=1; }; ended=1; exit "$failed"; }
here=$(CDPATH='' cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
trap '[[ $? == 0 ]] || ended=1; rm -rf "${tmp:?}"; [[ ${ended-} ]] || exit 1' EXIT
failed=0

mkdir -p "$tmp/bin"
realgo=$(command -v go) # the stand-in takes its place on the PATH
(cd "$here" && "$realgo" build -o "$tmp/real-verdict" ./cmd/verdict)

# The stand-in go: notes the call and its settings, and links $STUB/NAME as the file after -o. A link, because
# macOS looks a new program over, which takes a while.
cat >"$tmp/bin/go" <<'GO'
#!/usr/bin/env bash
echo "go $*" >>"$CALLS"
env | grep -E '^(GO[A-Z0-9_]*|CGO_ENABLED)=' >>"$CODES/goenv"
[[ ! -e $CODES/go ]] || exit 1
last=${*: -1}
ln "$STUB/${last##*/}" "${*: -2:1}"
GO
# $CODES/uptime holds what uptime says instead; with "fail" in it, uptime fails.
cat >"$tmp/bin/uptime" <<'UPTIME'
#!/bin/sh
if [ -e "$CODES/uptime" ]; then
  cat "$CODES/uptime"
  ! grep -q fail "$CODES/uptime"
  exit
fi
echo " 10:00  up 1 day, 2 users, load averages: 1.25 1.50 1.75"
UPTIME
cat >"$tmp/bin/nproc" <<'NPROC'
#!/bin/sh
echo "${PROCESSORS:-8}"
NPROC
# A Mac with an Apple chip, unless $MACHINE says another or "fail".
cat >"$tmp/bin/uname" <<'UNAME'
#!/bin/sh
[ "$*" = -sm ] && [ "${MACHINE-}" != fail ] && echo "${MACHINE-Darwin arm64}"
UNAME
cat >"$tmp/bin/sysctl" <<'SYSCTL'
#!/bin/sh
[ "$*" = "-n machdep.cpu.brand_string" ] && [ "${PROCESSOR-}" != fail ] && echo "${PROCESSOR-Apple M1 Pro}"
SYSCTL
cat >"$tmp/bin/pmset" <<'PMSET'
#!/bin/sh
printf 'System-wide power settings:\n lowpowermode         %s\n sleep                1\n' "${LOWPOWER-0}"
PMSET
chmod +x "$tmp/bin"/*
export PATH=$tmp/bin:$PATH CALLS=$tmp/calls CODES=$tmp/codes STUB
unset CDPATH PROCESSOR PROCESSORS LOWPOWER LAST MACHINE

# judge FOLDER: the real judge, which ends with 3 for a verdict when $CODES/crash is there.
judge() {
  mkdir -p "$1"
  printf '#!/bin/sh\n[ "$1" = ask ] || [ ! -e "$CODES/crash" ] || exit 3\nexec "%s" "$@"\n' "$tmp/real-verdict" >"$1/verdict"
  chmod +x "$1/verdict"
}

# one_takes SCRIPT: 20 times 4 processes run the lock lines of that script at the same instant, and none gives
# the lock up. Exactly one of each 4 may get past them. The pipe holds them back until all 4 are started, so
# nothing here depends on time. With mkdir in those lines this cannot fail on a Mac, where mkdir works: it was
# uutils on Ubuntu 26.04 that let two make the same folder.
one_takes() (
  lines=$(sed -n '/^if ! why=/,/^fi$/p' "$here/scripts/$1")
  # shellcheck disable=SC2329 # the lines call it
  stop() { exit 2; }
  mkfifo "$tmp/gate.$$" && exec 8<>"$tmp/gate.$$" && rm "$tmp/gate.$$"
  for ((round = 1; round <= 20; round++)); do
    lock=$tmp/once.lock
    rm -rf "$lock" "$tmp/got" && : >"$tmp/got"
    for _ in 1 2 3 4; do
      (read -r -n 1 -u 8 && eval "$lines" && echo got >>"$tmp/got") &
    done
    printf xxxx >&8
    wait
    got=$(grep -c got "$tmp/got" || true)
    ((got == 1)) || { echo "round $round: $got of 4 got the lock"; return 1; }
  done
)

# lock_tests SCRIPT: a lock that is there is refused, and another cause is not read as one. tiny and run are
# the test's own.
lock_tests() {
  local lock kind
  for kind in file folder; do
    tiny && lock=$repo/.cache/engine.lock
    if [[ $kind == file ]]; then : >"$lock"; else mkdir "$lock"; fi # a folder is what an earlier version left
    run "${@:2}"
    is "a lock that is a $kind is refused" ends 2 "is running. If none is, remove it: rm -r .cache/engine.lock"
    is "and starts nothing, and the $kind stays" test "$(grep -c . "$CALLS")" = 0 -a -e "$lock"
    is "and bash says nothing of its own about the $kind" test "$(grep -c . "$tmp/out")" = 1
  done
  tiny && chmod a-w "$repo/.cache" && run "${@:2}"
  chmod u+w "$repo/.cache"
  is "a lock that cannot be made is not read as one that is taken" ends 2 "making .cache/engine.lock failed:"
  is "and the cause is told" says "Permission denied"
  is "of 4 at once one takes the lock" one_takes "$1"
}

# copy REPO TOKENS VALUES MODEL: a repository with that reference and that model where the library keeps it.
copy() {
  rm -rf "${1:?}" "${CODES:?}" "${CALLS:?}"
  mkdir -p "$1/scripts" "$1/reference" "$1/.cache/hf/hub/m/blobs" "$1/.cache/hf/hub/m/snapshots/c" "$CODES"
  : >"$CALLS"
  cp "$here/scripts/engine.sh" "$here/scripts/engine-speed.sh" "$1/scripts/"
  cp "$2" "$1/reference/tokens.json"
  cp "$3" "$1/reference/values.json"
  cp "$4" "$1/.cache/hf/hub/m/blobs/it"
  ln -s ../../blobs/it "$1/.cache/hf/hub/m/snapshots/c/model.safetensors"
}

# Set before the first run too: bash 3.2 ends with 0 at an unset variable when there is a trap for EXIT, so a
# check that failed before any run would have passed.
status=none
: >"$tmp/out"
: >"$CALLS"
run() { status=0; "$repo/scripts/engine.sh" "$@" >"$tmp/out" 2>&1 || status=$?; }
is() { # is MEANING command...
  local meaning=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "pass    $meaning"; else
    echo "FAIL    $meaning"
    echo "        status $status"
    sed 's/^/        /' "$tmp/out" "$CALLS" | cut -c1-300
    failed=1
  fi
}
says() { grep -qF -- "$1" "$tmp/out"; }
engines() { grep -c ^engine "$CALLS" || true; }
ends() { [[ $status == "$1" ]] && says "$2"; } # ends CODE TEXT
# The settings that would change the program or its speed, all set to something.
spoiled() {
  GOMAXPROCS=1 GOGC=off GOMEMLIMIT=1GiB GODEBUG=x=1 GOFLAGS=-race GOOS=plan9 GOARCH=386 GOAMD64=v3 \
    GOARM64=v8.9 GOEXPERIMENT=x CGO_ENABLED=1 "$@"
}
clean() { # clean FILE: what a stand-in saw of the settings
  ! grep -E '^GO(MAXPROCS|GC|MEMLIMIT|DEBUG|FLAGS|OS|ARCH|AMD64|ARM64|EXPERIMENT)=' "$1"
}
