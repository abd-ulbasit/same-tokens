# shellcheck shell=bash
# shellcheck disable=SC2154 # own, plants and jobs are plant.sh's
# The workers of plant.sh, which reads this file: who takes which plant, how the lines
# come out in order, and how a worker is stopped with all it started.
# What would go wrong if it were wrong: a plant could be judged by nobody and nobody
# would see it, or a command could go on running after Ctrl-C.

started=() # the groups of the workers, and last the one that prints

# running: whether anything is left in the groups.
running() {
  local pid
  for pid in ${started[@]+"${started[@]}"}; do
    ! kill -0 -- "-$pid" 2>/dev/null || return 0
  done
  return 1
}

# gone: waits until nothing is left in the groups, for 5 seconds at most.
gone() {
  local i
  for ((i = 0; i < 50; i++)); do
    running || return 0
    sleep 0.1
  done
  return 1
}

# stop: ends all that was started. TERM, so that a command can clean up;
# what is still there after 5 seconds is killed. It then waits again: a killed process
# is there until the system has taken it away, and until then it can hold a file in the
# folder that is removed next.
stop() {
  local pid
  for pid in ${started[@]+"${started[@]}"}; do kill -TERM -- "-$pid" 2>/dev/null || :; done
  ! gone || return 0
  for pid in ${started[@]+"${started[@]}"}; do kill -KILL -- "-$pid" 2>/dev/null || :; done
  gone || echo "plant: something that was killed is still there after 5 seconds" >&2
}

# The jobs, each a list of places in plants[].
jobs_of() {
  awk 'BEGIN {
    for (i = 1; i < ARGC; i++) {
      key = ""
      while ((getline line < ARGV[i]) > 0) if (line ~ /^run:/) key = line
      close(ARGV[i])
      if (!(key in last) || size[last[key]] == 8) last[key] = ++n
      size[last[key]]++
      job[last[key]] = job[last[key]] " " (i - 1)
    }
    for (j = 1; j <= n; j++) print job[j]
  }' "$@"
}

# part_of K/N PLANT...: the places of the plants of part K, in their order. Job j, from 1,
# belongs to part (j-1) mod N + 1, so the plants of a job stay together. jobs_of then
# makes the same jobs from them: of one run: line all jobs but the last hold 8.
part_of() {
  local k=${1%/*} n=${1#*/} lines=() line j i
  shift
  while IFS= read -r line; do lines+=("$line"); done < <(jobs_of "$@")
  for ((j = k - 1; j < ${#lines[@]}; j += n)); do
    for i in ${lines[j]}; do echo "$i"; done
  done | sort -n
}

# work NUMBER: a worker. Making the file of a job takes it: with set -C only one can.
# Not mkdir: that of Ubuntu 26.04 (uutils 0.10.0) sometimes lets two make the same folder.
# A result gets its name under results/ when it is whole.
work() {
  local mine="$own/w$1" j i
  export TMPDIR="$mine/tmp"
  mkdir "$mine" || die "making the folder $mine"
  for ((j = 0; j < ${#jobs[@]}; j++)); do
    (set -C && : >"$own/job-$j") 2>/dev/null || continue
    for i in ${jobs[j]}; do
      # $$ is the script. When it was killed, nobody will read this.
      kill -0 $$ 2>/dev/null || return 1
      report "${plants[i]}"
      mv "$mine/lines" "$own/results/$i" || die "keeping the result of ${plants[i]}"
    done
  done
}

# show: prints the results in the order of the plants, each as soon as it is its turn. When
# the file all-done is there it ends, after those that stand behind a missing one.
show() {
  local i=0 last=no
  # It is not in the group in front: a terminal set to "tostop" would stop it for writing.
  trap '' TTOU
  while [ $last = no ]; do
    # When the script was killed, nobody will ever make that file.
    kill -0 $$ 2>/dev/null || return 1
    # Looked at first: every result was there before the file.
    [ ! -e "$own/all-done" ] || last=yes
    while [ $i -lt ${#plants[@]} ]; do
      if [ -f "$own/results/$i" ]; then
        cat "$own/results/$i"
      elif [ $last = no ]; then
        break
      fi
      i=$((i + 1))
    done
    [ $last = yes ] || sleep 0.2
  done
}
