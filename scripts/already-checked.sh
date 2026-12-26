#!/usr/bin/env bash
# Prints "yes" when exactly the tree of COMMIT has passed every job of check.yml in its pull
# request, so that main need not run the long jobs again, and "no" in every other case, with
# the reason on standard error. It ends with 0 either way: after "no" everything runs.
# Usage: already-checked.sh COMMIT, in a checkout with the whole history, with gh signed in.
#
# Why it can be so: GitHub tests a pull request as its head merged with main. When the commit
# that main stood on before is already in the head, that merge is the head itself. When the
# tree of the new commit is the tree of the head too, the new commit is what was tested.
# What would go wrong if it were wrong: a tree that no check has seen could stand on main
# under a green mark. So a request that fails, an empty answer and an answer of another
# shape all mean "no".
set -euo pipefail

sure=0
# Whatever ends this script, without a sure yes the answer is no.
trap '[ "$sure" = 1 ] || { echo no; exit 0; }' EXIT
no() {
  echo "already-checked: no: $*" >&2
  exit 0
}
cd "$(dirname "$0")/.."

# ask PATH: the answer of GitHub's API in $answer. {owner} and {repo} are filled in by gh.
ask() {
  answer=$(gh api "repos/{owner}/{repo}/$1") || no "asking for $1 failed"
  [ -n "$answer" ] || no "the answer for $1 is empty"
}
# take FILTER: what jq finds in $answer. A filter fails on an answer of another shape. It runs in a
# subshell, where "no" would not end the script: so each caller says "no" itself.
take() { jq -r "$1" <<<"$answer"; }

[ $# -eq 1 ] || no "usage: already-checked.sh COMMIT"
commit=$(git rev-parse --verify -q "$1^{commit}") || no "there is no commit $1"

ask "commits/$commit/pulls"
pull=$(take '[.[] | select(.merged_at != null)] | if length == 1 then .[0] |
  "\(.number) \(.head.sha) \(.base.ref) \(.merge_commit_sha)" else "none" end') || no "the pull requests of the commit were not understood"
read -r number head base merged <<<"$pull"
[[ $number =~ ^[0-9]+$ && $head =~ ^[0-9a-f]{40}$ ]] || no "the commit does not have exactly one merged pull request"
[ "$base" = main ] || no "pull request $number was not merged into main"
[ "$merged" = "$commit" ] || no "pull request $number was merged as another commit"

# A pull request that had another base was tested merged with that, not with main.
ask "issues/$number/events?per_page=100"
moved=$(take 'if type == "array" and length < 100 then
  [.[] | .event | select(. == "base_ref_changed" or . == "automatic_base_change_succeeded")] | length
  else "too many" end') || no "the events of pull request $number were not understood"
[ "$moved" = 0 ] || no "the base of pull request $number was changed, or its events cannot all be seen"
# The same head in a second pull request: a run for that head could be the other one's. This does
# not see a pull request that was closed without a merge: GitHub does not list those here. So
# check.yml runs for pull requests into main alone, and every run of a head was merged with main.
ask "commits/$head/pulls"
heads=$(take "[.[] | select(.head.sha == \"$head\") | .number] | join(\" \")") || no "the pull requests of the head were not understood"
[ "$heads" = "$number" ] || no "not only pull request $number has the head $head: $heads"

# The squash removed the branch, so the head may have to be fetched.
git cat-file -e "$head^{commit}" 2>/dev/null || git fetch -q origin "$head" || no "fetching the head $head failed"
tree=$(git rev-parse --verify -q "$commit^{tree}") || no "the tree of the commit cannot be read"
tested=$(git rev-parse --verify -q "$head^{tree}") || no "the tree of the head cannot be read"
[ "$tree" = "$tested" ] || no "the commit's tree is not the tree of the head of pull request $number"
parent=$(git rev-parse --verify -q "$commit^1") || no "the commit has no parent"
git merge-base --is-ancestor "$parent" "$head" || no "main was not in the head of pull request $number before the merge"

ask "actions/workflows/check.yml/runs?head_sha=$head&event=pull_request&per_page=100"
run=$(take "if .total_count <= 100 then [.workflow_runs[] | select(.head_sha == \"$head\" and .event == \"pull_request\")] |
  if length == 0 then \"none\" else max_by(.run_number) | \"\(.id) \(.status) \(.conclusion)\" end else \"many\" end") || no "the runs for the head were not understood"
read -r id status end <<<"$run"
[[ $id =~ ^[0-9]+$ ]] || no "no run of check.yml for the head can be named: $run"
[ "$status $end" = "completed success" ] || no "the newest run of check.yml for the head, $id, is $status $end"

# The jobs this check.yml names. A matrix entry in another form would be missed, so count.
yml=.github/workflows/check.yml
parts=$(sed -n 's/^ *- {name: "\([^"]*\)", run: "[^"]*"}$/\1/p' "$yml") || no "reading $yml failed"
[ -n "$parts" ] && [ "$(grep -c . <<<"$parts")" = "$(grep -c '^ *- {' "$yml")" ] || no "the matrix of $yml is not understood"
ask "actions/runs/$id/jobs?filter=latest&per_page=100"
# Every job ended with success. "before" runs on main alone, so there it was skipped. The answer must
# be the word "none": an empty one could also come from a filter that failed.
bad=$(take 'if .total_count == (.jobs | length) then [.jobs[] |
  select(.conclusion != "success" and (.name == "before" and .conclusion == "skipped" | not)) | .name] |
  if length == 0 then "none" else join(", ") end
  else "not all of them were listed" end') || no "the jobs of run $id were not understood"
[ "$bad" = none ] || no "jobs of run $id that did not pass: $bad"
names=$(take '.jobs[].name') || no "the names of the jobs of run $id were not understood"
while IFS= read -r job; do
  [ "$(grep -cxF -e "$job" <<<"$names")" = 1 ] || no "run $id has no job, or more than one, called $job"
done <<<"check
specs
code
kills
$parts"

sure=1
echo yes
