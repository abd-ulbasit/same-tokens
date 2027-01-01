#!/usr/bin/env bash
# Runs kills.sh in a copy of the repository, with played programs in place of go, the program that kills and
# the judge: no Go build, no engine.
# What would go wrong if it were wrong: kills.sh could end green after a run that was refused or a wrong
# version that was not caught, or leave engines running, and every change would look checked.
# Usage: kills-test.sh [PART]. All parts without it: a plant needs only the part that catches it. Checks are
# passed to "is" by name. The parts about Pods are in kills-test-pods.sh.
# shellcheck disable=SC2329,SC2016
set -euo pipefail
here=$(CDPATH='' cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
trap '[[ $? == 0 ]] || ended=1; rm -rf "${tmp:?}"; [[ ${ended-} ]] || exit 1' EXIT
repo=$tmp/repo failed=0 status=0 only=${1:-} parts=0
part() { [[ -z $only || $only == "$1" ]] && parts=$((parts + 1)); }
export CALLS=$tmp/calls CODES=$tmp/codes STUB=$tmp/stub
mkdir -p "$STUB" "$tmp/bin"
unset CDPATH

# The played go: notes the call and its settings, and links $STUB/NAME as the file after -o. A link, because
# macOS looks a new program over, which takes a while. $CODES/go holds the name of a build that fails.
cat >"$tmp/bin/go" <<'GO'
#!/usr/bin/env bash
echo "go $*" >>"$CALLS"
env | grep -E '^(GO[A-Z0-9_]*|CGO_ENABLED)=' >>"$CODES/goenv"
name=${*: -1} && name=${name##*/}
[[ ! -e $CODES/go || $(<"$CODES/go") != "$name" ]] || exit 1
[[ ! -e $STUB/$name ]] || exec ln "$STUB/$name" "${*: -2:1}"
: >"${*: -2:1}"
GO
# NAME is right, rule-1 or rule-4, after the record. $CODES/kills-NAME holds how the run ends, norecord-NAME
# leaves no record. hang-NAME starts what stands for an engine, says that it is there, and waits: with
# "deaf" in the file neither of the two ends at TERM. The waits end on their own, so that a kills.sh that
# stops nothing fails this test and does not hold it up.
cat >"$STUB/kills" <<'KILLS'
#!/usr/bin/env bash
echo "kills $*" >>"$CALLS"
while [[ $1 != -out ]]; do shift; done
out=$2 name=${2##*/} && name=${name%.json}
if [[ -e $CODES/hang-$name ]]; then
  [[ $(<"$CODES/hang-$name") != deaf ]] || trap '' TERM
  sleep 20 &
  echo "$$ $!" >"$CODES/pids"
  echo there >"$CODES/ready"
  wait
  : >"$CODES/ran-out"
fi
if [[ -e $CODES/leaves-$name ]]; then
  sleep 20 >/dev/null 2>&1 &
  echo "$!" >"$CODES/pids"
fi
[[ -e $CODES/norecord-$name ]] || echo "a record of call $PPID" >"$out"
echo "kills: said of $name"
[[ ! -e $CODES/kills-$name ]] || exit "$(<"$CODES/kills-$name")"
KILLS
# The judge ends with 0 for the right version and 1 for a wrong one, or with what $CODES/judge-NAME holds.
cat >"$STUB/verdict" <<'VERDICT'
#!/usr/bin/env bash
echo "verdict $*" >>"$CALLS"
name=${*: -1} && name=${name##*/} && name=${name%.json}
code=1 && [[ $name != right ]] || code=0
[[ ! -e $CODES/judge-$name ]] || code=$(<"$CODES/judge-$name")
echo "the judge's words of $name"
exit "$code"
VERDICT
chmod +x "$tmp/bin/go" "$STUB/kills" "$STUB/verdict"
export PATH=$tmp/bin:$PATH

copy() {
  rm -rf "${repo:?}" "${CODES:?}" "${tmp:?}/t"
  mkdir -p "$repo/scripts" "$CODES" "$tmp/t"
  : >"$CALLS"
  cp "$here/scripts/kills.sh" "$repo/scripts/"
}
with() { echo "${2-}" >"$CODES/$1"; }
call() { status=0; TMPDIR=$tmp/t "$repo/scripts/kills.sh" "$@" >"$tmp/out" 2>&1 || status=$?; }
run() { call processes; }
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
ends() { [[ $status == "$1" ]] && says "$2"; } # ends CODE TEXT
calls() { grep -c "^$1 " "$CALLS" || true; }
records() { echo "$repo"/.cache/kills/processes-*; }
passed() { echo "$repo/.cache/kills/passed"; }
no_temporary() { [[ -z $(ls -A "$tmp/t") ]]; }
# Nothing that a played program started is left. A killed process is there until the system has taken it
# away, so it is looked at for 5 seconds; one that nothing killed is there for 20.
all_gone() {
  local pid i
  for pid in $(<"$CODES/pids"); do
    for ((i = 0; i < 50; i++)); do
      kill -0 "$pid" 2>/dev/null || break
      sleep 0.1
    done
    ! kill -0 "$pid" 2>/dev/null || return 1
  done
}
names=(right rule-1 rule-4)

if part runs; then
copy && run
is "the three runs as wanted pass" ends 0 "kills: passed: the judge ended with 0"
is "the four programs are built without paths" test \
  "$(grep -cE "^go build -trimpath -buildvcs=false -o [^ ]*/(engine|router|kills|verdict) ./cmd/" "$CALLS")" = 4
is "179 kills of the right version and 20 of each wrong one" diff \
  <(grep '^kills ' "$CALLS" | sed 's/.* -kills \([0-9]*\) -out [^ ]*/\1/') <(printf '%s\n' 179 "20 -break-rule-1" "20 -break-rule-4")
is "with the tiny model and its reference" test "$(grep -c -- "-model reference/tiny/model.safetensors -sizes tiny \
-tokens reference/tiny/tokens.json -sampled reference/tiny/sampled.json" "$CALLS")" = 3
is "the judge is asked for the version that was run" diff <(grep '^verdict ' "$CALLS" | sed 's/ [^ ]*\.json//g') \
  <(printf 'verdict kills processes%s\n' "" " rule-1" " rule-4")
is "each with its own record" diff <(grep '^verdict ' "$CALLS" | sed 's/.*\/\(.*\)$/\1/') <(printf '%s.json\n' "${names[@]}")
for name in "${names[@]}"; do
  is "what the judge says of $name is told" says "the judge's words of $name"
  is "and what the program that kills said" says "kills: said of $name"
  is "the record of $name stays, and the judge's words" test -s "$(passed)/$name.json" -a -s "$(passed)/$name.txt"
done
is "the folder of the records is named" says "are in .cache/kills/passed"
is "and no temporary folder stays" no_temporary
is "no other folder of records stays" test ! -e "$(records)"
first=$(<"$(passed)/right.json")
run
is "a second call that passes takes the place of the first" test "$(<"$(passed)/right.json")" != "$first"
is "and leaves one set of records" test "$(find "$(passed)" -mindepth 1 | wc -l)" -eq 9 -a ! -e "$(records)"
is "and no lock" test ! -e "$repo/.cache/kills/passed.lock"
# Another call holds the lock: what it may be writing is not touched.
first=$(<"$(passed)/right.json")
: >"$repo/.cache/kills/passed.lock"
run
is "while another call writes passed, a call passes" ends 0 "passed.lock is there"
is "and keeps its records in its own folder" test -s "$(records)/right.json" -a "$(<"$(passed)/right.json")" = "$first"
is "which it names" says "are in .cache/kills/processes-"
is "and leaves the other's lock" test -e "$repo/.cache/kills/passed.lock"

copy && with judge-right 2 && run
kept=$(records)
rm "$CODES/judge-right"
run
is "a run that was refused keeps its records after one that passed" test -s "$kept/right.json" -a -s "$(passed)/right.json"
fi

# want CODE WHAT TEXT [FILE VALUE]...: one call with those files in $CODES.
want() {
  local code=$1 what=$2 text=$3
  shift 3
  copy
  while (($#)); do with "$1" "$2" && shift 2; done
  run
  is "$what: it ends with $code" ends "$code" "$text"
}
if part verdicts; then
want 1 "the judge's 1 for the right version" "not as wanted: right: the judge ended with 1, want 0" judge-right 1
is "and the other two are run all the same" test "$(calls kills)" = 3
is "and the record stays in its own folder" test -s "$(records)/right.json" -a ! -e "$(passed)"
want 2 "a refused right version" "not as wanted: right: the judge ended with 2, want 0" judge-right 2
for name in rule-1 rule-4; do
  want 1 "a wrong version that passes, $name" "not as wanted: $name: the judge ended with 0, want 1" "judge-$name" 0
  want 2 "a wrong version that is refused, $name" "not as wanted: $name: the judge ended with 2, want 1" "judge-$name" 2
done
want 2 "a judge that ends with another code" "the judge ended with 3" judge-rule-1 3
want 2 "one refused and one not passed" "not as wanted: right: the judge ended with 1" judge-right 1 judge-rule-4 2
is "and the other is named too" says "not as wanted: rule-4: the judge ended with 2"
want 2 "one refused and then one not passed" "not as wanted: right: the judge ended with 2" judge-right 2 judge-rule-4 0
fi

if part broken; then
for name in "${names[@]}"; do
  want 2 "no record of $name" "not as wanted: $name: no record" "kills-$name" 2 "norecord-$name" ""
  is "and nothing is judged for it" test "$(calls verdict)" = 2
done
want 2 "a program that kills fails and leaves a record" "no record: the program that kills ended with 2" kills-right 2
want 2 "a program that kills ends well without a record" "no record: the program that kills ended with 0" norecord-right ""
for name in engine router kills verdict; do
  want 2 "a build of cmd/$name that fails" "building cmd/$name failed" go "$name"
  is "and starts nothing, and leaves no temporary folder" test "$(calls kills)" = 0 -a -z "$(ls -A "$tmp/t")"
done
want 0 "a program that leaves something running" "kills: passed" leaves-rule-4 ""
is "which is ended" all_gone

fi

if part calls; then
# An unset variable ends a script with 0 in the bash of macOS. "exit 0" stands for it: every bash knows that.
copy
sed 's/^trap leave EXIT$/&; exit 0/' "$here/scripts/kills.sh" >"$repo/scripts/kills.sh"
call processes
is "a script that stops half way is no pass" test "$status" = 2
for words in "" "processes more" "processes right" "pods half" "pods right wrong"; do
  copy
  # shellcheck disable=SC2086 # the words are the arguments
  call $words
  is "called with '$words' it is refused" ends 2 "usage: kills.sh processes | pods [right|wrong]"
  is "and starts nothing" test "$(grep -c . "$CALLS")" = 0
done
copy
GOMAXPROCS=1 GOFLAGS=-race GOOS=plan9 GOARCH=386 GOTMPDIR=$tmp/codes CGO_ENABLED=1 run
is "settings from outside do not reach the build" test \
  "$(grep -cE '^(GOMAXPROCS|GOFLAGS|GOOS|GOARCH|GOTMPDIR)=|^CGO_ENABLED=1' "$CODES/goenv")" = 0
is "which is told to read no settings file and to use no C" test \
  "$(grep -cxE 'GOENV=off|CGO_ENABLED=0' "$CODES/goenv")" = 8
# Started with bash and not through "env" in its first line, as in together-test.sh.
copy && status=0 && { TMPDIR=$tmp/t bash "$repo/scripts/kills.sh" processes >&- 2>"$tmp/out" || status=$?; }
is "with standard output closed it ends with 2" ends 2 "writing to standard output failed"

fi

if part signals; then
# A signal in the middle, while the second run is on. Job control, because a shell without it starts a
# program in the background with Ctrl-C ignored.
for stopped in "INT ends" "TERM ends" "HUP ends" "TERM deaf"; do
  read -r signal kind <<<"$stopped"
  copy && with hang-rule-1 "$kind" && mkfifo "$CODES/ready" && exec 9<>"$CODES/ready"
  set -m
  TMPDIR=$tmp/t "$repo/scripts/kills.sh" processes >"$tmp/out" 2>&1 &
  script=$!
  set +m
  is "the second run is reached" read -r -t 60 -u 9
  kill -"$signal" "$script"
  status=0 && { wait "$script" || status=$?; }
  is "stopped with $signal, a program that $kind: it ends with 2" test "$status" = 2
  is "and nothing goes on running" all_gone
  is "and no temporary folder stays" no_temporary
  is "and no run comes after it" test "$(calls kills)" = 2
  is "without waiting for the program to end by itself" test ! -e "$CODES/ran-out"
  exec 9>&-
done

fi

# shellcheck source=scripts/kills-test-pods.sh
. "$here/scripts/kills-test-pods.sh"

# A name that no part has must not pass.
((parts)) || { echo "FAIL    there is no part '$only'"; failed=1; }
ended=1
exit "$failed"
