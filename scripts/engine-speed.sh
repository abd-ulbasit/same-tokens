# shellcheck shell=bash
# The speed half of engine.sh, which reads this file and has set stop, answer, judged, sum, work and reference.
#
# Why: the runs are public and stay for good, and the PRD's rule is for three in a row on one machine.
# What would go wrong if it were wrong: a slow run could be replaced, or stopped and never heard of, and
# "fast enough" could come from another machine. So a run is only ever added, after a line that says it was
# started, and nothing here removes or replaces a file in the folder or in the list of starts.
# shellcheck disable=SC2154 # set by engine.sh

folder=docs/evidence/engine-speed
starts=$folder-starts.txt
anew="The runs stay. A new folder needs a pull request that says why."
# A start line, as speed_runs writes it.
form='[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z run [0-9]{3,} load [0-9]+\.[0-9]+'
form+=' processor Apple M1 Pro engine [0-9a-f]{64}'

# The PRD's rule is about one machine, in its usual power mode.
this_machine() {
  processor=$(sysctl -n machdep.cpu.brand_string 2>/dev/null) || processor=''
  [[ $processor == "Apple M1 Pro" ]] || stop "the speed rule is about an Apple M1 Pro, and the processor here is" \
    "'${processor:-not to be read}'. 'make engine' prints the seconds of each question on any machine."
  local mode
  mode=$(pmset -g 2>/dev/null | awk '$1 == "lowpowermode" { print $2 }') || mode=''
  [[ $mode == 0 ]] || stop "pmset -g does not show lowpowermode 0 (it shows '$mode'). Turn Low Power Mode off."
}

# read_load: sets now to the 1-minute load.
read_load() {
  now=$(LC_ALL=C uptime | sed 's/.*averages*: *//' | awk '{ sub(/,$/, "", $1); print $1 }') ||
    stop "reading the load: uptime failed"
  [[ $now =~ ^[0-9]+\.[0-9]+$ ]] || stop "reading the load gave '$now'"
}

# count_runs: sets runs to the number of runs in the folder, which must hold them and nothing else.
count_runs() {
  local left i name
  for left in "$folder"/*.tmp-*; do
    [[ ! -e $left ]] || stop "$left was left by the engine while it saved a run." \
      "Look at it. If it holds a whole run, give it the name before '.tmp'; if not, take it out of the folder." \
      "Its start stays in $starts."
  done
  # An engine that is killed can leave an empty or half file. A whole run file ends with "}" and a newline.
  for left in "$folder"/*; do
    [[ ! -f $left ]] || tail -c 2 "$left" | cmp -s - <(echo '}') || stop "$left does not end with '}' and a new line:" \
      "a run that was cut off. Look at it. If it holds no whole run, take it out of the folder." \
      "Its start stays in $starts."
  done
  runs=0
  [[ ! -d $folder ]] || runs=$(find "$folder" -mindepth 1 -maxdepth 1 | wc -l | tr -d ' ')
  # A gap would be filled by the next run, and so hide that one was taken away.
  for ((i = 1; i <= runs; i++)); do
    name=$folder/$(printf 'speed-%03d.json' "$i")
    [[ -f $name ]] || stop "$folder holds $runs entries, but $name is not there: it holds runs only, with no gap."
  done
}

# check_starts RUNS: the list must be as it was written, with a start for every run. A damaged list could
# count two starts as one, or say nothing of a run that was stopped.
check_starts() {
  local bad i number
  # Not "take the file from git": a start that was stopped a minute ago is not in there yet, and would be gone.
  local keep="Keep every other line, because a stopped run is seen only here. If it cannot be mended, a new folder"
  keep+=" needs a pull request that says why."
  if [[ -e $starts ]]; then
    # A next start would be written onto the end of such a line.
    [[ -z $(tail -c 1 "$starts") ]] || stop "$starts does not end with a newline. If its last line is whole, add the" \
      "newline. If the line was cut off, no run was begun after it: take out that piece. $keep"
    bad=$(LC_ALL=C grep -nvxE "$form" "$starts" | head -n 1) || true
    [[ -z $bad ]] || stop "line ${bad%%:*} of $starts is not a start as the script writes it: '${bad#*:}'." \
      "Mend that line. $keep"
  fi
  for ((i = 1; i <= $1; i++)); do
    number=$(printf '%03d' "$i")
    grep -q " run $number " "$starts" 2>/dev/null ||
      stop "run $number is in the folder, but $starts has no start for it. Put its line back. $keep"
  done
}

# list_stopped RUNS: prints every start that has no run of its own. Where a number has a run, it is the run
# of its last start.
list_stopped() {
  local lines
  lines=$(awk -v runs="$1" 'NR == FNR { count[$3]++; next }
    { seen[$3]++; if ($3 + 0 > runs || seen[$3] < count[$3]) print }' "$starts" "$starts") ||
    stop "reading $starts failed"
  [[ -z $lines ]] || printf 'Starts with no run of their own (stopped or failed):\n%s\n' "$lines"
}

# in_a_row RUNS: "three runs in a row" in the PRD. A start between them that left no run breaks the row.
in_a_row() {
  local i number times
  for ((i = $1 - 2; i <= $1; i++)); do
    number=$(printf '%03d' "$i")
    times=$(grep -c " run $number " "$starts" || true)
    ((times == 1)) || {
      echo "not three in a row: run $number was started $times times. Run it again for three more."
      return 1
    }
  done
}

speed_runs() {
  local runs now program begun todo number i status=0
  count_runs
  check_starts "$runs"
  program=$(sum "$work/bin/engine")
  todo=$((3 - runs % 3))
  if ((runs % 3)); then
    begun=$(tail -n 1 "$starts" | sed 's/.* engine //')
    [[ $begun == "$program" ]] || stop "the three was begun with another engine (sha256 $begun, now $program). $anew"
    echo "The last three has $((runs % 3)) of its runs: filling it up."
  elif ((runs)); then
    # A folder the rule refuses stays refused, so more runs in it would be for nothing.
    judged speed "${reference[@]}" "$folder" >"$work/before.txt" 2>&1 || status=$?
    ((status < 2)) || stop "the runs in $folder are refused already: $(cat "$work/before.txt"). $anew"
  fi

  read_load
  echo "LEAVE THE MACHINE ALONE until this ends. Every run is kept, also a slow one. Load now: $now"
  mkdir -p "$folder" || stop "making $folder failed"
  for ((i = runs + 1; i <= runs + todo; i++)); do
    number=$(printf '%03d' "$i")
    read_load
    # Before the run, so that one that is stopped, and leaves no file, is still seen.
    echo "$(date -u +%Y-%m-%dT%H:%M:%SZ) run $number load $now processor $processor engine $program" >>"$starts" ||
      stop "adding the start of run $number to $starts failed"
    echo "== run $number, load $now"
    # The engine itself refuses to replace a file that is there.
    answer "$folder/speed-$number.json" 1 0 || stop "the engine failed in run $number. Its start stays in $starts."
  done

  echo "The runs are in $folder, their starts in $starts: commit both."
  status=0
  judged speed "${reference[@]}" "$folder" || status=$?
  ((status < 2)) || echo "engine: a run that is refused stays. $anew" >&2
  list_stopped $((runs + todo))
  # Status 0 is "fast enough", the only answer that needs the row.
  ((status != 0)) || in_a_row $((runs + todo)) || status=1
  # shellcheck disable=SC2034 # the trap of engine.sh reads it
  ended=1
  exit "$status"
}
