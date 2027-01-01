#!/usr/bin/env bash
# Plants mistakes: for each file plants/NAME.txt it copies the source to a temporary
# folder, changes one place there, and runs a command that must then fail.
# Why: a test counts only after it has failed. This shows again, on every run, that
# the named test still catches its mistake.
# What would go wrong if it were wrong: a mistake that no test catches could pass for
# caught, and the tests would look stronger than they are.
# Usage: plant.sh [NAME], all plants without it. It ends with 0 when each was caught,
# with 1 when one was not, and with 2 when it could not run.
#
# PLANTS_PART="K/N", 1 <= K <= N <= 16, runs one of N parts, so that N machines can
# share a long run; empty or not set is all. It divides the jobs (see below) of all
# plants, and works only without a NAME. A part with no plant ends with 2: there are
# then more parts than jobs, and who asked for them is wrong.
#
# PLANTS_AT_ONCE, 1 to 16 and 1 without it, is how many workers run plants at once.
# A worker has its own folder for the copy and temporary files; all share the source
# and the build cache. Plants with the same run: line make a job, of at most 8, and a
# free worker takes the next job. The lines are printed in the order of the names.
# What would go wrong then: a plant of a worker that died could stay unjudged under a
# green end, so there must be a result for each plant, or the end is 2. And commands
# that share anything outside their copy, such as a fixed path or port, could disturb
# each other.
# What it cannot see: a test that fails now and then can pass for a catch.
#
# A plant is these lines, each once:
#   file: path of the file to change, from the top of the repository
#   old: text that is in that file exactly once
#   new: the text that takes its place
#   run: a bash command, run at the top of the copy, that must fail
#   says: text that its output must then hold, and must not hold without the change,
#     such as "--- FAIL: TestName". That one is searched for with " (" behind it, so
#     that a longer name does not count. Each go test gets 60 seconds; other commands
#     have no limit.
# In place of old: and new: there can be "whole: PATH", a file of the repository that
# replaces the whole file. Call it plants/NAME.whole, so Go does not build it.
#
# Text of more than one line: write "old:" or "new:" alone, then each line behind a |.
# The | is taken off and the rest is kept as it is, tabs too. The last line gets no
# newline: to take out whole lines, end the old text with an empty | line. "new:"
# with no line under it puts nothing there. Lines starting with # and empty lines are
# passed over. Any other line is an error.
set -euo pipefail
cd "$(dirname "$0")/.."

die() {
  echo "plant: $*" >&2 || : # also when nobody can read it
  exit 2
}

[ $# -le 1 ] || die "usage: plant.sh [NAME]"
at_once=${PLANTS_AT_ONCE-1}
case $at_once in
  [1-9] | 1[0-6]) ;;
  *) die "PLANTS_AT_ONCE is '$at_once': it must be a whole number from 1 to 16" ;;
esac
part=${PLANTS_PART-}
if [ -n "$part" ]; then
  [ $# -eq 0 ] || die "PLANTS_PART is '$part' and a plant is named: a part is of all plants"
  [[ $part =~ ^([1-9]|1[0-6])/([1-9]|1[0-6])$ ]] && [ "${BASH_REMATCH[1]}" -le "${BASH_REMATCH[2]}" ] ||
    die "PLANTS_PART is '$part': it must be K/N with 1 <= K <= N <= 16"
fi
# A plant may run plant.sh or make itself. Neither may see which part this is.
unset PLANTS_PART MAKEFLAGS MAKEOVERRIDES MFLAGS
# shellcheck source=scripts/plant-workers.sh
. scripts/plant-workers.sh
plants=()
if [ $# -eq 1 ]; then
  [ -f "plants/$1.txt" ] || die "there is no plant '$1': no file plants/$1.txt"
  plants=("plants/$1.txt")
else
  for f in plants/*; do
    case $f in
      'plants/*') ;; # there is nothing
      *.txt) plants+=("$f") ;;
      *.whole) ;;
      # A plant under a name we do not look for would never run.
      *) die "$f: plants/ holds only NAME.txt and NAME.whole" ;;
    esac
  done
fi
if [ -n "$part" ]; then
  all=${#plants[@]} chosen=()
  [ "$all" -eq 0 ] || while IFS= read -r i; do chosen+=("${plants[i]}"); done < <(part_of "$part" "${plants[@]}")
  plants=(${chosen[@]+"${chosen[@]}"})
  [ ${#plants[@]} -gt 0 ] || die "part $part holds no plant: the $all plants make too few jobs for so many parts"
  echo "part ${part%/*} of ${part#*/}: ${#plants[@]} of $all plants" || die "printing the part"
fi
if [ ${#plants[@]} -eq 0 ]; then
  echo "NOTE    no plants in plants/ yet: nothing was planted"
  exit 0
fi

# One folder for the workers' folders and Go's build cache, which all plants share.
# Removed at the end, also after a signal: a build cache is large.
own=$(mktemp -d "${TMPDIR:-/tmp}/plant.XXXXXX")
# A second Ctrl-C must not end this before the folder is gone. jobs -p: a signal can come
# when a worker is running and its number is not in the list yet.
trap '[[ $? == 0 ]] || ended=1; trap "" INT TERM HUP; started+=($(jobs -p)); stop; rm -rf "$own"; [[ ${ended-} ]] || exit 1' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

# What git tracks and new files that are not ignored, as they are on disk now.
git ls-files -z --cached --others --exclude-standard |
  while IFS= read -r -d '' f; do
    [ ! -e "$f" ] || printf '%s\0' "$f"
  done | tar --null -T - -cf "$own/source.tar" || die "copying the source"

# -count=1: a test may start a command. When only that command changes, the go command
# would show the "ok" it kept. -timeout: a change can make a test run for ever.
export GOCACHE="$own/cache" GOFLAGS="${GOFLAGS:-} -count=1 -timeout=60s"
unset GOTMPDIR

# A new copy and temporary folder each time, so no change and no file left by a command
# reaches the next one.
fresh_copy() {
  { rm -rf "$mine/src" "$mine/tmp" && mkdir "$mine/src" "$mine/tmp" && tar -xf "$own/source.tar" -C "$mine/src"; } ||
    die "making a copy of the source in $mine/src"
}

# try COMMAND: runs it at the top of the copy and keeps what it prints.
try() { (cd "$mine/src" && bash -c "$1") >"$mine/out" 2>&1 </dev/null; }

# parse PLANT: sets file, old, new, whole, run and says. On a mistake it sets why.
parse() {
  local line key value n=0 block='' seen=' '
  file='' old='' new='' whole='' run='' says=''
  while IFS= read -r line || [ -n "$line" ]; do
    n=$((n + 1))
    case $line in
      '|'*)
        case $block in
          old) old+=${line#?}$'\n' ;;
          new) new+=${line#?}$'\n' ;;
          *) why="line $n: a | line belongs right under 'old:' or 'new:'" && return 1 ;;
        esac
        ;;
      '' | '#'*) block='' ;;
      file:* | old:* | new:* | whole:* | run:* | says:*)
        key=${line%%:*} value=${line#*:} block=''
        case $seen in *" $key "*) why="line $n: '$key:' is there twice" && return 1 ;; esac
        seen+="$key "
        if [ -z "$value" ] && [[ $key == old || $key == new ]]; then
          block=$key
        elif [[ $value == ' '?* ]]; then
          printf -v "$key" '%s\n' "${value# }"
        else
          why="line $n: write '$key: TEXT'" && return 1
        fi
        ;;
      *) why="line $n: unknown line: $line" && return 1 ;;
    esac
  done <"$1"
  # Every value ends in one newline that is not part of it.
  file=${file%$'\n'} old=${old%$'\n'} new=${new%$'\n'}
  whole=${whole%$'\n'} run=${run%$'\n'} says=${says%$'\n'}

  local needed="file old new run says"
  if [ -n "$whole" ]; then
    needed="file run says"
    case $seen in
      *' old '* | *' new '*) why="'whole:' stands in place of 'old:' and 'new:', not beside them" && return 1 ;;
    esac
  fi
  for key in $needed; do
    case $seen in *" $key "*) ;; *) why="no line '$key:'" && return 1 ;; esac
  done
  [ -n "$whole" ] || [ -n "$old" ] || { why="the old text is empty" && return 1; }
}

# inside PATH: a file of the copy. Anything else could change the real source.
inside() {
  local part=$1
  case "/$1/" in
    //* | */../*) why="'$1' is not a path inside the repository" && return 1 ;;
  esac
  # A link, at the end or on the way, can lead out of the copy.
  while [ "$part" != . ]; do
    [ ! -L "$mine/src/$part" ] || { why="'$1' goes through a link" && return 1; }
    part=$(dirname "$part")
  done
  [ -f "$mine/src/$1" ] || { why="$1 is not a file of the source" && return 1; }
}

# change: makes the one change of the plant in the copy.
change() {
  local LC_ALL=C content first last
  inside "$file" || return 1
  if [ -n "$whole" ]; then
    inside "$whole" || return 1
    cp "$mine/src/$whole" "$mine/src/$file" || die "putting $whole in place of $file"
    return
  fi
  # The x keeps the newlines at the end, which $( ) would drop.
  content=$(cat "$mine/src/$file" && printf x) || die "reading $file"
  content=${content%x}
  # $( ) also drops zero bytes, and then more than the one place would change.
  [ "${#content}" -eq "$(wc -c <"$mine/src/$file")" ] ||
    { why="$file holds a zero byte: a change would not keep it" && return 1; }
  first=${content%%"$old"*} # what is before the first place
  last=${content%"$old"*}   # what is before the last one
  [ "$first" != "$content" ] || { why="the old text is not in $file" && return 1; }
  [ "$first" = "$last" ] || { why="the old text is more than once in $file" && return 1; }
  printf '%s' "$first$new${content:${#first}+${#old}}" >"$mine/src/$file" || die "writing $file"
}

# A command that fails without any change would count as a catch for every plant.
# Each one is tried on the unchanged copy once.
tried=() results=()
passes_unchanged() {
  local i result=0
  for ((i = 0; i < ${#tried[@]}; i++)); do
    [ "${tried[i]}" = "$run" ] || continue
    cp "$mine/unchanged-$i" "$mine/out"
    return "${results[i]}"
  done
  fresh_copy
  try "$run" || result=1
  cp "$mine/out" "$mine/unchanged-${#tried[@]}"
  tried+=("$run") results+=("$result")
  return "$result"
}

# caught PLANT: 0 when the command fails as the plant says it must. Else it sets why.
caught() {
  local text
  parse "$1" || return 1
  # "--- FAIL: TestOver" must not be found in "--- FAIL: TestOverEdge (0.00s)", nor may
  # "FAIL: TestOver", nor the indented line of a subtest.
  text=$says
  [[ $says != *'FAIL: '* || ${says##*FAIL: } == *' '* ]] || text="$says ("
  passes_unchanged || { why="the command fails already without the change: $run" && return 1; }
  ! grep -qF -e "$text" "$mine/out" || { why="the output without the change already says: $says" && return 1; }
  fresh_copy
  : >"$mine/out"
  change || return 1
  # A change that does not compile would fail the command without any test seeing it.
  if [[ $file == *.go ]]; then
    # Every package: the change can break one that uses the changed one.
    try "go vet ./..." ||
      { why="go vet fails: the change does not compile, or vet objects to it" && return 1; }
  fi
  ! try "$run" || { why="the command passes with the change: the mistake was not caught" && return 1; }
  grep -qF -e "$text" "$mine/out" || { why="the command fails, but its output does not say: $says" && return 1; }
}

# report PLANT: judges it and prints its line, and what the command said if it failed.
report() {
  local name=${1#plants/} ok
  name=${name%.txt}
  rm -f "$mine/out"
  # Judged before the file is opened: a redirect of "if" holds for its condition too.
  ok=yes
  caught "$1" || ok=no
  if [ $ok = yes ]; then
    echo "ok      plant $name: caught"
  else
    echo "FAIL    plant $name: $why" &&
      { [ ! -s "$mine/out" ] || tail -n 20 "$mine/out" | sed 's/^/        /'; }
  fi >"$mine/lines" || die "writing the result of plant $name"
}

jobs=()
while IFS= read -r job; do jobs+=("$job"); done < <(jobs_of "${plants[@]}")
mkdir "$own/results" || die "making the folder $own/results"
# A group of its own for each worker and for the one that prints, so that stop reaches
# all they started. Ctrl-C then reaches only this script, which stops them.
# On a Mac bash can print "child setpgid ... Operation not permitted" here, which means
# nothing: bash and the new process both ask for the group, and when they do it at the same
# moment macOS refuses one of the two. The group is there all the same.
set -m
for ((k = 1; k <= at_once; k++)); do
  work "$k" </dev/null &
  started+=($!)
done
show </dev/null &
started+=($!)
set +m
# From here on only "wait": it ends at once when a signal comes. A loop here that looked
# again and again with $( ) and sleep lost a Ctrl-C now and then, or stumbled over it. The
# short time before, until all is started, can still lose one.
broken=0
for pid in "${started[@]:0:at_once}"; do
  wait "$pid" || broken=$?
done
: >"$own/all-done" || die "making the file $own/all-done"
wait "${started[at_once]}" || die "printing the results"

# Count at the end: whatever happened to a worker, each plant has its result or not.
failed=0 missing=0
for i in "${!plants[@]}"; do
  if [ ! -f "$own/results/$i" ]; then
    echo "plant: no result for ${plants[i]}" >&2
    missing=$((missing + 1))
    continue
  fi
  read -r verdict _ <"$own/results/$i" || die "reading the result of ${plants[i]}"
  [ "$verdict" = ok ] || failed=$((failed + 1))
done
[ "$missing" -eq 0 ] || die "$missing of ${#plants[@]} plants have no result"
[ "$broken" -eq 0 ] || die "a worker ended with $broken"
if [ "$failed" -ne 0 ]; then
  echo "plant: $failed of ${#plants[@]} plants were not caught" >&2
  exit 1
fi
ended=1
