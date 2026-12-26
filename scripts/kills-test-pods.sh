# The parts of kills-test.sh about the kills of Pods: read by it, not run by itself. docker, kind, kubectl
# and curl are played too: no cluster.
# What would go wrong if it were wrong: kills.sh could end green after a run of Pods that was refused, leave a
# cluster and two engines running on the machine, or delete a cluster that somebody else needs.
# shellcheck shell=bash disable=SC2329,SC2016,SC2154

# One played program for the four tools. It notes the call. $CODES/fail-TOOL-VERB makes that call fail, and
# $CODES/hang-TOOL-VERB makes it say that it is there and wait, as the played program that kills does.
cat >"$tmp/tool" <<'TOOL'
#!/usr/bin/env bash
tool=${0##*/}
echo "$tool $*" >>"$CALLS"
# Without it the real one acts on the cluster that the user has chosen.
[[ $tool != kubectl || $1 == --kubeconfig ]] || exit 1
verb=$1
[[ $tool != kubectl ]] || verb=$3
[[ $tool != curl ]] || verb=router
if [[ -e $CODES/hang-$tool-$verb ]]; then
  sleep 20 &
  echo "$$ $!" >"$CODES/pids"
  echo there >"$CODES/ready"
  wait
  : >"$CODES/ran-out"
fi
# Holds this call until the test lets it go on: a signal can then come in its middle. In perl, because the real
# kind and docker take a signal also when it was ignored before they started, and bash cannot.
if [[ -e $CODES/slow-$tool-$verb ]]; then
  perl -e '$SIG{INT} = $SIG{TERM} = "DEFAULT"; alarm 20; open $r, ">", shift; print $r "there\n"; close $r;
    open $w, "<", shift; <$w>' "$CODES/ready" "$CODES/release" || exit 1
fi
# kind keeps the names of its clusters, one on each line.
if [[ $tool == kind ]]; then
  case $verb in
    get) cat "$CODES/clusters" 2>/dev/null ;;
    create)
      if grep -qxF -- "$4" "$CODES/clusters" 2>/dev/null || [[ -e $CODES/taken ]]; then
        echo "ERROR: failed to create cluster: node(s) already exist for a cluster with the name \"$4\"" >&2
        exit 1
      fi
      echo "$4" >>"$CODES/clusters"
      while [[ $1 != --config ]]; do shift; done
      cp "$2" "$CODES/config"
      ;;
    delete)
      [[ ! -e $CODES/fail-kind-delete ]] || exit 1
      { grep -vxF -- "$4" "$CODES/clusters" || true; } >"$CODES/left" && mv "$CODES/left" "$CODES/clusters"
      ;;
  esac
fi
[[ ! -e $CODES/fail-$tool-$verb ]] || exit 1
case $tool-$verb in
  docker-version) if [[ -e $CODES/arch ]]; then cat "$CODES/arch"; else echo arm64; fi ;;
  docker-build) ls -A "${*: -1}" >"$CODES/context" && echo built >"$CODES/image" ;;
  docker-images) [[ ! -e $CODES/image ]] || cat "$CODES/image" ;;
  docker-rmi) rm "$CODES/image" ;;
  kubectl-logs) echo "the log of $4" ;;
  curl-router)
    while [[ $1 != -o ]]; do shift; done
    if [[ -e $CODES/curl-body ]]; then cat "$CODES/curl-body"; else echo "router: two engines"; fi >"$2"
    ;;
esac
TOOL
chmod +x "$tmp/tool"
mkdir "$tmp/tools"
for tool in docker kind kubectl curl; do ln "$tmp/tool" "$tmp/tools/$tool"; done
# The model is a link to a file of another name, as in the library's folder. Its sha256 is in the reference.
pods_copy() {
  local snapshot=$repo/.cache/hf/snapshots/one
  copy
  mkdir -p "$snapshot" "$repo/.cache/hf/blobs" "$repo/reference" "$repo/deploy"
  echo "the model" >"$repo/.cache/hf/blobs/0123"
  ln -s ../../blobs/0123 "$snapshot/model.safetensors"
  printf '  "sha256": "%s",\n' "$(shasum -a 256 "$repo/.cache/hf/blobs/0123" | cut -d' ' -f1)" >"$repo/reference/tokens.json"
  cp "$here"/deploy/* "$repo/deploy/"
}
pods() { PATH=$tmp/tools:$PATH call pods "$@"; }
cluster=same-tokens-kills
deletes() { grep -c "^kind delete cluster --name $cluster --kubeconfig $tmp/t/" "$CALLS" || true; }
no_cluster() { ! grep -qxF "$cluster" "$CODES/clusters" 2>/dev/null; }
image_removed() { grep -qx "docker rmi same-tokens:kills" "$CALLS"; }
# Everything that was made is gone again, and nothing else was deleted.
cleaned() {
  [[ $(deletes) == 1 ]] && no_cluster && image_removed && no_temporary &&
    [[ $(grep -cE '^(kind delete|docker (rmi|rm|system|volume|image|container) )' "$CALLS") == 2 ]] &&
    [[ ! -e $repo/.cache/engine.lock ]]
}
folder() { echo "$repo"/.cache/kills/pods-*; }
whole_passed() { says "kills: passed: the judge ended with 0"; }
# The calls about the router and the engines' Pods, and the runs of the program that kills, in their order.
order() {
  grep -E "^kills |^kubectl .* (delete pod|apply -f deploy/router)|^curl " "$CALLS" |
    sed -e "s/^kubectl --kubeconfig [^ ]* /kubectl /" -e 's/^kills .*/kills/' -e 's/^curl .*/curl/'
}

if part pods-runs; then
pods_copy && pods
is "the three runs of Pods as wanted pass" ends 0 "kills: passed: the judge ended with 0"
is "100 kills of the right version and 10 of each wrong one" diff \
  <(grep '^kills ' "$CALLS" | sed 's/.* -kills \([0-9]*\) -out [^ ]*/\1/') <(printf '%s\n' 100 "10 -break-rule-1" "10 -break-rule-4")
is "each with the node, its own kubeconfig and the real model in the Pod" test "$(grep -cE "^kills -node $cluster-control-plane \
-kubeconfig $tmp/t/[^ ]* -pod deploy/engine.yaml -engine-addresses 127.0.0.1:23100,127.0.0.1:23101 -router-address 127.0.0.1:23102 \
-model /model/0123 -sizes smollm2 -tokens reference/tokens.json -sampled reference/sampled.json " "$CALLS")" = 3
is "the judge is asked about Pods" diff <(grep '^verdict ' "$CALLS" | sed 's/ [^ ]*records[^ ]*//;s/ \.cache[^ ]*//') \
  <(printf 'verdict kills pods%s reference/tokens.json reference/sampled.json\n' "" " rule-1" " rule-4")
round=("kubectl delete pod router engine-0 engine-1 --ignore-not-found --wait=true" "kubectl apply -f deploy/router.yaml" curl kills)
is "a new router before each run, and it is waited for" diff <(order) <(printf '%s\n' "${round[@]}" "${round[@]}" "${round[@]}")
is "engine and router are built for the node's processor" test \
  "$(grep -cE "^go build -trimpath -buildvcs=false -o $tmp/t/[^ ]*/image/(engine|router) ./cmd/" "$CALLS")" = 2 \
  -a "$(grep -cxE 'GOOS=linux|GOARCH=arm64' "$CODES/goenv")" = 4
is "and the image holds those two programs" diff "$CODES/context" <(printf 'engine\nrouter\n')
is "the cluster mounts the folder of the model file itself" grep -qF "hostPath: $(cd "$repo/.cache/hf/blobs" && pwd -P), containerPath: /model" "$CODES/config"
is "the node is asked whether it has the model" grep -qx "docker exec $cluster-control-plane test -s /model/0123" "$CALLS"
is "the image is loaded into the cluster" grep -qx "kind load docker-image same-tokens:kills --name $cluster" "$CALLS"
is "the Services are applied" grep -qE "^kubectl .* apply -f deploy/services.yaml" "$CALLS"
is "every kubectl has the kubeconfig of this call" test \
  "$(grep -c '^kubectl ' "$CALLS")" = "$(grep -c "^kubectl --kubeconfig $tmp/t/" "$CALLS")"
is "and so has the making of the cluster" grep -q "^kind create cluster --name $cluster --kubeconfig $tmp/t/" "$CALLS"
is "after the last run the cluster and the image are deleted, and only those" cleaned
is "no log of a Pod is kept of a run that passed" test -z "$(find "$repo/.cache/kills" -name '*-pod-*')"
is "the records are in passed-pods" test -s "$repo/.cache/kills/passed-pods/right.json" -a ! -e "$(folder)"
is "and not where those of processes are" test ! -e "$(passed)"
is "which is said" says "are in .cache/kills/passed-pods"

pods_copy && pods right
is "the right version alone ends with 0" ends 0 "kills: this part passed: the judge ended with 0 for the right version"
is "and runs no other" test "$(calls kills)" = 1
is "and does not say that everything passed" eval '! whole_passed'
is "and keeps its records in a folder of its own" test -s "$(folder)/right.json" -a ! -e "$repo/.cache/kills/passed-pods"
is "and cleans up" cleaned
pods_copy && pods wrong
is "the wrong versions alone end with 0" ends 0 "kills: this part passed: the judge ended with 1 for each wrong one"
is "and run no other" diff <(grep '^kills ' "$CALLS" | sed 's/.* -kills \([0-9]*\) -out [^ ]*/\1/') <(printf '10 -break-rule-%s\n' 1 4)
is "and do not say that everything passed" eval '! whole_passed'
is "and keep their records in a folder of their own" test -s "$(folder)/rule-4.json" -a ! -e "$repo/.cache/kills/passed-pods"
fi

# pods_want CODE WHAT TEXT [FILE VALUE]...: one call of the kills of Pods with those files in $CODES.
pods_want() {
  local code=$1 what=$2 text=$3
  shift 3
  pods_copy
  while (($#)); do with "$1" "$2" && shift 2; done
  pods
  is "$what: it ends with $code" ends "$code" "$text"
}
# Kept: the logs of the three Pods, fetched before the cluster was deleted.
logs_kept() {
  local pod
  for pod in engine-0 engine-1 router; do
    grep -qx "the log of $pod" "$(folder)/$1-pod-$pod.log" || return 1
  done
  [[ $(grep -n "^kubectl .* logs $pod" "$CALLS" | head -1 | cut -d: -f1) -lt $(grep -n '^kind delete' "$CALLS" | cut -d: -f1) ]]
}

if part pods-ends; then
pods_want 1 "the judge's 1 for the right version of Pods" "not as wanted: right: the judge ended with 1, want 0" judge-right 1
is "and the other two are run all the same" test "$(calls kills)" = 3
is "and the logs of the Pods are kept" logs_kept right
is "of no other run" test -z "$(find "$(folder)" -name 'rule-*-pod-*')"
is "and the cluster is deleted" cleaned
is "and the records stay in their own folder" test -s "$(folder)/right.json" -a ! -e "$repo/.cache/kills/passed-pods"
pods_want 2 "a refused right version of Pods" "not as wanted: right: the judge ended with 2, want 0" judge-right 2
for name in rule-1 rule-4; do
  pods_want 1 "a wrong version of Pods that passes, $name" "not as wanted: $name: the judge ended with 0, want 1" "judge-$name" 0
  is "and its logs are kept" logs_kept "$name"
  is "and the cluster is deleted" cleaned
  pods_want 2 "a wrong version of Pods that is refused, $name" "not as wanted: $name: the judge ended with 2, want 1" "judge-$name" 2
done
for name in "${names[@]}"; do
  pods_want 2 "no record of $name of Pods" "not as wanted: $name: no record" "kills-$name" 2 "norecord-$name" ""
  is "and its logs are kept" logs_kept "$name"
  is "and the other two are run all the same" test "$(calls kills)" = 3 -a "$(calls verdict)" = 2
  is "and the cluster is deleted" cleaned
done
pods_copy && with judge-right 1 && pods right
is "a part that did not pass says so" ends 1 "not as wanted: right"
is "and cleans up" cleaned
fi

if part pods-cluster; then
pods_copy && echo "$cluster" >"$CODES/clusters" && pods
is "a cluster of that name that was there before is refused" ends 2 "there is a cluster $cluster already"
is "and not touched" test "$(grep -cE '^(kind (create|delete|load)|docker (build|rmi|exec)|kubectl )' "$CALLS")" = 0 -a "$(<"$CODES/clusters")" = "$cluster"
pods_copy && echo other >"$CODES/clusters" && pods
is "another cluster stays" grep -qx other "$CODES/clusters"
is "and this run passes beside it" ends 0 "kills: passed"
pods_want 2 "an image of that name that was there before" "there is an image same-tokens:kills already" image theirs
is "is not touched" test "$(grep -cE '^(kind (create|delete)|docker (build|rmi))' "$CALLS")" = 0 -a "$(<"$CODES/image")" = theirs
is "and the command that removes it is said" says "docker rmi same-tokens:kills"
pods_want 2 "an image that cannot be built" "building the image failed" fail-docker-build ""
is "is not removed, as there is none" eval '! image_removed && ! says "the image is still there"'
pods_want 2 "images that cannot be listed" "asking Docker for its images failed" fail-docker-images ""
is "and nothing is made or removed" test "$(grep -cE '^(kind (create|delete)|docker (build|rmi))' "$CALLS")" = 0
pods_want 2 "a cluster that somebody else made just now" "making the cluster $cluster failed" taken ""
is "is not deleted" test "$(deletes)" = 0 -a "$(calls kills)" = 0
is "and the image that was built is removed" image_removed
pods_want 2 "a cluster that cannot be made" "making the cluster $cluster failed" fail-kind-create ""
is "what it left is deleted" cleaned
is "and nothing runs in it" test "$(calls kills)" = 0
for step in "docker-build|building the image failed" "kind-load|loading the image into the cluster failed" \
  "docker-exec|the node has no model" "kubectl-wait|the cluster has no account" "kubectl-apply|applying deploy/services.yaml failed"; do
  pods_want 2 "${step%%|*} fails" "${step#*|}" "fail-${step%%|*}" ""
  is "and no run is made" test "$(calls kills)" = 0
  is "and nothing is left" eval 'no_cluster && no_temporary && [[ ! -e $repo/.cache/engine.lock ]]'
  if [[ $step != docker-build* ]]; then is "after deleting what was made" cleaned; fi
done
for broken in "curl-body engine: not a router" "fail-curl-router x" "fail-kubectl-delete x"; do
  # shellcheck disable=SC2086 # a file and its value
  pods_want 2 "no new router, ${broken%% *}" "not as wanted: right: no new router" "${broken%% *}" "${broken#* }"
  is "and no kills are made without one" test "$(calls kills)" = 0
  is "and the cluster is deleted" cleaned
done
pods_want 2 "a cluster that cannot be deleted" "kind delete cluster --name $cluster" fail-kind-delete ""
is "does not pass" eval '! whole_passed && [[ ! -e $repo/.cache/kills/passed-pods ]]'
is "and the image is removed all the same" image_removed
pods_want 2 "a list of clusters that fails" "listing the clusters failed" fail-kind-get ""
is "and nothing is made" test "$(grep -cE '^(kind (create|delete)|docker build)' "$CALLS")" = 0
pods_want 2 "Docker that does not answer" "asking Docker" fail-docker-version ""
pods_want 2 "a processor that is not known" "Docker runs on 'riscv64'" arch riscv64
pods_copy && with arch amd64 && pods
is "on amd64 the image is built for amd64" test "$(grep -cx GOARCH=amd64 "$CODES/goenv")" = 2
pods_copy && rm "$repo/.cache/hf/blobs/0123" && pods
is "without the model nothing is made" ends 2 "run 'make reference'"
is "and no cluster" test "$(grep -cE '^(kind create|docker build)' "$CALLS")" = 0
pods_copy && echo "another model" >"$repo/.cache/hf/blobs/0123" && pods
is "a model with another sha256 is not taken" ends 2 "run 'make reference'"
is "and nothing is made with it" test "$(grep -cE '^(kind create|docker build)' "$CALLS")" = 0
for name in engine router; do
  pods_want 2 "a build of cmd/$name for Pods that fails" "building cmd/$name failed" go "$name"
  is "and makes nothing" test "$(grep -cE '^(kind create|docker build)' "$CALLS")" = 0
done
pods_copy && : >"$repo/.cache/engine.lock" && pods
is "while make engine or another kills runs, the call is turned away" ends 2 "is running"
is "and leaves the other's lock and makes nothing" test -e "$repo/.cache/engine.lock" -a "$(grep -c . "$CALLS")" = 0
pods_copy && PATH=$tmp/tools:$PATH && status=0 && { TMPDIR=$tmp/t bash "$repo/scripts/kills.sh" pods >&- 2>"$tmp/out" || status=$?; }
PATH=${PATH#"$tmp/tools:"}
is "Pods with standard output closed end with 2" ends 2 "writing to standard output failed"
is "and leave no cluster" no_cluster
pods_copy
# GitHub's runner ignores the signal of a closed pipe from the start, and bash cannot undo that. Then this test would
# pass without the line in kills.sh that it is for. So perl turns the signal on again.
{ PATH=$tmp/tools:$PATH TMPDIR=$tmp/t perl -e '$SIG{PIPE} = "DEFAULT"; exec @ARGV or exit 3' \
  "$repo/scripts/kills.sh" pods 2>&1 || echo "$?" >"$CODES/status"; } | head -n 2 >"$tmp/out"
is "into a pipe that is closed early they end with 2" test "$(cat "$CODES/status")" = 2
is "and leave no cluster either" no_cluster
fi

if part pods-signals; then
# AT is the file of $CODES that makes the call hang: a run in the middle, or the making of what is deleted.
for stopped in "INT ends hang-rule-1" "TERM ends hang-rule-1" "HUP ends hang-rule-1" "TERM deaf hang-rule-1" \
  "TERM ends hang-kind-create" "TERM ends hang-docker-build"; do
  read -r signal kind at <<<"$stopped"
  pods_copy && with "$at" "$kind" && mkfifo "$CODES/ready" && exec 9<>"$CODES/ready"
  set -m
  PATH=$tmp/tools:$PATH TMPDIR=$tmp/t "$repo/scripts/kills.sh" pods >"$tmp/out" 2>&1 &
  script=$!
  set +m
  is "$at is reached" read -r -t 60 -u 9
  kill -"$signal" "$script"
  status=0 && { wait "$script" || status=$?; }
  is "stopped with $signal at $at, a program that $kind: it ends with 2" test "$status" = 2
  is "and nothing goes on running" all_gone
  is "without waiting for the program to end by itself" test ! -e "$CODES/ran-out"
  is "and no temporary folder and no lock stays" eval 'no_temporary && [[ ! -e $repo/.cache/engine.lock ]]'
  is "and the cluster is not there" no_cluster
  case $at in
    hang-rule-1)
      is "the cluster and the image are deleted" cleaned
      is "after the logs of the Pods are kept" logs_kept rule-1
      is "and no run comes after it" test "$(calls kills)" = 2
      ;;
    hang-kind-create) is "the half made cluster is deleted" cleaned ;;
    hang-docker-build) is "no cluster was made, and none is deleted" test "$(deletes)" = 0 ;;
  esac
  exec 9>&-
done
# Ctrl-C while the cluster or the image is deleted, on the way out after a failure and at the end of the runs. It
# goes to the whole group, as from a terminal. TERM after it, as a system does that shuts down.
for during in "kind-delete|after a failure|fail-kind-load|2" "kind-delete|at the end||0" \
  "docker-rmi|after a failure|fail-kind-load|2" "docker-rmi|at the end||0"; do
  IFS='|' read -r slow when fail code <<<"$during"
  pods_copy && with "slow-$slow" "" && mkfifo "$CODES/ready" "$CODES/release" && exec 9<>"$CODES/ready" 8<>"$CODES/release"
  [[ -z $fail ]] || with "$fail" ""
  set -m
  PATH=$tmp/tools:$PATH TMPDIR=$tmp/t "$repo/scripts/kills.sh" pods >"$tmp/out" 2>&1 &
  script=$!
  set +m
  is "$slow $when is reached" read -r -t 60 -u 9
  kill -INT -- "-$script"
  # A script that wrongly ends at the first signal can be gone by now. The checks below say so, not this kill.
  kill -TERM -- "-$script" 2>/dev/null || true
  echo >&8
  status=0 && { wait "$script" || status=$?; }
  is "signals during $slow $when: it ends with $code" test "$status" = "$code"
  is "the cluster and the image are deleted all the same $when" cleaned
  exec 9>&- 8>&-
done
fi
