#!/usr/bin/env bash
# Tries already-checked.sh with a made-up repository and a played gh: the honest case says
# yes, and each condition broken on its own says no. No network.
# What would go wrong if it were wrong: main could skip its checks for a tree that no
# check has seen.
# shellcheck disable=SC2016 # jq's own $names
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap '[[ $? == 0 ]] || ended=1; rm -rf "${tmp:?}"; [[ ${ended-} ]] || exit 1' EXIT
repo=$tmp/repo failed=0
mkdir -p "$repo/scripts" "$repo/.github/workflows" "$tmp/bin" "$tmp/answers"
cp "$here/already-checked.sh" "$repo/scripts/"
printf '          - {name: "plants 1/2", run: "a"}\n          - {name: "plants 2/2", run: "b"}\n' >"$repo/.github/workflows/check.yml"

# The history: main, then the head of a pull request on top, then the squash of it on main.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=a GIT_AUTHOR_EMAIL=a GIT_COMMITTER_NAME=a GIT_COMMITTER_EMAIL=a
git -C "$repo" init -q -b main
commit() { git -C "$repo" add -A && git -C "$repo" commit -q --allow-empty -m "$1" && git -C "$repo" rev-parse HEAD; }
commit base >/dev/null
git -C "$repo" checkout -q -b work
echo new >"$repo/file"
head=$(commit head)
sha=$(git -C "$repo" commit-tree "$head^{tree}" -p main -m squash)
# Another tree than the head's, on the same parent; and a squash onto a main that had moved
# on, though its tree is the head's.
other=$(git -C "$repo" commit-tree "main^{tree}" -p main -m other)
git -C "$repo" checkout -q main
echo more >"$repo/more"
moved=$(commit moved)
late=$(git -C "$repo" commit-tree "$head^{tree}" -p "$moved" -m late)
git -C "$repo" checkout -q "$sha"

# The played gh prints the file of answers named for the path, and fails without one.
cat >"$tmp/bin/gh" <<'GH'
#!/usr/bin/env bash
[ "$1" = api ] || exit 9
case $2 in
  "repos/{owner}/{repo}/commits/$HEAD_SHA/pulls") name=head-pulls ;;
  "repos/{owner}/{repo}/commits/"*/pulls) name=pulls ;;
  "repos/{owner}/{repo}/issues/7/events?per_page=100") name=events ;;
  "repos/{owner}/{repo}/actions/workflows/check.yml/runs?head_sha=$HEAD_SHA&event=pull_request&per_page=100") name=runs ;;
  "repos/{owner}/{repo}/actions/runs/21/jobs?filter=latest&per_page=100") name=jobs ;;
  *) echo "no such path: $2" >&2; exit 9 ;;
esac
cat "$ANSWERS/$name"
GH
chmod +x "$tmp/bin/gh"
export PATH=$tmp/bin:$PATH ANSWERS=$tmp/answers HEAD_SHA=$head

# honest COMMIT: writes the answers under which COMMIT may be passed over.
honest() {
  jq -n --arg h "$head" --arg m "$1" \
    '[{number: 7, merged_at: "then", merge_commit_sha: $m, head: {sha: $h}, base: {ref: "main"}}]' >"$ANSWERS/pulls"
  cp "$ANSWERS/pulls" "$ANSWERS/head-pulls"
  echo '[{"event": "merged"}]' >"$ANSWERS/events"
  jq -n --arg h "$head" '{total_count: 2, workflow_runs: [
    {id: 20, run_number: 1, head_sha: $h, event: "pull_request", status: "completed", conclusion: "cancelled"},
    {id: 21, run_number: 2, head_sha: $h, event: "pull_request", status: "completed", conclusion: "success"}]}' >"$ANSWERS/runs"
  jq -n '[("check", "specs", "code", "kills", "plants 1/2", "plants 2/2") | {name: ., conclusion: "success"}] +
    [{name: "before", conclusion: "skipped"}] | {total_count: length, jobs: .}' >"$ANSWERS/jobs"
}
# change NAME FILTER: changes one answer.
change() { jq "$2" "$ANSWERS/$1" >"$tmp/changed" && cp "$tmp/changed" "$ANSWERS/$1"; }

# says WANT MEANING [COMMIT]: what the script prints for the answers as they are now.
says() {
  local got status=0
  got=$("$repo/scripts/already-checked.sh" "${3:-$sha}" 2>"$tmp/why") || status=$?
  if [ "$status $got" = "0 $1" ]; then echo "pass    $2: $1"; else
    echo "FAIL    $2: got $status $got, want $1"
    sed 's/^/        /' "$tmp/why"
    failed=1
  fi
}
# broken MEANING NAME FILTER: from the honest answers, one change, and the answer is no.
broken() {
  honest "$sha"
  change "$2" "$3"
  says no "$1"
}

honest "$sha"
says yes "the tree that passed"
honest "$other"
says no "another tree" "$other"
honest "$late"
says no "a head that does not hold what main stood on" "$late"
honest "$sha"
says no "a commit that is not there" 0000000000000000000000000000000000000000

broken "no pull request" pulls '[]'
broken "two merged pull requests" pulls '. + [.[0] | .number = 8]'
broken "a pull request that was not merged" pulls '.[0].merged_at = null'
broken "a pull request into another branch" pulls '.[0].base.ref = "work"'
broken "merged as another commit" pulls '.[0].merge_commit_sha = "x"'
broken "the base was changed" events '. + [{event: "base_ref_changed"}]'
broken "the base was changed when a branch went" events '. + [{event: "automatic_base_change_succeeded"}]'
broken "more events than one page" events '[range(100) | {event: "labeled"}]'
broken "a second pull request with this head" head-pulls '. + [.[0] | .number = 8]'
broken "the run failed" runs '.workflow_runs[1].conclusion = "failure"'
broken "the run is still going" runs '.workflow_runs[1] |= (.status = "in_progress" | .conclusion = null)'
broken "an older run passed and the newest was cancelled" runs '.workflow_runs[0].run_number = 3'
broken "a run of another event" runs '.workflow_runs |= map(.event = "push")'
broken "a run of another head" runs '.workflow_runs |= map(.head_sha = "x")'
broken "more runs than one page" runs '.total_count = 101'
for job in check specs code kills 'plants 1/2' 'plants 2/2'; do
  broken "job $job skipped" jobs "(.jobs[] | select(.name == \"$job\")).conclusion = \"skipped\""
  broken "job $job missing" jobs ".jobs |= map(select(.name != \"$job\")) | .total_count = (.jobs | length)"
done
broken "a job that nobody expects failed" jobs '.jobs += [{name: "extra", conclusion: "failure"}] | .total_count += 1'
broken "before failed" jobs '(.jobs[] | select(.name == "before")).conclusion = "failure"'
broken "not all jobs listed" jobs '.total_count += 1'
broken "a failed job without a name" jobs '.jobs += [{name: null, conclusion: "failure"}] | .total_count += 1'
broken "kills failed beside a name that cannot be joined" jobs \
  '(.jobs[] | select(.name == "kills")).conclusion = "failure" | .jobs += [{name: {}, conclusion: "failure"}] | .total_count += 1'

for name in pulls events head-pulls runs jobs; do
  honest "$sha"
  rm "${ANSWERS:?}/${name:?}"
  says no "gh fails for $name"
  honest "$sha"
  : >"$ANSWERS/$name"
  says no "an empty answer for $name"
  for nonsense in 'gateway time-out' '{"message": "Not Found"}' '[]' 'null'; do
    honest "$sha"
    echo "$nonsense" >"$ANSWERS/$name"
    # No events at all is a good answer: then the base was not changed.
    [[ "$name $nonsense" == 'events []' ]] || says no "$name answers $nonsense"
  done
done

honest "$sha"
printf '          - {run: "c", name: "other form"}\n' >>"$repo/.github/workflows/check.yml"
says no "a matrix entry in a form that is not understood"

[ "$failed" -eq 0 ] && echo "ok      main skips only what has passed"
ended=1
exit "$failed"
