// The engines as Pods in a kind cluster: how one is made, asked for its state,
// killed, looked at and removed. The cluster, its Services and the router are
// there before this program starts, see deploy/. What it takes to reach the
// cluster and its node is in cluster.go.
//
// If it were wrong, the record could tell of a kill that did not happen as
// written: a polite one, the death of another process, or the words about
// another Pod.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// mostPodCut is the last cut with Pods: of 64 tokens about 24 are then still to
// be calculated, so that the engine cannot finish an answer between saying its
// state and the signal.
const mostPodCut = 40

// How long the three things take that are waited for. They only matter when
// something is wrong. A test sets them short.
var (
	readyWithin   = 3 * time.Minute // a new Pod loads the model
	endWithin     = time.Minute     // the kubelet says how a killed Pod ended
	commandWithin = time.Minute     // one command of kubectl or on the node
)

// words is what the kubelet says of a Pod, in the order the judge wants it: uid,
// phase, exit code, reason and restarts.
const words = "jsonpath={.metadata.uid} {.status.phase} " +
	"{.status.containerStatuses[0].state.terminated.exitCode} " +
	"{.status.containerStatuses[0].state.terminated.reason} " +
	"{.status.containerStatuses[0].restartCount}"

type podsConfig struct {
	node, kubeconfig string
	template         string // the file of an engine's Pod
	engines          [2]string
	router           string
}

// pod is one engine in the cluster.
type pod struct {
	cluster   *cluster
	name, uid string
	listens   string // its Service, from this machine
	number    int    // of its process on the node
	// One connection that is kept, so that the state right before a kill goes
	// over a connection that is open already.
	kept *http.Client
}

// pods reaches the cluster and the router, and makes the two engine Pods. stop
// ends the shell on the node. Pods stay: after a run that was cut short they go
// away with the cluster.
func (r *rig) pods(ctx context.Context, c config) (stop func(), err error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	stop = func() {}
	template, err := os.ReadFile(c.pods.template)
	if err != nil {
		return stop, fmt.Errorf("reading the template of an engine's Pod: %w", err)
	}
	var manifests [2]string
	for slot := range manifests {
		if manifests[slot], err = manifest(string(template), slot, c); err != nil {
			return stop, fmt.Errorf("-pod %s: %w", c.pods.template, err)
		}
	}
	cl, err := reach(ctx, c.pods.node, c.pods.kubeconfig)
	if err != nil {
		return stop, err
	}
	stop = cl.shell.close
	if err := routerThere(ctx, c.pods.router); err != nil {
		return stop, fmt.Errorf("-router-address: %w", err)
	}
	r.router = "http://" + c.pods.router
	r.mostCut = min(mostPodCut, r.want.Length-1)
	r.start = func(ctx context.Context, slot int) (engine, string, error) {
		return cl.startPod(ctx, podName(slot), manifests[slot], c.pods.engines[slot])
	}
	for slot := range r.engines {
		if _, err := r.replace(ctx, slot); err != nil {
			return stop, err
		}
	}
	return stop, nil
}

// podName is the name of the Pod and of its Service, which deploy/ gives.
func podName(slot int) string { return fmt.Sprintf("engine-%d", slot) }

// manifest fills the template in for one engine. Each place must be there: a
// switch that reaches no engine would pass for one that changes nothing.
func manifest(template string, slot int, c config) (string, error) {
	var switches strings.Builder
	for _, s := range c.switches {
		fmt.Fprintf(&switches, ", %q", s)
	}
	for _, place := range []struct{ name, value string }{
		{"NAME", podName(slot)}, {"MODEL", c.model}, {"SIZES", c.sizes}, {"SWITCHES", switches.String()},
	} {
		if !strings.Contains(template, "{"+place.name+"}") {
			return "", fmt.Errorf("the template has no place {%s}", place.name)
		}
		template = strings.ReplaceAll(template, "{"+place.name+"}", place.value)
	}
	return template, nil
}

// startPod makes the Pod, waits until /state answers and says who it is, and
// finds the number of its process. The number is found now, before any question,
// so that nothing but the kill comes after the state right before the kill.
func (c *cluster) startPod(ctx context.Context, name, manifest, address string) (engine, string, error) {
	// The uid is taken from the answer to the making, so it cannot be of another Pod.
	uid, err := c.kubectl(ctx, manifest, "create", "-f", "-", "-o", "jsonpath={.metadata.uid}")
	if err == nil && uid == "" {
		err = errors.New("kubectl gave no uid")
	}
	if err != nil {
		return nil, "", fmt.Errorf("making the Pod %s: %w", name, err)
	}
	p := &pod{cluster: c, name: name, uid: uid, listens: address,
		kept: &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 1}}}
	state, err := p.ready(ctx)
	if err == nil {
		p.number, err = c.processNumber(ctx, uid)
	}
	if err != nil {
		return nil, "", fmt.Errorf("starting the Pod %s at %s: %w%s", name, address, err, c.about(name))
	}
	return p, state.Engine, nil
}

// ready waits until the engine answers. The port opens when the model is
// loaded, and until then the connection is refused.
func (p *pod) ready(ctx context.Context) (wire.State, error) {
	ctx, cancel := context.WithTimeout(ctx, readyWithin)
	defer cancel()
	for {
		state, err := p.state(ctx)
		if err == nil {
			return state, nil
		}
		select {
		case <-ctx.Done():
			return state, fmt.Errorf("waiting for it to be ready, for at most %v: %w, last: %v", readyWithin, ctx.Err(), err)
		case <-time.After(pause):
		}
	}
}

func (p *pod) address() string { return p.listens }

func (p *pod) state(ctx context.Context) (wire.State, error) {
	return readState(ctx, p.kept, p.listens)
}

// kill sends signal 9 to the process on the node, through the shell that is
// open. "kubectl delete --force" would send signal 15 first.
func (p *pod) kill(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, commandWithin)
	defer cancel()
	if err := p.cluster.shell.run(ctx, fmt.Sprintf("kill -9 %d", p.number)); err != nil {
		return fmt.Errorf("killing the Pod %s, process %d on the node: %w", p.name, p.number, err)
	}
	return nil
}

// ended waits for the kubelet's words about the killed Pod and writes them down
// as they are. Whether they are those of signal 9 is for the judge.
//
// Did the kill hit the engine? A process is asked for its mark at its address
// for that (silent). A Pod is not: the words, under the uid of the Pod that was
// made, say that its one container has ended, and the engine is all that runs in
// it. Its address is a Service, so who answers there, or takes a question and
// says nothing, is up to the cluster's network and not to the engine.
func (p *pod) ended(ctx context.Context, k *kills.Kill) error {
	ctx, cancel := context.WithTimeout(ctx, endWithin)
	defer cancel()
	last := ""
	for {
		said, err := p.cluster.kubectl(ctx, "", "get", "pod", p.name, "-o", words)
		switch {
		case ctx.Err() != nil:
			return fmt.Errorf("waiting for the Pod %s to have ended, the kubelet says %q: %w", p.name, last, ctx.Err())
		case err != nil:
			return fmt.Errorf("asking how the Pod %s ended: %w", p.name, err)
		}
		last = said
		fields := strings.Fields(said)
		if len(fields) > 0 && fields[0] != p.uid {
			return fmt.Errorf("the Pod %s has the uid %s now, the killed one had %s", p.name, fields[0], p.uid)
		}
		// All five words are there once the container has ended.
		if len(fields) == 5 && slices.Contains([]string{"Failed", "Succeeded"}, fields[1]) {
			k.Pod = strings.Join(fields, " ")
			return nil
		}
		select {
		case <-ctx.Done(): // said at the top, after one more look
		case <-time.After(pause):
		}
	}
}

// remove deletes the Pod and waits until it is gone, so that its name is free.
func (p *pod) remove(ctx context.Context) error {
	p.kept.CloseIdleConnections()
	if _, err := p.cluster.kubectl(ctx, "", "delete", "pod", p.name, "--wait=true"); err != nil {
		return fmt.Errorf("removing the Pod %s: %w", p.name, err)
	}
	return nil
}
