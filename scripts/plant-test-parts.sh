# shellcheck shell=bash
# shellcheck disable=SC2012,SC2016,SC2154 # plants keep their $NAMES for later; names come from plant-test.sh
# The checks of PLANTS_PART. plant-test.sh reads this file after plant-test-atonce.sh,
# and gives it the made-up module, "is", "run", "line", "plant", "anew" and "quick".
# What would go wrong if it were wrong: GitHub runs the plants in parts, so a plant
# could be in no part and be judged by nobody, with every part green.

# parts_of N: runs the parts 1 to N of N. It writes the names of the plants of part K
# to $tmp/part-K, and its exit code to ends[K].
parts_of() {
  local k
  ends=()
  rm -f "$tmp"/part-*
  for ((k = 1; k <= $1; k++)); do
    PLANTS_PART=$k/$1 PLANTS_AT_ONCE=4 run
    ends[k]=$status
    sed -n 's/^[a-zA-Z]* *plant \([^:]*\): .*/\1/p' "$tmp/out" >"$tmp/part-$k"
    sed -n '1p' "$tmp/out" >"$tmp/first-$k"
  done
}
every_name() { (cd "$repo/plants" && ls -- *.txt | sed 's/\.txt$//' | sort); }

if part parts; then
# 9 jobs: 20 plants with one command make three (8, 8 and 4), three with another make
# one, and five more have a command each.
anew
for k in {10..29}; do quick "shared$k" "wrong$k" true; done
for k in 1 2 3; do quick "trio$k" "three$k" ': trio'; done
for k in 1 2 3 4 5; do quick "own$k" "own$k" ": $k"; done

for n in 1 2 3 4 5; do
  parts_of "$n"
  is "$n parts: each ends with 0" test "${ends[*]}" = "$(for ((k = 1; k <= n; k++)); do printf '0 '; done | sed 's/ $//')"
  is "$n parts: each plant is in exactly one part" test "$(cat "$tmp"/part-* | sort)" = "$(every_name)"
  for ((k = 1; k <= n; k++)); do
    is "$n parts: part $k says how many it holds" test "$(cat "$tmp/first-$k")" = \
      "part $k of $n: $(grep -c . "$tmp/part-$k") of 28 plants"
  done
  is "$n parts: plants with one command stay together" test "$(grep -l '^trio' "$tmp"/part-* | wc -l | tr -d ' ')" = 1
done

PLANTS_PART='' run
is "an empty PLANTS_PART is all plants" test "$status $(grep -c '^ok ' "$tmp/out") $(grep -c '^part ' "$tmp/out")" = "0 28 0"
for bad in 0/2 3/2 1/17 17/17 2 /2 1/ 01/2 ' 1/2' 1/2/3 a/b; do
  PLANTS_PART=$bad run
  is "PLANTS_PART='$bad' ends with 2" test "$status $(cat "$tmp/out")" = \
    "2 plant: PLANTS_PART is '$bad': it must be K/N with 1 <= K <= N <= 16"
done
PLANTS_PART=1/2 run own1
is "a part of one named plant ends with 2" test "$status $(cat "$tmp/out")" = \
  "2 plant: PLANTS_PART is '1/2' and a plant is named: a part is of all plants"
PLANTS_PART=10/10 run
is "a part with no plant ends with 2" test "$status $(cat "$tmp/out")" = \
  "2 plant: part 10/10 holds no plant: the 28 plants make too few jobs for so many parts"

plant survives 'file: word.txt' 'old: right' 'new: wrong' 'run: true' 'says: x'
parts_of 3
is "a plant that is not caught ends its part with 1, and no other" test "$(printf '%s\n' "${ends[@]}" | sort | tr '\n' ' ')" = "0 0 1 "

# A plant may run plant.sh itself, which must then run all its plants.
anew
plant sees 'file: word.txt' 'old: right' 'new: wrong' \
  'run: grep -q right word.txt || { [ -n "${PLANTS_PART-}" ] || { echo not right; false; }; }' 'says: not right'
PLANTS_PART=1/1 run
is "the command of a plant does not see the part" test "$status" = 0

# No plants at all is a note without a part, and a wrong end with one.
anew
PLANTS_PART=1/1 run
is "a part when there are no plants ends with 2" test "$status $(cat "$tmp/out")" = \
  "2 plant: part 1/1 holds no plant: the 0 plants make too few jobs for so many parts"
fi
