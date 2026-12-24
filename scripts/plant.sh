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
# A plant is these lines, each once:
#   file: path of the file to change, from the top of the repository
#   old: text that is in that file exactly once
#   new: the text that takes its place
#   run: a bash command, run at the top of the copy, that must fail
#   says: text that its output must then hold, such as "--- FAIL: TestName"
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
  echo "plant: $*" >&2
  exit 2
}

[ $# -le 1 ] || die "usage: plant.sh [NAME]"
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
if [ ${#plants[@]} -eq 0 ]; then
  echo "NOTE    no plants in plants/ yet: nothing was planted"
  exit 0
fi

# One folder for the copy, the temporary files and Go's build cache, which all plants
# share. Removed at the end, also after a signal: a build cache is large.
own=$(mktemp -d "${TMPDIR:-/tmp}/plant.XXXXXX")
trap 'rm -rf "$own"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

# What git tracks and new files that are not ignored, as they are on disk now.
git ls-files -z --cached --others --exclude-standard -- . ':(exclude).cache' |
  while IFS= read -r -d '' f; do
    [ ! -e "$f" ] || printf '%s\0' "$f"
  done | tar --null -T - -cf "$own/source.tar" || die "copying the source"

mkdir "$own/tmp"
# -count=1: a test may start a command. When only that command changes, the go command
# would show the "ok" it kept.
export GOCACHE="$own/cache" TMPDIR="$own/tmp" GOFLAGS="${GOFLAGS:-} -count=1"
unset GOTMPDIR

# A new copy each time, so no change and no file left by a command reaches the next one.
fresh_copy() {
  { rm -rf "$own/src" && mkdir "$own/src" && tar -xf "$own/source.tar" -C "$own/src"; } ||
    die "making a copy of the source in $own/src"
}

# try COMMAND: runs it at the top of the copy and keeps what it prints.
try() { (cd "$own/src" && bash -c "$1") >"$own/out" 2>&1 </dev/null; }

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
  case "/$1/" in
    //* | */../*) why="'$1' is not a path inside the repository" && return 1 ;;
  esac
  [ -f "$own/src/$1" ] && [ ! -L "$own/src/$1" ] || { why="$1 is not a file of the source" && return 1; }
}

# change: makes the one change of the plant in the copy.
change() {
  local LC_ALL=C content first last
  inside "$file" || return 1
  if [ -n "$whole" ]; then
    inside "$whole" || return 1
    cp "$own/src/$whole" "$own/src/$file" || die "putting $whole in place of $file"
    return
  fi
  # The x keeps the newlines at the end, which $( ) would drop.
  content=$(cat "$own/src/$file" && printf x) || die "reading $file"
  content=${content%x}
  first=${content%%"$old"*} # what is before the first place
  last=${content%"$old"*}   # what is before the last one
  [ "$first" != "$content" ] || { why="the old text is not in $file" && return 1; }
  [ "$first" = "$last" ] || { why="the old text is more than once in $file" && return 1; }
  printf '%s' "$first$new${content:${#first}+${#old}}" >"$own/src/$file" || die "writing $file"
}

# A command that fails without any change would count as a catch for every plant.
# Each one is tried on the unchanged copy once.
tried=() results=()
passes_unchanged() {
  local i result=0
  for ((i = 0; i < ${#tried[@]}; i++)); do
    [ "${tried[i]}" = "$run" ] || continue
    cp "$own/unchanged-$i" "$own/out"
    return "${results[i]}"
  done
  fresh_copy
  try "$run" || result=1
  cp "$own/out" "$own/unchanged-${#tried[@]}"
  tried+=("$run") results+=("$result")
  return "$result"
}

# caught PLANT: 0 when the command fails as the plant says it must. Else it sets why.
caught() {
  parse "$1" || return 1
  passes_unchanged || { why="the command fails already without the change: $run" && return 1; }
  fresh_copy
  : >"$own/out"
  change || return 1
  # A change that does not compile would fail the command without any test seeing it.
  if [[ $file == *.go ]]; then
    try "go vet ./$(dirname "$file")" ||
      { why="go vet fails: the change does not compile, or vet objects to it" && return 1; }
  fi
  ! try "$run" || { why="the command passes with the change: the mistake was not caught" && return 1; }
  grep -qF -e "$says" "$own/out" || { why="the command fails, but its output does not say: $says" && return 1; }
}

failed=0
for plant in "${plants[@]}"; do
  name=${plant#plants/}
  name=${name%.txt}
  rm -f "$own/out"
  if caught "$plant"; then
    echo "ok      plant $name: caught"
  else
    echo "FAIL    plant $name: $why"
    [ ! -s "$own/out" ] || tail -n 20 "$own/out" | sed 's/^/        /'
    failed=$((failed + 1))
  fi
done
if [ "$failed" -ne 0 ]; then
  echo "plant: $failed of ${#plants[@]} plants were not caught" >&2
  exit 1
fi
