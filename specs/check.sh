#!/usr/bin/env bash
# Check the two models, blocks.qnt and rescue.qnt: the promise holds, every planted break is caught, and the
# interesting case is reachable. Also: each map, every state and step of a model as text, is what the model
# gives. See README.md.
# Usage: specs/check.sh               all of it
#        specs/check.sh NAME          one break, and print the shortest story that goes wrong
#        specs/check.sh MODEL NAME    the same, to say which model, for a NAME both have: rescue intact
#        specs/check.sh --write-map   on purpose only: replace blocks.map and rescue.map
# Needs: Java 21 or newer and Node 20 or newer, and Go for the map. The first run downloads the checker (about 240 MB).
set -euo pipefail
cd "$(dirname "$0")"

MODELS=(blocks rescue)

# use MODEL: says what the checks below look at.
use() {
  SPEC=$1 MAP=$1.map
  case $1 in
    blocks) PROMISE=readsOwnPrefix REACHABLE=neverSharedAndReused BREAKS=(still_free too_early keeps_label) ;;
    rescue) PROMISE=alwaysABeginning REACHABLE=neverHandedOverTwice
      BREAKS=(counts_again forgets_last trusts_engine hears_old takes_half) ;;
    *) echo "there is no model '$1'" >&2 && exit 2 ;;
  esac
}

# The checker is compiled for Java 21. An older one fails with an error that looks like a broken model.
java=$(java -version 2>&1 | sed -n 's/.* version "\([0-9]*\).*/\1/p') || java=
[ "${java:-0}" -ge 21 ] || { echo "Java 21 or newer is needed. On a Mac: export PATH=/opt/homebrew/opt/openjdk/bin:\$PATH" >&2; exit 2; }
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --silent
out=$(mktemp -d)
trap '[[ $? == 0 ]] || ended=1; rm -rf "$out" _apalache-out blocks.map.new rescue.map.new; [[ ${ended-} ]] || exit 1' EXIT
port=$((20000 + $$ % 20000)) # the checker talks to a helper on this port; two runs must not share one
echo '{"maxHeap": "-Xmx1G"}' >"$out/tlc.json" # quint's own default is 8 GB, too much for a small machine

# quint runs the checker it downloads without checking it, so fetch and check it here first.
APALACHE=0.62.4 # the version quint 0.35.1 asks for; change both together
SHA256=8ac8488422c30d552735bae11b92a2d014d8e02e8608702acc08f9a2d8a9abb2
dist=${QUINT_HOME:-$HOME/.quint}/apalache-dist-$APALACHE
if [ ! -d "$dist/apalache" ]; then
  curl -fsSL -o "$out/apalache.tgz" "https://github.com/apalache-mc/apalache/releases/download/v$APALACHE/apalache.tgz"
  echo "$SHA256  $out/apalache.tgz" | shasum -a 256 -c - >/dev/null
  mkdir -p "$dist" && tar -xzf "$out/apalache.tgz" -C "$dist"
fi

# verify MODULE INVARIANT: prints "holds" or "broken"; anything else is an error in the tool or the model.
verify() {
  JVM_ARGS=-Xmx2G npx --no-install quint verify "$SPEC.qnt" --main="$1" --invariant="$2" --backend=tlc \
    --tlc-config="$out/tlc.json" --server-endpoint="localhost:$port" >"$out/log" 2>&1 || true
  if grep -q '\[ok\]' "$out/log"; then echo holds
  elif grep -q '\[violation\]' "$out/log"; then echo broken
  else cat "$out/log" >&2; exit 2; fi
}

# story MODULE: each step from the last check, with only what it changed.
story() {
  sed -n '/^State 1:/,/states generated/p' "$out/log" | sed "s/$1_${SPEC}_//g; s/ |-> /: /g" | awk '
    /^State/ { n++; sub(/^State [0-9]+: </, ""); sub(/ line .*/, ""); if (n > 1) printf "%d. %s\n", n - 1, $0; next }
    /^\/\\/ { name = $2; if (n > 1 && was[name] != $0) print "      " substr($0, 4); was[name] = $0 }'
}

# make_map FILE: writes the map of the unbroken model to FILE. Quint turns the model into the language of TLC,
# a second checker that comes in the same jar and can write down every step it took. storymap turns that into text.
# Each model has a folder of its own for what is made on the way, so that neither can be given the other's.
make_map() {
  command -v go >/dev/null || { echo "Go is needed to make $MAP." >&2; return 1; }
  local work=$out/$SPEC
  mkdir -p "$work"
  JVM_ARGS=-Xmx2G npx --no-install quint compile "$SPEC.qnt" --main=intact --target=tlaplus --invariant="$PROMISE" \
    --server-endpoint="localhost:$port" >"$work/compiled" 2>"$out/log" || { cat "$work/compiled" "$out/log" >&2; return 1; }
  sed -n '/ MODULE /,$p' "$work/compiled" >"$work/intact.tla" # quint prints other lines before the module
  printf 'INIT q_init\nNEXT q_step\nINVARIANT q_inv\n' >"$work/intact.cfg"
  # -deadlock: a state without a next step is not an error here. One worker, so that every run does the same.
  (cd "$work" && java -Xmx1G -cp "$dist/apalache/lib/apalache.jar" tlc2.TLC -deadlock -workers 1 \
    -dump dot,actionlabels map intact >log 2>&1) || { cat "$work/log" >&2; return 1; }
  # With TLC's log: storymap counts the dump against what TLC says it did.
  go run ../internal/tools/storymap "$SPEC.qnt" "$work/map.dot" "$work/log" >"$1"
}

# The first line of the map names the model it was made from. The rest is compared by making the map again.
check_map() {
  local sum
  sum=$(shasum -a 256 "$SPEC.qnt" | cut -d' ' -f1) || return 1
  if [ "$(head -n 1 "$MAP")" != "$SPEC.qnt $sum" ]; then
    echo "WRONG   $MAP was not made from this $SPEC.qnt. To keep the change of the model, run: make specs-write"
    return 1
  fi
  make_map "$out/$MAP" || { echo "WRONG   $MAP could not be made again"; return 1; }
  if ! cmp -s "$out/$MAP" "$MAP"; then
    echo "WRONG   $MAP is not what the model gives: changed by hand, or made by another storymap. Run: make specs-write"
    return 1
  fi
  echo "ok      $MAP   is what the model gives"
}

# expect WANTED MODULE INVARIANT MEANING
expect() {
  local got; got=$(verify "$2" "$3")
  printf '%-7s %-13s %s (%s)\n' "$([ "$got" = "$1" ] && echo ok || echo WRONG)" "$2" "$4" "$got"
  [ "$got" = "$1" ]
}

if [ "${1:-}" = --write-map ]; then
  for m in "${MODELS[@]}"; do
    use "$m"
    # Beside the map, so that mv replaces it in one step: the temporary folder can be on another disk.
    make_map "$MAP.new" || exit 2
    mv "$MAP.new" "$MAP"
    echo "wrote specs/$MAP"
  done
  ended=1
  exit 0
fi

if [ $# -gt 0 ]; then
  if [ $# -eq 2 ]; then
    use "$1" && shift
  else
    # The model that has a break of this name. intact is in both: then it is the blocks.
    use blocks
    case $1 in counts_again | forgets_last | trusts_engine | hears_old | takes_half) use rescue ;; esac
  fi
  got=$(verify "$1" "$PROMISE") || exit 2 # a misspelled name is an error, not a pass
  [ "$got" = broken ] || { echo "$1: the promise holds, so there is no story"; ended=1; exit 0; }
  story "$1"
  ended=1
  exit 0
fi

failed=0
for m in "${MODELS[@]}"; do
  use "$m"
  echo "$SPEC.qnt"
  npx --no-install quint typecheck "$SPEC.qnt"
  expect holds intact "$PROMISE" "nothing removed: the promise holds" || failed=1
  grep -oE '[0-9]+ distinct states' "$out/log" | tail -1 | sed 's/^/        checked every reachable state: /'
  expect broken intact "$REACHABLE" "the interesting case is reachable" || failed=1
  for b in "${BREAKS[@]}"; do expect broken "$b" "$PROMISE" "planted break is caught" || failed=1; done
  check_map || failed=1
done
ended=1
exit $failed
