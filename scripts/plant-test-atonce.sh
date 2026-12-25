# shellcheck shell=bash
# shellcheck disable=SC2016,SC2154 # plants keep their $NAMES for later; names come from plant-test.sh
# The checks of several plants at once, with PLANTS_AT_ONCE. plant-test.sh reads this
# file and gives it the made-up module, "is", "run", "line", "plant" and "empty".
# What would go wrong if it were wrong: a worker could die, or judge nothing, and the
# run could still end green. Or workers could disturb each other's copy.
# No check asks how long something takes. A command that waits for another worker
# gives up after half a minute, so that a mistake fails and does not hang.

export MEET=$tmp/meet
# quick NAME NEW COMMAND: a plant that changes word.txt, where COMMAND must then fail.
quick() { plant "$1" 'file: word.txt' 'old: right' "new: $2" "run: grep -q right word.txt || { $3; echo not right; false; }" 'says: not right'; }
# meet N: shell text that waits until N different names are in $MEET. When one command
# gave up, the others do not wait any more.
meet() {
  echo "i=0; while [ \$(ls \"\$MEET\" | wc -l) -lt $1 ]; do i=\$((i + 1)); [ \$i -lt 300 ] && [ ! -e \"\$MEET.alone\" ] || { touch \"\$MEET.alone\"; exit 0; }; sleep 0.1; done"
}
anew() { rm -rf "$repo/plants" "$MEET" "$MEET.alone" "$SEEN" && mkdir "$repo/plants" "$MEET" && : >"$SEEN"; }
# own_group: run, in a group of its own, for a check where a command kills.
own_group() {
  set -m
  "$repo/scripts/plant.sh" >"$tmp/out" 2>&1 &
  set +m
  status=0 && wait $! || status=$?
}

# ends SCRIPT: whether all of it ends by itself, looked at 100 times. What does not is
# ended here, each with its group: a command of a worker has another name.
ends() {
  local i pid
  for ((i = 0; i < 100; i++)); do
    pgrep -f "$1" >"$tmp/left" || return 0
    sleep 0.1
  done
  while read -r pid; do kill -- "-$pid" || kill "$pid" || :; done <"$tmp/left"
  return 1
}

if part values; then
anew
for bad in 0 17 '' ' 4' 04 four -1; do
  PLANTS_AT_ONCE=$bad run
  is "PLANTS_AT_ONCE='$bad' ends with 2" test "$status $(cat "$tmp/out")" = \
    "2 plant: PLANTS_AT_ONCE is '$bad': it must be a whole number from 1 to 16"
done
quick a wrong true
PLANTS_AT_ONCE=16 run
is "16 is a number of workers" test "$status" = 0
fi

if part workers; then
# Four commands that wait for each other, and then look at what is theirs.
anew
for k in 1 2 3 4; do
  quick "p$k" "wrong$k" "echo $k >mine; echo \"\$PWD\" >>\"\$SEEN\"; echo \"\$TMPDIR\" >>\"\$SEEN\"; touch \"\$MEET/$k\"; $(meet 4); grep -qx $k mine || exit 0"
done
PLANTS_AT_ONCE=4 run
is "four plants run at once" test "$status" = 0
is "each in a copy and a temporary folder of its own" test "$(sort -u "$SEEN" | wc -l | tr -d ' ')" = 8

# Without the variable there is one worker, so one folder for it.
anew
for k in 1 2 3; do quick "p$k" "wrong$k" "sleep 0.5; ls -d ../../w* >>\"\$SEEN\"; : $k"; done
run
is "without PLANTS_AT_ONCE there is one worker" test "$status $(sort -u "$SEEN" | wc -l | tr -d ' ')" = "0 1"

# 18 plants with one command: each runs once, and not all in one worker.
anew
shared="cat word.txt >>\"\$SEEN\"; touch \"\$MEET/\$(basename \"\$(dirname \"\$PWD\")\")\"; $(meet 2)"
ids='' shown=''
for k in 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27; do
  plant "p$k" 'file: word.txt' 'old: right' "new: wrong$k" \
    "run: if grep -q right word.txt; then echo unchanged >>\"\$SEEN\"; else $shared; echo not right; false; fi" 'says: not right'
  ids+="wrong$k"$'\n' shown+="ok      plant p$k: caught"$'\n'
done
PLANTS_AT_ONCE=4 run
is "plants that share a command go to more than one worker" test "$status $(cat "$tmp/out")" = "0 ${shown%$'\n'}"
is "each plant is run once" test "$(grep wrong "$SEEN" | sort)" = "${ids%$'\n'}"
# 8 in a job: 18 plants are 3 jobs, so at most 3 workers try it.
is "and the unchanged copy is tried at most 3 times" test "$(grep -cx unchanged "$SEEN")" -le 3

# Two of three are not caught: the count at the end holds with several workers.
anew
quick a wrong1 true
plant b 'file: word.txt' 'old: right' 'new: wrong2' 'run: true' 'says: x'
plant c 'file: word.txt' 'old: right' 'new: wrong3' 'run: true' 'says: x'
PLANTS_AT_ONCE=4 run
is "those not caught are counted" test "$status $(tail -n 1 "$tmp/out")" = "1 plant: 2 of 3 plants were not caught"
fi

if part results; then
# A plant that no worker takes: here the command takes the job of the next one.
anew
quick a wrong ': >../../job-1'
quick b wrong1 true
run
is "a plant that no worker takes ends with 2" test "$status" = 2
is "and it is named" line "plant: no result for plants/b.txt"

# A worker that cannot write a result, as on a full disk. The others go on, and one
# finds a mistake that is not caught: the end is 2 all the same.
anew
quick broken wrong 'mkdir ../lines'
quick fine wrong1 true
plant survives 'file: word.txt' 'old: right' 'new: wrong2' 'run: true' 'says: x'
for at_once in 1 4; do
  PLANTS_AT_ONCE=$at_once run
  is "$at_once: a result that cannot be written ends with 2" test "$status" = 2
  is "$at_once: and the plant is named" line "plant: no result for plants/broken.txt"
done
is "the other plants are still shown" line "ok      plant fine: caught"
is "and those not caught" line "FAIL    plant survives: the command passes with the change: the mistake was not caught"

# A worker that is killed: the command kills the leader of its group, which it is.
killer='kill -KILL $(ps -o pgid= -p $$)'
anew
quick dies wrong "$killer"
quick fine wrong1 true
for at_once in 1 4; do
  PLANTS_AT_ONCE=$at_once own_group
  is "$at_once: a worker that is killed ends with 2" test "$status" = 2
  is "$at_once: and the plant is named" line "plant: no result for plants/dies.txt"
  is "$at_once: and nothing is left" empty "$tmp/own"
done

# The same, when a result for each plant is there: the command writes its own.
anew
quick dies wrong "echo 'ok      plant dies: caught' >../../results/0; $killer"
PLANTS_AT_ONCE=2 own_group
is "a worker that ends badly ends with 2, with all results there" test "$status" = 2

# The script itself is killed and can clean up nothing. What it started must still end, and
# begin no other plant. The command waits until the script is gone, or b could begin before.
anew
quick a wrong 'p=$(ps -o ppid= -p $(ps -o pgid= -p $$)); kill -KILL $p; while kill -0 $p 2>/dev/null; do sleep 0.1; done'
quick b wrong1 'echo b >>"$SEEN"'
own_group 2>/dev/null # bash tells of the kill
is "a script that is killed ends with 137" test "$status" = 137
is "and what it started ends" ends "$repo/scripts/plant.sh"
is "and begins no other plant" test ! -s "$SEEN"
rm -rf "$tmp/own" && mkdir "$tmp/own"

# Nobody can read the results: that is no verdict, whatever they are. The output is a pipe
# whose reader has gone. A closed one is no test: on Ubuntu 26.04 env and cat put /dev/null
# in its place. Hence also bash, not the first line of the script, for the closed errors.
anew
quick fine wrong true
mkfifo "$tmp/unread"
exec 7<>"$tmp/unread"
exec 8>"$tmp/unread" 7<&-
status=0 && "$repo/scripts/plant.sh" 2>"$tmp/out" >&8 || status=$?
is "results that cannot be printed end with 2" test "$status $(tail -n 1 "$tmp/out")" = "2 plant: printing the results"
status=0 && bash "$repo/scripts/plant.sh" >&8 2>&- || status=$?
is "also when nobody can read why" test "$status" = 2
exec 8>&-
fi

if part signals; then
# Signals, with four commands running.
mkfifo "$tmp/four"
export FOUR=$tmp/four
exec 8<>"$FOUR"
waiting='grep -q right word.txt || { echo $$ >"$FOUR"; exec sleep 60; }'
anew
for k in 1 2 3; do plant "w$k" 'file: word.txt' 'old: right' "new: wrong$k" "run: $waiting # $k" 'says: x'; done
plant w4 'file: word.txt' 'old: right' 'new: wrong4' "run: $waiting # 4" 'says: x'
# stopped SIGNAL STATUS TO [again]: TO is "-" for the group of the script, as Ctrl-C does, or
# nothing for the script alone. With "again" the signal is sent twice.
stopped() {
  local script pid pids=() left=()
  [[ -n $(bash -c "trap : $1; trap -p $1") ]] || { echo "SKIP    $1 is ignored here" && return; }
  set -m
  PLANTS_AT_ONCE=4 "$repo/scripts/plant.sh" >"$tmp/out" 2>&1 &
  script=$!
  set +m
  while [ ${#pids[@]} -lt 4 ] && read -r -t 60 -u 8 pid; do pids+=("$pid"); done
  is "$1 $3${4:+ again}: four commands are running" test "${#pids[@]}" = 4
  kill "-$1" -- "$3$script"
  [ $# -lt 4 ] || { sleep 1 && kill "-$1" -- "$3$script" 2>/dev/null || :; }
  status=0 && wait "$script" || status=$?
  for pid in ${pids[@]+"${pids[@]}"}; do ! kill -0 "$pid" 2>/dev/null || left+=("$pid"); done
  is "$1 $3${4:+ again}: ends with $2" test "$status" = "$2"
  is "$1 $3${4:+ again}: nothing goes on running" test "${#left[@]}" = 0
  is "$1 $3${4:+ again}: no temporary folder is left" empty "$tmp/own"
  [ ${#left[@]} -eq 0 ] || kill -KILL "${left[@]}" 2>/dev/null || :
}
# A killed command is there until the system has taken it away: a check that looked at
# once found it, now and then. So stop must wait. Here nothing heeds TERM, and after the
# KILL it takes $1 looks until all is gone.
stops() (
  # shellcheck source=scripts/plant-workers.sh
  . "$repo/scripts/plant-workers.sh"
  started=(999999999) sent='' looks=0 needed=$1
  kill() { sent+="$1 " looks=0; }
  running() { looks=$((looks + 1)) && [[ $sent != *KILL* || $looks -lt $needed ]]; }
  sleep() { :; }
  stop
  echo "$sent$looks"
)
stops 4 >"$tmp/out" 2>&1
is "stop waits until what it killed is gone" test "$(cat "$tmp/out")" = "-TERM -KILL 4"
# What never goes away must not hang the script, and must be said.
stops 1000 >"$tmp/out" 2>&1
is "but not for ever, and then it says so" test "$(cat "$tmp/out")" = \
  $'plant: something that was killed is still there after 5 seconds\n-TERM -KILL 50'
stopped INT 130 -
stopped TERM 143 -
stopped HUP 129 -
# Once more, and now one command does not heed TERM.
plant w4 'file: word.txt' 'old: right' 'new: wrong4' "run: trap '' TERM; $waiting" 'says: x'
stopped TERM 143 ''
# A second Ctrl-C while the script still waits for that command.
stopped INT 130 - again

# The worst moment: a worker runs a command and is not in the list yet. A changed copy of
# the script waits there until the command runs, and sends itself the signal.
anew
quick slow wrong 'echo >"$FOUR"; exec sleep 600' # far longer than ends looks
early=$repo/scripts/early.sh
sed 's/^  started+=($!)$/  read -r -t 60 <"$FOUR"; kill -TERM $$; &/' "$repo/scripts/plant.sh" >"$early"
is "the copy is changed in one place" test "$(grep -c 'kill -TERM [$][$]' "$early")" = 1
status=0 && bash "$early" >"$tmp/out" 2>&1 || status=$?
is "a signal before a worker is listed ends with 143" test "$status" = 143
is "and leaves no temporary folder" empty "$tmp/own"
is "and nothing goes on running" ends "$early"
rm "$early"
fi
