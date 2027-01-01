#!/usr/bin/env bash
# The kills: that an answer carried on from a killed engine to another one changes no token and no fingerprint.
# Usage: kills.sh processes           179 kills with the right version and 20 with each of the two wrong ones,
#                                     each run held against the reference by the judge. The tiny model, no
#                                     download and no Docker.
#        kills.sh pods [right|wrong]  100 kills of Pods in kind with the real model, and 10 with each wrong one.
#                                     "right" or "wrong" makes only that part of it, for the jobs on GitHub.
#                                     Needs Docker, kind, kubectl and the model ("make reference").
#
# Why: the judge looks at one record. Somebody has to make the three records the same way each time, and to say
# which end of the judge each of them must have.
# What would go wrong if it were wrong: a run that was refused, or a wrong version that was not caught, could
# end green. So it passes only when the judge ends with exactly 0 for the right version and with exactly 1 for
# each wrong one. A run is never tried again: its record stays, to be looked at.
#
# Pods: the cluster same-tokens-kills and the image same-tokens:kills are made here and deleted at the end, also
# after a failure or a signal. A cluster or an image of that name that is there already is somebody else's: it
# is refused.
# The lock is that of engine.sh and together.sh, so "make engine", "make engine-speed", "make together" and
# another "make kills" in this folder are turned away: each of them takes most of the processors and memory,
# and engine-speed measures. The kills of processes are small and take no lock.
#
# Records: each call writes into a new folder under .cache/kills. When all three were as wanted, that folder
# becomes .cache/kills/passed (Pods: passed-pods), in place of the one before. Else it stays under its own
# name, and a part of a run always does. A run of Pods that is not as wanted leaves their logs there.
#
# Exit code 0: passed. 1: judged and not as wanted. 2: could not run, or the judge refused a run.
set -euo pipefail
# With CDPATH set, cd could go to another folder of the same name.
CDPATH='' cd "$(dirname "${BASH_SOURCE[0]}")/.."

stop() {
  echo "kills: $*" >&2 || true # the code matters more than the words
  exit 2
}
# Standard output that cannot be written to means nothing was told: that is 2, not the 1 of a failed echo.
say() { echo "$@" || stop "writing to standard output failed"; }
usage="usage: kills.sh processes | pods [right|wrong]"
where=${1:-} part=${2:-}
case $where/$part/$# in
  processes//1 | pods//1 | pods/right/2 | pods/wrong/2) ;;
  *) stop "$usage" ;;
esac

# As in together.sh: settings from outside could build another program.
unset GOMAXPROCS GOGC GOMEMLIMIT GODEBUG GOFLAGS GOOS GOARCH GOAMD64 GOARM64 GOEXPERIMENT GOTMPDIR
export GOENV=off CGO_ENABLED=0

# Each program runs in a group of its own, so that one signal reaches all it started: a build its compilers,
# the program that kills its engines and its router. Ctrl-C then reaches only this script, which stops them.
# It waits only with "wait", which ends at once when a signal comes.
tmp='' group='' locked='' cluster_made='' image_made='' current=''
cluster=same-tokens-kills image=same-tokens:kills node=same-tokens-kills-control-plane
child() {
  local status=0
  set -m
  "$@" </dev/null &
  group=$!
  set +m
  wait "$group" || status=$?
  kill -KILL -- "-$group" 2>/dev/null || true # what it left behind
  group=''
  return "$status"
}
# The one place that runs kubectl: without --kubeconfig it would act on whatever cluster the user has chosen.
kubectl_ours() { kubectl --kubeconfig "$tmp/kubeconfig" "$@"; }
kube() { child kubectl_ours "$@"; }

# What the Pods of the run "$current" said, kept before they and the cluster are gone. Nothing here may stop the
# script: it is also called on the way out.
save_logs() {
  local pod
  [[ -n $cluster_made && -n $current ]] || return 0
  for pod in engine-0 engine-1 router; do
    kubectl_ours logs "$pod" --request-timeout=20s </dev/null \
      >"$records/$current-pod-$pod.log" 2>&1 || true
  done
  current=''
}

# Deletes the cluster and the image, when this call made them, and nothing else. Whoever calls it ignores the
# signals before. kind and docker do not: in groups of their own, a Ctrl-C at the terminal does not reach them.
remove_made() {
  local status=0
  if [[ -n $cluster_made ]]; then
    cluster_made=''
    # With the kubeconfig: without it kind would write into the user's own.
    child kind delete cluster --name "$cluster" --kubeconfig "$tmp/kubeconfig" >"$tmp/delete" 2>&1 || {
      cat "$tmp/delete" >&2 || true
      echo "kills: the cluster is still there: run 'kind delete cluster --name $cluster'" >&2 || true
      status=2
    }
  fi
  # A build that failed or was stopped may have left no image.
  if [[ -n $image_made ]] && ! { docker images --quiet "$image" </dev/null >"$tmp/delete" 2>&1 && [[ ! -s $tmp/delete ]]; }; then
    image_made=''
    child docker rmi "$image" >"$tmp/delete" 2>&1 || {
      cat "$tmp/delete" >&2 || true
      echo "kills: the image is still there: run 'docker rmi $image'" >&2 || true
      status=2
    }
  fi
  return "$status"
}

# TERM first, so that the program can end what it started. After 5 seconds what is still there is killed.
# shellcheck disable=SC2329 # the trap calls it
leave() {
  local status=$? left i
  [[ $status != 0 || ${ended-} ]] || status=2 # stopped half way
  trap '' INT TERM HUP PIPE # a second Ctrl-C must not end this before the cluster and the folder are gone
  # jobs -p: a signal can come when a program is running and its number is not kept yet.
  for left in $group $(jobs -p); do
    kill -TERM -- "-$left" 2>/dev/null || true
    for ((i = 0; i < 50; i++)); do
      kill -0 -- "-$left" 2>/dev/null || break
      sleep 0.1
    done
    kill -KILL -- "-$left" 2>/dev/null || true
    wait "$left" 2>/dev/null || true
  done
  ((!status)) || save_logs
  remove_made || status=2
  [[ -z $locked ]] || rm -f "$locked"
  [[ -z $tmp ]] || rm -rf "$tmp"
  exit "$status"
}
trap leave EXIT
trap 'exit 2' INT TERM HUP
trap '' TTOU # a program in another group may write to the terminal
trap '' PIPE # a reader that leaves must not end this before the cluster is gone: the write fails, and says 2

# build COMMAND FOLDER [SETTING...]: without paths and version control in it, the same source gives the same
# program.
build() {
  local command=$1 folder=$2
  shift 2
  child env "$@" go build -trimpath -buildvcs=false -o "$folder/$command" "./cmd/$command" ||
    stop "building cmd/$command failed"
}

# Everything about Pods that needs no cluster yet: what would be refused is refused before anything is made.
before_pods() {
  local tool arch want file
  for tool in docker kind kubectl curl; do
    command -v "$tool" >/dev/null || stop "$tool is not on the PATH"
  done
  mkdir -p .cache || stop "making .cache failed"
  # A file made with set -C: only one process can make it (see together.sh, where this is from).
  if ! (set -C && : >.cache/engine.lock) 2>/dev/null; then
    stop ".cache/engine.lock is there: one of 'make engine', 'make engine-speed', 'make engine-tables', \
'make engine-price', 'make together', 'make kills' and 'make second-server' is running. If none is, remove it: rm -r .cache/engine.lock"
  fi
  locked=.cache/engine.lock

  # The model is known by its sha256, not by where the library keeps it.
  want=$(sed -n 's/^ *"sha256": "\([0-9a-f]\{64\}\)",$/\1/p' reference/tokens.json) && [[ -n $want ]] ||
    stop "reading the sha256 of the model in reference/tokens.json failed"
  model=''
  while IFS= read -r file; do
    if [[ $(shasum -a 256 "$file" | cut -d' ' -f1) == "$want" ]]; then
      model=$file
      break
    fi
  done < <([[ ! -d .cache/hf ]] || find -L .cache/hf -type f -name model.safetensors)
  [[ -n $model ]] || stop "no model with sha256 $want under .cache/hf: run 'make reference'"
  # The library's file is a link into another folder, and the cluster mounts the folder of the file itself.
  model=$(readlink -f "$model") || stop "following the link of the model failed"

  child kind get clusters >"$tmp/clusters" || stop "listing the clusters failed"
  ! grep -qxF "$cluster" "$tmp/clusters" ||
    stop "there is a cluster $cluster already, and it is not touched. If nothing uses it: \
kind delete cluster --name $cluster"
  child docker version --format '{{.Server.Arch}}' >"$tmp/arch" || stop "asking Docker for its processor failed"
  arch=$(<"$tmp/arch")
  [[ $arch == amd64 || $arch == arm64 ]] || stop "Docker runs on '$arch', want amd64 or arm64"
  # One that is there is somebody else's: building would take its name away, and the end would delete it.
  child docker images --quiet "$image" >"$tmp/images" || stop "asking Docker for its images failed"
  [[ ! -s $tmp/images ]] ||
    stop "there is an image $image already, and it is not touched. If nothing uses it: docker rmi $image"
  mkdir "$tmp/image" || stop "making a folder for the image failed"
  build engine "$tmp/image" GOOS=linux GOARCH="$arch"
  build router "$tmp/image" GOOS=linux GOARCH="$arch"
}

# The image, the cluster and the Services. The routers and the engines come with each run.
make_cluster() {
  local folder=${model%/*} name=${model##*/} failed=0
  # Set before the making: a signal can leave a half made one.
  image_made=1
  child docker build --quiet -t "$image" -f deploy/Dockerfile "$tmp/image" || stop "building the image failed"
  sed "s|MODELDIR|$folder|" deploy/cluster.yaml >"$tmp/cluster.yaml" || stop "filling in deploy/cluster.yaml failed"
  say "kills: making the cluster $cluster"
  cluster_made=1
  child kind create cluster --name "$cluster" --kubeconfig "$tmp/kubeconfig" --config "$tmp/cluster.yaml" \
    --wait 120s >"$records/cluster.log" 2>&1 || failed=1
  if ((failed)); then
    shown "$records/cluster.log"
    # Somebody made one of that name since we looked: theirs.
    ! grep -q 'already exist' "$records/cluster.log" || cluster_made=''
    stop "making the cluster $cluster failed"
  fi
  child kind load docker-image "$image" --name "$cluster" || stop "loading the image into the cluster failed"
  # Colima shows an empty folder, with no error, for one that is not under the home folder.
  child docker exec "$node" test -s "/model/$name" ||
    stop "the node has no model at /model/$name: with Colima, $folder must be under the home folder"
  # A Pod that is made before the account is there is refused.
  kube wait --for=create serviceaccount/default --timeout=60s || stop "the cluster has no account for its Pods"
  kube apply -f deploy/services.yaml || stop "applying deploy/services.yaml failed"
}

# A router that was asked before can be at the other engine, so each run has a new one. A run that failed leaves
# its engines' Pods, which would be in the way of the next one.
new_router() {
  kube delete pod router engine-0 engine-1 --ignore-not-found --wait=true &&
    kube apply -f deploy/router.yaml &&
    child curl --silent --show-error --noproxy '*' --max-time 5 --retry 60 --retry-delay 1 --retry-all-errors \
      -o "$tmp/state" http://127.0.0.1:23102/state &&
    [[ $(<"$tmp/state") == 'router: '* ]]
}

tmp=$(mktemp -d "${TMPDIR:-/tmp}/kills.XXXXXX") || stop "making a temporary folder failed"
export TMPDIR=$tmp # what go build leaves behind when it is stopped goes too
if [[ $where == pods ]]; then
  before_pods
  kills_args=(-node "$node" -kubeconfig "$tmp/kubeconfig" -pod deploy/engine.yaml
    -engine-addresses "127.0.0.1:23100,127.0.0.1:23101" -router-address 127.0.0.1:23102
    -model "/model/${model##*/}" -sizes smollm2)
  reference=(reference/tokens.json reference/sampled.json) passed=.cache/kills/passed-pods
else
  build engine "$tmp"
  build router "$tmp"
  kills_args=(-engine "$tmp/engine" -router "$tmp/router" -model reference/tiny/model.safetensors -sizes tiny)
  reference=(reference/tiny/tokens.json reference/tiny/sampled.json) passed=.cache/kills/passed
fi
build kills "$tmp"
build verdict "$tmp"

# A folder of its own for each call, so that two calls at once do not mix their records.
mkdir -p .cache/kills || stop "making .cache/kills failed"
records=$(mktemp -d ".cache/kills/$where-XXXXXX") || stop "making a folder for the records failed"
say "kills: the records and what is said are written to $records"

worst=0 unwanted=()
# not_as_wanted CODE TEXT: keeps it for the end. The worst code wins.
not_as_wanted() {
  worst=$(($1 > worst ? $1 : worst))
  unwanted+=("$2")
  save_logs # before the next run takes the Pods away
}
shown() { cat "$1" || stop "writing $1 to standard output failed"; }

# run NAME WANT KILLS [FLAG]: one record of KILLS kills, and the judge's look at it, which must end with WANT.
# NAME is "right", or the word the judge knows the wrong version by.
run() {
  local name=$1 want=$2 kills=$3 broken=() flags=() made=0 judged=0 started=$SECONDS load
  local record=$records/$name.json
  if [[ $name != right ]]; then
    broken=("$name") flags=("-break-$name")
  fi
  current=$name
  load=$(LC_ALL=C uptime | sed 's/.*averages*: *//') || load='not read: uptime failed'
  say "== $name: $kills kills with signal 9, load before: $load"
  if [[ $where == pods ]] && ! new_router >"$records/$name.log" 2>&1; then
    shown "$records/$name.log"
    not_as_wanted 2 "$name: no new router"
    return
  fi
  child "$tmp/kills" "${kills_args[@]}" -tokens "${reference[0]}" -sampled "${reference[1]}" -kills "$kills" \
    -out "$record" ${flags[@]+"${flags[@]}"} >>"$records/$name.log" 2>&1 || made=$?
  shown "$records/$name.log"
  if ((made != 0)) || [[ ! -s $record ]]; then
    not_as_wanted 2 "$name: no record: the program that kills ended with $made"
    return
  fi
  child "$tmp/verdict" kills "$where" ${broken[@]+"${broken[@]}"} "${reference[@]}" "$record" >"$records/$name.txt" 2>&1 || judged=$?
  shown "$records/$name.txt"
  say "took $((SECONDS - started)) s"
  if ((judged == want)); then
    current='' # as wanted: nothing of it is to be explained
    return
  fi
  # 0 and 1 are verdicts. Every other code means that there is none.
  not_as_wanted $((judged <= 1 ? 1 : 2)) "$name: the judge ended with $judged, want $want"
}

if [[ $where == processes ]]; then
  run right 0 179
  run rule-1 1 20
  run rule-4 1 20
else
  make_cluster
  if [[ $part != wrong ]]; then run right 0 100; fi
  if [[ $part != right ]]; then
    run rule-1 1 10
    run rule-4 1 10
  fi
  trap '' INT TERM HUP # the end has begun: the cluster must go whole
  remove_made || not_as_wanted 2 "the cluster or the image could not be deleted"
fi

for text in ${unwanted[@]+"${unwanted[@]}"}; do
  echo "kills: not as wanted: $text" >&2 || true
done
# A part must not be taken for the whole.
if ((!worst)); then
  case $part in
    right) say "kills: this part passed: the judge ended with 0 for the right version. The wrong ones were not run." ;;
    wrong) say "kills: this part passed: the judge ended with 1 for each wrong one. The right version was not run." ;;
    *) say "kills: passed: the judge ended with 0 for the right version and with 1 for each wrong one" ;;
  esac
fi

# A run that passed takes the place of the one that passed before: nothing in them is left to explain, and
# they are large. One that did not pass stays for good. Only one call at a time may change "passed": a file
# made with set -C can be made by one only. A call that does not get it keeps its own folder.
if ((!worst)) && [[ -z $part ]]; then
  trap '' INT TERM HUP # nothing runs any more, and the lock must not be left behind
  lock=.cache/kills/passed.lock
  if (set -C && : >"$lock") 2>/dev/null; then
    moved=0
    { rm -rf "$passed" && mv "$records" "$passed"; } || moved=$?
    rm "$lock"
    ((moved == 0)) || stop "moving $records to $passed failed"
    records=$passed
  else
    say "kills: $lock is there, so the records keep their own folder. If no other call is running, remove it."
  fi
fi
say "kills: the records and what was said are in $records"
ended=1
exit "$worst"
