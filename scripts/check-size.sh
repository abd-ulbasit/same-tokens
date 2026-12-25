#!/usr/bin/env bash
# Counts the lines of the engine: every line, comments and empty ones too, of the Go
# files that are not tests, in every package of ours that cmd/engine is built from,
# and in internal/wire and internal/serve as soon as their folders are there.
# Why: the engine stays small enough to read. Design of milestone 4, "The size of the engine".
# What would go wrong if it were wrong: a file or a package would go uncounted, and
# the engine would grow past the limit with nobody told.
# Usage: check-size.sh [module folder]. It ends with 0 up to 3,000 lines, with 1 above,
# and with 2 when it could not count.
# What it cannot see: lines pressed together. That is for the reviewer.
set -euo pipefail
# With CDPATH set, cd could go to another folder of the same name.
CDPATH='' cd "${1:-$(dirname "$0")/..}"
limit=3000

die() {
  echo "check-size: $*" >&2
  exit 2
}

# Settings of the caller must not change which packages and files go list names.
export GOENV=off GOWORK=off GOPROXY=off GO111MODULE=on CGO_ENABLED=0 GOOS=linux GOARCH=amd64
unset GOFLAGS GOEXPERIMENT

module=$(go list -m) || die "reading the module name in $PWD"
roots=(./cmd/engine)
for p in internal/wire internal/serve; do
  [ ! -e "$p" ] || roots+=("./$p")
done

# Path, folder, is it of our module, files left out here, number of embed patterns.
format='{{if not .Standard}}{{.ImportPath}}|{{.Dir}}|{{with .Module}}{{.Main}}{{end}}|'
format+='{{range .IgnoredGoFiles}}{{.}} {{end}}|{{len .EmbedPatterns}}{{end}}'
used=$(go list -deps -f "$format" "${roots[@]}") || die "go list failed for ${roots[*]}"

total=0 table=''
while IFS='|' read -r path dir ours left embeds; do
  [ -n "$path" ] || continue
  [ "$ours" = true ] || die "$path is not of our module: its lines would not be counted"
  name=${path#"$module"/}
  # What such a file imports is not in the list. Tests are not counted anyway.
  for f in $left; do
    [[ $f == *_test.go ]] || die "$name has files that are left out here: $f"
  done
  [ "$embeds" = 0 ] || die "$name embeds files, whose lines would not be counted"

  files=()
  for f in "$dir"/*; do
    case $f in
      *_test.go) ;;
      *.go) files+=("$f") ;;
      # Assembly, C or a built object would be program that is not counted.
      *) [ -d "$f" ] || die "$f is not a Go file: its lines would not be counted" ;;
    esac
  done
  [ ${#files[@]} -gt 0 ] || die "$name holds no Go file to count"
  # Not wc -l, which misses a last line that has no newline.
  lines=$(awk 'END { print NR }' "${files[@]}") || die "counting the lines of $name"
  total=$((total + lines))
  table+=$(printf '%7d  %s' "$lines" "$name")$'\n'
done <<<"$used"
[ "$total" -gt 0 ] || die "go list names no package of ours for ${roots[*]}"

printf '%s' "$table"
if [ "$total" -gt "$limit" ]; then
  echo "check-size: engine size: $total of $limit lines, $((total - limit)) too many" >&2
  exit 1
fi
echo "ok      engine size: $total of $limit lines, room for $((limit - total))"
