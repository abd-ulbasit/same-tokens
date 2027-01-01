#!/usr/bin/env bash
# Runs plant.sh on a small made-up module, and checks the line and the exit code of
# every way a plant can end. No model, no network.
# Usage: plant-test.sh [PART], all parts without it: a plant needs only the part that
# catches it. "one" is here; the parts about several plants at once, which need no Go,
# are in plant-test-atonce.sh, and "parts", about PLANTS_PART, is in plant-test-parts.sh.
# What would go wrong if it were wrong: a plant that no test catches could pass for
# caught, and the tests would look stronger than they are.
# shellcheck disable=SC2016,SC2329 # plants keep their $NAMES for later; checks are passed to "is" by name
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
only=${1:-}
case $only in
  '' | one | values | workers | results | signals | parts) ;;
  # A name that no part has must not pass.
  *) echo "FAIL    there is no part '$only'" && exit 1 ;;
esac
part() { [[ -z $only || $only == "$1" ]]; }

tmp=$(mktemp -d)
trap '[[ $? == 0 ]] || ended=1; rm -rf "$tmp"; [[ ${ended-} ]] || exit 1' EXIT
repo=$tmp/repo failed=0 status=0
mkdir -p "$repo/scripts" "$repo/a" "$repo/b" "$repo/c" "$repo/cmd/tool" "$repo/.cache" "$tmp/own" "$tmp/outside"
cp "$here/plant.sh" "$here/plant-workers.sh" "$repo/scripts/"
export TMPDIR=$tmp/own SEEN=$tmp/seen # plant.sh must leave the first empty; run commands write to the second
unset PLANTS_AT_ONCE PLANTS_PART      # all plants, one at a time, until a check says otherwise

printf 'module sample\n\ngo 1.26\n' >"$repo/go.mod"
printf 'package a\n\nfunc Over(n int) bool {\n\treturn n >= 5\n}\n\nfunc Sum(n int) int {\n\tn += 2\n\tn += 3\n\treturn n\n}\n\nfunc Unused() int { return 7 }\n' >"$repo/a/a.go"
printf 'package a\n\nimport (\n\t"os/exec"\n\t"testing"\n)\n\nfunc TestOver(t *testing.T) {\n\tif !Over(5) || Over(4) {\n\t\tt.Fatal("wrong")\n\t}\n}\n\nfunc TestSum(t *testing.T) {\n\tif Sum(0) != 5 {\n\t\tt.Fatal("wrong")\n\t}\n}\n\nfunc TestTool(t *testing.T) {\n\tif err := exec.Command("go", "run", "../cmd/tool").Run(); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n' >"$repo/a/a_test.go"
printf 'package main\n\nfunc main() {}\n' >"$repo/cmd/tool/main.go"
# TestSumEdge: a name that starts like another. Package b uses a; package c looks at its time limit.
printf 'package a\n\nimport "testing"\n\nfunc TestSumEdge(t *testing.T) {\n\tif Sum(1) != 6 {\n\t\tt.Fatal("wrong")\n\t}\n}\n' >"$repo/a/edge_test.go"
printf 'package b\n\nimport "sample/a"\n\nfunc Under(n int) bool { return !a.Over(n) }\n' >"$repo/b/b.go"
printf 'package b\n\nimport "testing"\n\nfunc TestUnder(t *testing.T) {\n\tif !Under(1) {\n\t\tt.Fatal("wrong")\n\t}\n}\n' >"$repo/b/b_test.go"
printf 'package c\n\nconst N = 1\n' >"$repo/c/c.go"
printf 'package c\n\nimport (\n\t"flag"\n\t"testing"\n)\n\nfunc TestLimit(t *testing.T) {\n\tif limit := flag.Lookup("test.timeout").Value.String(); limit != "1m0s" {\n\t\tt.Fatal("no limit of a minute: " + limit)\n\t}\n\tif N != 1 {\n\t\tt.Fatal("changed")\n\t}\n}\n' >"$repo/c/c_test.go"
echo right >"$repo/word.txt"
printf 'right\0\n' >"$repo/zero.bin"
echo right >"$tmp/outside/far.txt"
ln -s "$tmp/outside/far.txt" "$repo/link.txt"
ln -s "$tmp/outside" "$repo/linked"
printf '.cache/\nignored\n' >"$repo/.gitignore"
touch "$repo/ignored" "$repo/.cache/big" && ln -s "$tmp/outside" "$repo/.cache/link"
touch "$repo/gone" "$repo/tracked"
git -C "$repo" init -q
git -C "$repo" add go.mod a b c cmd word.txt zero.bin link.txt linked .gitignore gone tracked
rm "$repo/gone" # tracked, and removed by hand: it cannot be copied
touch "$repo/new-file"

is() { # is MEANING command...
  local meaning=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "pass    $meaning"; else
    echo "FAIL    $meaning"
    sed 's/^/        /' "$tmp/out"
    failed=1
  fi
}
run() {
  status=0
  "$repo/scripts/plant.sh" "$@" >"$tmp/all" 2>&1 || status=$?
  # A line that bash itself prints now and then on a Mac, see "set -m" in plant.sh.
  grep -v ': child setpgid (.*Operation not permitted$' "$tmp/all" >"$tmp/out" || :
}
line() { grep -qxF -- "$1" "$tmp/out"; }
empty() { [[ -z $(ls -A "$1") ]]; }
plant() { printf '%s\n' "${@:2}" >"$repo/plants/$1.txt"; } # plant NAME LINE...

if part one; then
run
is "no folder plants/: it says so and passes" test "$status $(cat "$tmp/out")" = \
  "0 NOTE    no plants in plants/ yet: nothing was planted"
mkdir "$repo/plants"
run
is "an empty folder plants/: the same" test "$status $(cat "$tmp/out")" = \
  "0 NOTE    no plants in plants/ yet: nothing was planted"

names=() wants=()
# case_of NAME WANT LINE...: a plant, and what its line must say after "plant NAME: ".
case_of() {
  names+=("$1") wants+=("$2")
  plant "$1" "${@:3}"
}
f='file: a/a.go' o='old: n >= 5' n='new: n > 5' r='run: go test ./a' s='says: --- FAIL: TestOver'
# The command notes that it ran, and where Go keeps what it builds.
counted='run: echo "$GOCACHE" >>"$SEEN" && go test ./a'
passes="the command passes with the change: the mistake was not caught"
vet="go vet fails: the change does not compile, or vet objects to it"

case_of caught caught "# a comment" "" "$f" "$o" "$n" "$counted" "$s"
# The same line again: it is there only if the change before was put back.
case_of caught-again caught "$f" "$o" "$n" "$counted" "$s"
case_of block caught "$f" 'old:' $'|\tn += 2' $'|\tn += 3' 'new:' $'|\tn += 3' "$r" 'says: --- FAIL: TestSum'
case_of deleted-line caught "$f" 'old:' $'|\tn += 2' '|' 'new:' "$r" 'says: --- FAIL: TestSum'
sed 's/n >= 5/n > 5/' "$repo/a/a.go" >"$repo/plants/strict.whole"
case_of whole caught "$f" 'whole: plants/strict.whole' "$r" "$s"
case_of not-go caught 'file: word.txt' 'old: right' 'new: wrong' 'run: grep right word.txt || { echo not right; false; }' 'says: not right'
# Its test starts a command. Go would keep the "ok" from before the change.
case_of through-a-command caught 'file: cmd/tool/main.go' 'old: main() {}' 'new: main() { panic(1) }' "$r" 'says: --- FAIL: TestTool'
# Backslashes, & and * are text like any other.
case_of odd-letters caught 'file: a/a_test.go' 'old: if !Over(5) || Over(4) {' 'new: if !Over(4) || Over(4) { // a\\nb & * \\1' "$r" "$s"
# What the copy holds: tracked and new files, neither ignored ones nor .cache.
case_of copy caught 'file: word.txt' 'old: right' 'new: wrong' \
  'run: test -f tracked && test -f new-file && test ! -e ignored && test ! -e .cache && test ! -e gone && touch left && grep right word.txt || { echo not right; false; }' 'says: not right'
case_of clean-copy caught 'file: word.txt' 'old: right' 'new: wrong' \
  'run: test ! -e left && grep right word.txt || { echo not right; false; }' 'says: not right'

case_of survives "$passes" "$f" 'old: return 7' 'new: return 8' "$counted" "$s"
case_of no-compile "$vet" "$f" 'old: n >= 5' 'new: n >= missing' "$r" "$s"
case_of missing "the old text is not in a/a.go" "$f" 'old: n >= 6' "$n" "$r" "$s"
case_of twice "the old text is more than once in a/a.go" "$f" 'old: n += ' 'new: n -= ' "$r" "$s"
echo aaa >"$repo/plants/aaa.whole"
case_of overlapping "the old text is more than once in plants/aaa.whole" 'file: plants/aaa.whole' 'old: aa' 'new: b' 'run: true' "$s"
case_of other-words "the command fails, but its output does not say: --- FAIL: TestSum" "$f" "$o" "$n" "$r" 'says: --- FAIL: TestSum'
case_of red-before "the command fails already without the change: echo broken; false" "$f" "$o" "$n" 'run: echo broken; false' 'says: broken'
case_of red-before-again "the command fails already without the change: echo broken; false" "$f" "$o" "$n" 'run: echo broken; false' 'says: broken'

# Each of these once passed for caught.
other="the command fails, but its output does not say:"
case_of longer-name "$other --- FAIL: TestSum" "$f" $'old: n += 3' 'new: n = 5' "$r" 'says: --- FAIL: TestSum'
case_of longer-name-without-dashes "$other FAIL: TestSum" "$f" $'old: n += 3' 'new: n = 5' "$r" 'says: FAIL: TestSum'
subtest='run: grep -q right word.txt || { echo "    --- FAIL: TestSum/oneEdge (0.00s)"; false; }'
case_of longer-subtest "$other     --- FAIL: TestSum/one" 'file: word.txt' 'old: right' 'new: wrong' "$subtest" 'says:     --- FAIL: TestSum/one'
case_of other-package "$vet" "$f" 'old: Over(n int)' 'new: Over(n int8)' 'run: go test ./b' 'says: FAIL'
v='run: go test -v ./a'
already="the output without the change already says:"
case_of said-before "$already TestOver" "$f" "$o" "$n" "$v" 'says: TestOver'
case_of said-only-after caught "$f" "$o" "$n" "$v" "$s"
case_of said-before-too "$already === RUN" "$f" "$o" "$n" "$v" 'says: === RUN'
case_of zero-byte "zero.bin holds a zero byte: a change would not keep it" 'file: zero.bin' 'old: right' 'new: wrong' 'run: true' "$s"
case_of temporary "$passes" 'file: word.txt' 'old: right' 'new: wrong' 'run: mkdir "$TMPDIR/once" || { echo left behind; false; }' 'says: left behind'
case_of link "'link.txt' goes through a link" 'file: link.txt' 'old: right' 'new: wrong' 'run: true' "$s"
case_of linked-folder "'linked/far.txt' goes through a link" 'file: linked/far.txt' 'old: right' 'new: wrong' 'run: true' "$s"
case_of time-limit caught 'file: c/c.go' 'old: N = 1' 'new: N = 2' 'run: go test ./c' 'says: --- FAIL: TestLimit'
case_of no-pattern "$other [1.5]" 'file: word.txt' 'old: right' 'new: wrong' 'run: grep -q right word.txt || { echo got 1; false; }' 'says: [1.5]'

case_of unknown "line 6: unknown line: sais: x" "$f" "$o" "$n" "$r" "$s" 'sais: x'
case_of doubled "line 6: 'run:' is there twice" "$f" "$o" "$n" "$r" "$s" "$r"
case_of no-file "no line 'file:'" "$o" "$n" "$r" "$s"
case_of no-old "no line 'old:'" "$f" "$n" "$r" "$s"
case_of no-new "no line 'new:'" "$f" "$o" "$r" "$s"
case_of no-run "no line 'run:'" "$f" "$o" "$n" "$s"
case_of no-says "no line 'says:'" "$f" "$o" "$n" "$r"
case_of empty-value "line 5: write 'says: TEXT'" "$f" "$o" "$n" "$r" 'says: '
case_of no-space "line 1: write 'file: TEXT'" 'file:a/a.go' "$o" "$n" "$r" "$s"
case_of empty-old "the old text is empty" "$f" 'old:' "$n" "$r" "$s"
case_of stray-bar "line 3: a | line belongs right under 'old:' or 'new:'" "$f" "$o" '|more' "$n" "$r" "$s"
case_of bar-after-gap "line 4: a | line belongs right under 'old:' or 'new:'" "$f" 'old:' '' '|x' "$n" "$r" "$s"
case_of both "'whole:' stands in place of 'old:' and 'new:', not beside them" "$f" "$o" 'whole: plants/strict.whole' "$r" "$s"
case_of outside "'../repo/word.txt' is not a path inside the repository" 'file: ../repo/word.txt' "$o" "$n" 'run: true' "$s"
case_of absolute "'$repo/word.txt' is not a path inside the repository" "file: $repo/word.txt" "$o" "$n" 'run: true' "$s"
case_of whole-outside "'/dev/null' is not a path inside the repository" "$f" 'whole: /dev/null' 'run: true' "$s"
case_of not-there "a/b.go is not a file of the source" 'file: a/b.go' "$o" "$n" 'run: true' "$s"
case_of no-whole "plants/none.whole is not a file of the source" "$f" 'whole: plants/none.whole' 'run: true' "$s"

cp -R "$repo" "$tmp/before"
# -p=1 here and below: go prints the errors of several packages in the order they end.
GOFLAGS="${GOFLAGS:-} -p=1" run
cp "$tmp/out" "$tmp/one-at-a-time"
is "a plant that is not caught ends the whole run with 1" test "$status" = 1
for i in "${!names[@]}"; do
  want="FAIL    plant ${names[i]}: ${wants[i]}"
  [[ ${wants[i]} != caught ]] || want="ok      plant ${names[i]}: caught"
  is "${names[i]}: ${wants[i]}" line "$want"
done
caught=$(printf '%s\n' "${wants[@]}" | grep -cxF caught)
is "one line for each plant" test "$(grep -cE '^(ok|FAIL) +plant ' "$tmp/out")" = "${#names[@]}"
is "the last line counts them" test "$(tail -n 1 "$tmp/out")" = \
  "plant: $((${#names[@]} - caught)) of ${#names[@]} plants were not caught"
is "a failure shows what the command said" line "        broken"
# caught, caught-again and survives share a command: once without a change, then once each.
is "a command is tried without a change once" test "$(grep -c . "$SEEN")" = 4
is "all build into one cache of their own" test "$(sort -u "$SEEN" | grep -c "^$tmp/own/plant\..*/cache\$")" = 1
is "which is removed at the end, with everything else" empty "$tmp/own"
is "the source is as it was" diff -r "$repo" "$tmp/before"
is "and so is what its links lead to" test "$(cat "$tmp/outside/far.txt")" = right

# Times and the names of temporary folders differ from run to run. All else must not.
# The bash of Linux warns about the zero byte of one plant by itself, at once and so not
# in the order of the plants. What plant.sh says about that plant is compared.
same() { sed -E '/warning: command substitution: ignored null byte/d; s/[0-9]+\.[0-9]+s/Ns/g; s/plant\.[A-Za-z0-9]{6}/plant.X/g; s#/w[0-9]+/#/wN/#g' "$1"; }
GOFLAGS="${GOFLAGS:-} -p=1" PLANTS_AT_ONCE=4 run
is "four at once end as one at a time does" test "$status" = 1
differs=0
diff <(same "$tmp/one-at-a-time") <(same "$tmp/out") >"$tmp/differ" || differs=$?
cp "$tmp/differ" "$tmp/out" # shown when the check fails
is "and print the same, line for line" test "$differs" = 0

run not-go # a plant without Go: a second cache would cost this test half a minute
is "a name runs that plant alone, and ends with 0" test "$status $(cat "$tmp/out")" = "0 ok      plant not-go: caught"
run nothing
is "an unknown name ends with 2" test "$status $(cat "$tmp/out")" = \
  "2 plant: there is no plant 'nothing': no file plants/nothing.txt"
run not-go not-go
is "two names end with 2" test "$status $(cat "$tmp/out")" = "2 plant: usage: plant.sh [NAME]"
touch "$repo/plants/forgotten.text"
run
is "a file in plants/ that would be passed over ends with 2" test "$status $(cat "$tmp/out")" = \
  "2 plant: plants/forgotten.text: plants/ holds only NAME.txt and NAME.whole"
rm "$repo/plants/forgotten.text"

# signalled SIGNAL: sends it, as Ctrl-C does, to the script and all it started, while a changed copy is in use.
mkfifo "$tmp/up"
plant waits 'file: word.txt' 'old: right' 'new: wrong' \
  'run: grep -q right word.txt || { echo >"$UP"; exec sleep 60; }' 'says: x'
export UP=$tmp/up
exec 9<>"$UP"
for signal in INT:130 TERM:143 HUP:129; do
  want=${signal#*:} signal=${signal%:*}
  # A signal ignored when this test started (INT in a background job, HUP under nohup) cannot be tried.
  [[ -n $(bash -c "trap : $signal; trap -p $signal") ]] || { echo "SKIP    $signal is ignored here"; continue; }
  set -m # a group of its own
  "$repo/scripts/plant.sh" waits >"$tmp/out" 2>&1 &
  script=$!
  set +m
  up=no
  ! read -r -t 600 -u 9 || up=yes
  kill "-$signal" -- "-$script"
  status=0 && wait "$script" || status=$?
  is "$signal ends it with $want" test "$up $status" = "yes $want"
  is "$signal leaves no temporary folder" empty "$tmp/own"
done
fi

# shellcheck source=scripts/plant-test-atonce.sh
. "$here/plant-test-atonce.sh"
# shellcheck source=scripts/plant-test-parts.sh
. "$here/plant-test-parts.sh"

[ "$failed" -eq 0 ] && echo "ok      plants are judged as they should be"
ended=1
exit "$failed"
