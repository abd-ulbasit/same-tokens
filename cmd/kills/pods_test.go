package main

// The Pods without Docker: kubectl and docker are small scripts that write down
// what they are asked, and say what the test has put into files beside them.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/rescue"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// The first word of kubectl is --kubeconfig, its second the file. A Pod named
// engine-N has the uid u-10N and its process the number 10N.
const playedKubectl = `#!/bin/sh
cd "$(dirname "$0")"
echo "kubectl $*" >>log
shift 2
case "$1 $2" in
"get nodes") cat nodes 2>/dev/null || echo node/n1 ;;
"create -f") name=$(sed -n 's/^name=\([^ ]*\) .*/\1/p'); echo "u-10${name#engine-}" ;;
"get pod") [ ! -f no-get ] || { echo "the server is away" >&2; exit 1; }
	if [ -f words ]; then cat words; else echo "u-10${3#engine-} Failed 137 Error 0"; fi ;;
"delete pod") [ ! -f no-delete ] || { echo "no such luck" >&2; exit 1; } ;;
logs*) echo "engine: no model there" ;;
esac
`

const playedDocker = `#!/bin/sh
cd "$(dirname "$0")"
echo "docker $*" >>log
case "$*" in
"exec --interactive n1 sh")
	while IFS= read -r line; do
		echo "shell $line" >>log
		case "$line" in
		true*) cat true-status 2>/dev/null || echo 0 ;;
		*) cat kill-status 2>/dev/null || echo 0 ;;
		esac
	done ;;
*"crictl ps"*) for last; do :; done; cat ps 2>/dev/null || echo "c-${last##*uid=}" ;;
*"crictl inspect"*) for last; do :; done; cat pid 2>/dev/null || echo "${last#c-u-}" ;;
esac
`

const playedTemplate = "name={NAME} model={MODEL} sizes={SIZES} switches=[{SWITCHES}]\n"

// scene is a cluster of scripts, two engines that the test plays and the real
// router in front of them.
type scene struct {
	dir    string
	config config
	mu     sync.Mutex
}

// put writes one of the files that the scripts read.
func (p *scene) put(t *testing.T, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(p.dir, name), []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

func (p *scene) note(line string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	file, err := os.OpenFile(filepath.Join(p.dir, "log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	_, _ = file.WriteString(line + "\n") // a lost line fails the test that reads it
}

func (p *scene) log() []string {
	data, _ := os.ReadFile(filepath.Join(p.dir, "log")) // none when nothing was asked
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// engine answers like an engine of mark. It stops for a moment one line before
// pauseAt, so that a kill that does not wait for that line finds it not written.
// The pause ends when the state is asked.
func (p *scene) engine(mark string, pauseAt int) http.Handler {
	written := 0
	var mu sync.Mutex
	asked := make(chan struct{}, 100)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/state" {
			p.note(mark + " state " + r.RemoteAddr)
			mu.Lock()
			text, _ := json.Marshal(wire.State{Engine: mark, Conditions: "c", Written: written})
			mu.Unlock()
			w.Write(text)
			asked <- struct{}{}
			return
		}
		var q wire.Question
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &q); err != nil {
			panic(err)
		}
		p.note(mark + " answer")
		w.Header().Set(wire.Conditions, "c")
		w.WriteHeader(http.StatusOK)
		http.NewResponseController(w).Flush()
		for i := range q.Length {
			if i == pauseAt-1 {
				for len(asked) > 0 {
					<-asked
				}
				select {
				case <-asked:
				case <-time.After(2 * time.Second):
				}
			}
			text, _ := json.Marshal(wire.Token{Position: len(q.Tokens) + i, Token: i,
				Fingerprint: "0123456789abcdef", Engine: mark})
			mu.Lock()
			written++
			mu.Unlock()
			w.Write(append(text, '\n'))
			http.NewResponseController(w).Flush()
		}
	})
}

// scripts puts them in front of the real kubectl and docker.
func scripts(t *testing.T) *scene {
	t.Helper()
	p := &scene{dir: t.TempDir()}
	p.put(t, "kubectl", playedKubectl)
	p.put(t, "docker", playedDocker)
	p.put(t, "kubeconfig", "made for this")
	p.put(t, "template", playedTemplate)
	t.Setenv("PATH", p.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	return p
}

func aPlayedCluster(t *testing.T, pauseAt int) *scene {
	t.Helper()
	p := scripts(t)
	var addresses [2]string
	for slot := range addresses {
		server := httptest.NewServer(p.engine([]string{"A", "B"}[slot], pauseAt))
		t.Cleanup(server.Close)
		addresses[slot] = server.Listener.Addr().String()
	}
	router := httptest.NewServer(&rescue.Router{Engines: addresses[:], Patience: time.Minute, Log: quiet()})
	t.Cleanup(router.Close)
	p.config = config{model: "/model/file", sizes: "tiny", pods: podsConfig{
		node: "n1", kubeconfig: filepath.Join(p.dir, "kubeconfig"), template: filepath.Join(p.dir, "template"),
		engines: addresses, router: router.Listener.Addr().String(),
	}}
	return p
}

// podRig is the rig with both Pods made, as a run makes it.
func (p *scene) podRig(t *testing.T) *rig {
	t.Helper()
	question := verdict.KillsQuestion{Prompt: []int{1, 2}, Seed: 3}
	r := &rig{want: verdict.KillsReference{Length: 64, Questions: []verdict.KillsQuestion{question, question}}}
	stop, err := r.pods(t.Context(), p.config)
	t.Cleanup(stop)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// What goes to the node and to kubectl, and in which order.
func TestPodRound(t *testing.T) {
	const cut = 30
	// Short, so that an engine asked at a wrong place fails the test soon.
	set(t, &readyWithin, 20*time.Second)
	for victim, mark := range []string{"A", "B"} {
		p := aPlayedCluster(t, cut)
		r := p.podRig(t)
		if r.mostCut != 40 || r.marks != [2]string{"A", "B"} {
			t.Fatalf("most cut %d, marks %q", r.mostCut, r.marks)
		}
		atStart := len(p.log())
		plan := planned(victim, 2, r.mostCut)
		plan.cut = cut
		k := playedRound(t, r, plan)
		uid := "u-10" + strconv.Itoa(victim)
		if k.Victim != mark || k.Pod != uid+" Failed 137 Error 0" || k.Signal != 0 {
			t.Errorf("victim %q, the kubelet's words %q, signal %d", k.Victim, k.Pod, k.Signal)
		}
		if k.Last.Engine != mark || k.Last.Written < 2*cut {
			t.Errorf("right before the kill %+v, want %s with %d written or more", k.Last, mark, 2*cut)
		}

		log := p.log()
		kubeconfig := "kubectl --kubeconfig " + p.config.pods.kubeconfig + " "
		number := "10" + strconv.Itoa(victim)
		kill := -1
		var inspected []int
		listed := 0
		for i, line := range log {
			switch {
			case strings.HasPrefix(line, "shell kill"):
				if line != "shell kill -9 "+number+"; echo $?" || kill >= 0 {
					t.Errorf("the shell got %q", line)
				}
				kill = i
			case strings.Contains(line, "crictl ps"):
				// Only a running container: a dead one has no process.
				want := "docker exec n1 crictl ps --quiet --state Running --label io.kubernetes.pod.uid=u-10" +
					strconv.Itoa(listed)
				if listed++; line != want {
					t.Errorf("the node got %q, want %q", line, want)
				}
			case strings.Contains(line, "crictl inspect"):
				inspected = append(inspected, i)
			case strings.HasPrefix(line, "kubectl") && !strings.HasPrefix(line, kubeconfig):
				t.Errorf("kubectl without the kubeconfig of its own: %q", line)
			}
		}
		if kill < atStart || kill+1 >= len(log) {
			t.Fatalf("no kill in the round: %q", log)
		}
		// Both numbers are known before the round begins.
		if len(inspected) != 2 || inspected[1] >= atStart {
			t.Errorf("the numbers were read at %v, the round begins at %d", inspected, atStart)
		}
		// Right before the kill the victim's state, over a connection that had
		// been used, and right behind it the question how it ended.
		last := log[kill-1]
		if !strings.HasPrefix(last, mark+" state ") {
			t.Errorf("before the kill came %q, want the victim's state", last)
		}
		if n := strings.Count(strings.Join(log[:kill], "\n")+"\n", last+"\n"); n < 2 {
			t.Errorf("the state before the kill came over a new connection: %q", last)
		}
		if want := kubeconfig + "get pod engine-" + strconv.Itoa(victim) + " -o " + words; log[kill+1] != want {
			t.Errorf("after the kill came %q, want %q", log[kill+1], want)
		}

		// The dead Pod is removed, then a new one is made.
		before := len(p.log())
		if _, err := r.replace(t.Context(), victim); err != nil {
			t.Fatal(err)
		}
		said := strings.Join(p.log()[before:], "\n")
		removed := strings.Index(said, "delete pod engine-"+strconv.Itoa(victim)+" --wait=true")
		if removed < 0 || strings.Index(said, "create -f -") < removed {
			t.Errorf("replacing the Pod asked for:\n%s", said)
		}
	}
}

func TestPodsThatCannotBeUsed(t *testing.T) {
	for _, c := range []struct {
		name  string
		set   func(*testing.T, *scene)
		says  string
		moves bool // whether a Pod is made
	}{
		{"another cluster", func(t *testing.T, p *scene) { p.put(t, "nodes", "node/other\n") }, `want the one node "n1"`, false},
		{"two nodes", func(t *testing.T, p *scene) { p.put(t, "nodes", "node/n1\nnode/n2\n") }, `want the one node "n1"`, false},
		{"no node", func(t *testing.T, p *scene) { p.put(t, "true-status", "126\n") }, "reaching the node -node n1", false},
		{"no kubeconfig", func(_ *testing.T, p *scene) { p.config.pods.kubeconfig += "-none" }, "looking for the file", false},
		{"no template", func(_ *testing.T, p *scene) { p.config.pods.template += "-none" }, "reading the template", false},
		{"a template without a place", func(t *testing.T, p *scene) { p.put(t, "template", "name={NAME} {MODEL} {SIZES}") },
			"no place {SWITCHES}", false},
		{"no router", func(_ *testing.T, p *scene) { p.config.pods.router = p.config.pods.engines[0] }, "that is no router", false},
		{"never ready", func(_ *testing.T, p *scene) { p.config.pods.engines[0] = "127.0.0.1:1" },
			`to be ready, for at most 300ms`, true},
		{"no container", func(t *testing.T, p *scene) { p.put(t, "ps", "") }, "want one running container", true},
		{"two containers", func(t *testing.T, p *scene) { p.put(t, "ps", "one\ntwo\n") }, "want one running container", true},
		{"the shell's own group", func(t *testing.T, p *scene) { p.put(t, "pid", "0\n") }, "it is 0", true},
		{"no number", func(t *testing.T, p *scene) { p.put(t, "pid", "<no value>\n") }, "invalid syntax", true},
	} {
		p := aPlayedCluster(t, 0)
		c.set(t, p)
		// Short only where the time is meant to run out: elsewhere a busy
		// machine must not be taken for an engine that is not there.
		if c.name == "never ready" {
			set(t, &readyWithin, 300*time.Millisecond)
		}
		question := verdict.KillsQuestion{Prompt: []int{1}}
		r := &rig{want: verdict.KillsReference{Length: 64, Questions: []verdict.KillsQuestion{question}}}
		stop, err := r.pods(t.Context(), p.config)
		stop()
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", c.name, err, c.says)
		}
		if made := strings.Contains(strings.Join(p.log(), "\n"), "create -f"); made != c.moves {
			t.Errorf("%s: a Pod was made: %t", c.name, made)
		}
		if c.name == "never ready" && !strings.Contains(err.Error(), `the kubelet says "u-100 Failed 137 Error 0", the Pod said "engine: no model there"`) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// set changes a limit for this test.
func set(t *testing.T, limit *time.Duration, to time.Duration) {
	old := *limit
	*limit = to
	t.Cleanup(func() { *limit = old })
}

// The user's kubeconfig is refused, also under another name, before anything is
// asked of anybody.
func TestTheUsersKubeconfigIsRefused(t *testing.T) {
	p := aPlayedCluster(t, 0)
	home := os.Getenv("HOME")
	users := filepath.Join(home, ".kube", "config")
	if err := os.MkdirAll(filepath.Dir(users), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(users, []byte("the user's clusters"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(p.dir, "link")
	if err := os.Symlink(users, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{users, link} {
		if _, err := reach(t.Context(), "n1", path); err == nil || !strings.Contains(err.Error(), "the user's own kubeconfig") {
			t.Errorf("%s: %v", path, err)
		}
	}
	if log := p.log(); log[0] != "" {
		t.Errorf("something was asked: %q", log)
	}
	// Another file beside it is fine.
	cl, err := reach(t.Context(), "n1", p.config.pods.kubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	cl.shell.close()
}

// The words are written down as the kubelet says them, the wrong ones too: the
// judge refuses those. What cannot be the end of the killed Pod is an error.
func TestTheKubeletsWords(t *testing.T) {
	p := aPlayedCluster(t, 0)
	r := p.podRig(t)
	for _, words := range []string{
		"u-100 Failed 137 Error 0", "u-100 Failed 143 Error 0", "u-100 Failed 2 Error 0",
		"u-100 Failed 137 OOMKilled 0", "u-100 Failed 137 Error 1", "u-100 Succeeded 0 Completed 0",
	} {
		p.put(t, "words", words+"\n")
		var k kills.Kill
		if err := r.engines[0].ended(t.Context(), &k); err != nil || k.Pod != words {
			t.Errorf("%q: %q, %v", words, k.Pod, err)
		}
	}
	// Another Pod's words are seen at once, so the usual limit stands: a short
	// one could run out before kubectl has answered.
	other := "u-999 Failed 137 Error 0"
	p.put(t, "words", other+"\n")
	var k kills.Kill
	err := r.engines[0].ended(t.Context(), &k)
	if err == nil || !strings.Contains(err.Error(), "has the uid u-999 now, the killed one had u-100") || k.Pod != "" {
		t.Errorf("%q: %q, %v", other, k.Pod, err)
	}
	set(t, &endWithin, 300*time.Millisecond)
	for _, c := range []struct{ words, says string }{
		{"u-100 Running   0", "to have ended"},
		{"u-100 Running 137 Error 0", "to have ended"},
		{"u-100 Failed   0", "to have ended"},
		{"", "to have ended"},
	} {
		p.put(t, "words", c.words+"\n")
		var k kills.Kill
		err := r.engines[0].ended(t.Context(), &k)
		if err == nil || !strings.Contains(err.Error(), c.says) || k.Pod != "" {
			t.Errorf("%q: %q, %v, want %q", c.words, k.Pod, err, c.says)
		}
	}
}

// Without an answer of kubectl there are no words to write down.
func TestKubectlFailsAfterTheKill(t *testing.T) {
	p := aPlayedCluster(t, 0)
	r := p.podRig(t)
	p.put(t, "no-get", "")
	var k kills.Kill
	err := r.engines[0].ended(t.Context(), &k)
	if err == nil || !strings.Contains(err.Error(), "asking how the Pod engine-0 ended") ||
		!strings.Contains(err.Error(), "the server is away") || k.Pod != "" {
		t.Errorf("%q, %v", k.Pod, err)
	}
}

// With Pods both answers of the victim are watched up to the cut, and no other:
// a kill that waits for one line of the second would come too early.
func TestWhatIsWatched(t *testing.T) {
	for victim := range 2 {
		var r rig
		_, at, _ := r.watch(plan{victim: victim, cut: 30})
		for i, a := range at {
			want := 0
			if i%2 == victim {
				want = 30
			}
			if a.lines != want {
				t.Errorf("victim %d: answer %d is watched at %d lines, want %d", victim, i+1, a.lines, want)
			}
		}
	}
}

func TestAKillThatHitsNothing(t *testing.T) {
	p := aPlayedCluster(t, 0)
	r := p.podRig(t)
	p.put(t, "kill-status", "1\n")
	err := r.engines[1].kill(t.Context())
	if err == nil || !strings.Contains(err.Error(), "process 101 on the node") || !strings.Contains(err.Error(), "status 1") {
		t.Errorf("%v", err)
	}
	// A round ends there.
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if _, err := r.round(ctx, planned(0, 2, 40)); err == nil || !strings.Contains(err.Error(), "did not do it") {
		t.Errorf("the round: %v", err)
	}
}

// Nothing is waited for without an end: a command, a reply of the shell, and a
// shell that does not end.
func TestNoWaitWithoutALimit(t *testing.T) {
	p := scripts(t)
	set(t, &commandWithin, 200*time.Millisecond)
	p.put(t, "kubectl", "#!/bin/sh\nexec sleep 600\n")
	began := time.Now()
	if _, err := reach(t.Context(), "n1", filepath.Join(p.dir, "kubeconfig")); err == nil ||
		!strings.Contains(err.Error(), "running kubectl") {
		t.Errorf("a command that does not end: %v", err)
	}
	p.put(t, "docker", "#!/bin/sh\nexec sleep 600\n")
	s, err := openShell("n1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := s.run(ctx, "true"); err == nil || !strings.Contains(err.Error(), "waiting for the shell") {
		t.Errorf("a shell that says nothing: %v", err)
	}
	s.close()
	if s.command.ProcessState == nil {
		t.Error("the shell is still there")
	}
	// Far below what the script sleeps: it only shows that the waits ended.
	if waited := time.Since(began); waited > time.Minute {
		t.Errorf("waited %v", waited)
	}

	p.put(t, "docker", "#!/bin/sh\nexit 0\n")
	gone, err := openShell("n1")
	if err != nil {
		t.Fatal(err)
	}
	defer gone.close()
	ctx, cancel = context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	// The writing fails, or the reading ends: both say that the shell is gone.
	if err := gone.run(ctx, "true"); err == nil || !strings.Contains(err.Error(), "to the shell") {
		t.Errorf("a shell that has ended: %v", err)
	}
}

// The real template is filled in whole, and the switches reach both engines.
func TestTheTemplateOfDeploy(t *testing.T) {
	template, err := os.ReadFile("../../deploy/engine.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c := config{model: "/model/abc", sizes: "smollm2", switches: []string{"-break-rule-4"}}
	for slot := range 2 {
		got, err := manifest(string(template), slot, c)
		if err != nil {
			t.Fatal(err)
		}
		name := "engine-" + strconv.Itoa(slot)
		for _, want := range []string{
			`metadata: {name: "` + name + `", labels: {app: "` + name + `"}}`, `-model, "/model/abc"`, `-sizes, "smollm2"`,
			// Eight at once, so that all four questions of a round are calculated together.
			`-together, "8", -blocks, "64", -threads, "2", "-break-rule-4"]`, "restartPolicy: Never", "imagePullPolicy: Never",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: no %q", name, want)
			}
		}
		for _, place := range []string{"{NAME}", "{MODEL}", "{SIZES}", "{SWITCHES}"} {
			if strings.Contains(got, place) {
				t.Errorf("%s: %s is not filled in", name, place)
			}
		}
	}
}

// Nobody outside of this machine may reach an engine or the router. A port
// without an address would listen on all of them.
func TestThePortsAreOfThisMachineOnly(t *testing.T) {
	text, err := os.ReadFile("../../deploy/cluster.yaml")
	if err != nil {
		t.Fatal(err)
	}
	ports := strings.Count(string(text), "containerPort:")
	local := strings.Count(string(text), "listenAddress: 127.0.0.1}")
	if ports != 3 || local != ports || strings.Count(string(text), "listenAddress:") != ports {
		t.Errorf("%d ports, %d of them on 127.0.0.1", ports, local)
	}
}

// The plan of the runs with Pods: 100 kills reach every cut, 10 reach ten.
func TestPlanWithPods(t *testing.T) {
	for _, c := range []struct{ kills, cuts int }{{100, 40}, {10, 10}} {
		seen := map[int]bool{}
		for k := range c.kills {
			cut := planned(k, 16, mostPodCut).cut
			if want := 1 + (37*k)%40; cut != want {
				t.Fatalf("round %d cuts at %d, want %d", k+1, cut, want)
			}
			seen[cut] = true
		}
		if len(seen) != c.cuts {
			t.Errorf("%d kills: %d cuts, want %d", c.kills, len(seen), c.cuts)
		}
	}
}

func TestFlagsOfPods(t *testing.T) {
	always := "-model m -sizes s -tokens t -sampled s -out o -kills 1 "
	pods := "-node n -kubeconfig k -pod p -router-address r:3 -engine-addresses a:1,b:2"
	c, err := parse(strings.Fields(always + pods))
	if err != nil || c.pods != (podsConfig{node: "n", kubeconfig: "k", template: "p", router: "r:3",
		engines: [2]string{"a:1", "b:2"}}) {
		t.Errorf("%+v, %v", c.pods, err)
	}
	words := strings.Fields(pods)
	for i := 0; i < len(words); i += 2 {
		args := slices.Concat(strings.Fields(always), words[:i], words[i+2:])
		if _, err := parse(args); err == nil || !strings.Contains(err.Error(), words[i]+" is needed") {
			t.Errorf("without %s: %v", words[i], err)
		}
	}
	for args, says := range map[string]string{
		pods + " -engine e":                            "-engine is for processes",
		pods + " -router e":                            "-router is for processes",
		strings.Replace(pods, "a:1,b:2", "a:1", 1):     "want two",
		strings.Replace(pods, "a:1,b:2", "a:1,a:1", 1): "want two",
		"-engine e -router r -node n":                  "-kubeconfig is needed",
	} {
		if _, err := parse(strings.Fields(always + args)); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want %q", args, err, says)
		}
	}
}

// The whole command with Pods: the record says so, and after the last round
// both Pods are removed.
func TestCommandWithPods(t *testing.T) {
	p := aPlayedCluster(t, 0)
	out := filepath.Join(p.dir, "run")
	var said strings.Builder
	code := run(t.Context(), []string{
		"-node", "n1", "-kubeconfig", p.config.pods.kubeconfig, "-pod", p.config.pods.template,
		"-engine-addresses", p.config.pods.engines[0] + "," + p.config.pods.engines[1],
		"-router-address", p.config.pods.router, "-model", "/model/file", "-sizes", "tiny",
		"-tokens", "../../reference/tiny/tokens.json", "-sampled", "../../reference/tiny/sampled.json",
		"-kills", "2", "-out", out,
	}, &said)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, said.String())
	}
	got := readRun(t, out)
	if got.Where != "pods" || len(got.Kills) != 2 || got.Kills[1].Pod != "u-101 Failed 137 Error 0" {
		t.Errorf("%q, %d kills: %+v", got.Where, len(got.Kills), got.Kills)
	}
	log := p.log()
	for _, want := range []string{"delete pod engine-0 ", "delete pod engine-1 "} {
		// Once after its kill, and once at the end.
		if n := strings.Count(strings.Join(log, "\n"), want); n != 2 {
			t.Errorf("%q %d times", want, n)
		}
	}

	// A Pod that cannot be removed at the end is said, and no more.
	r := p.podRig(t)
	p.put(t, "no-delete", "")
	var errs strings.Builder
	r.removeAll(t.Context(), &errs)
	if !strings.Contains(errs.String(), "removing the Pod engine-1") || !strings.Contains(errs.String(), "no such luck") {
		t.Errorf("%q", errs.String())
	}
}

// A router that was asked before has its turns at the other engine. Then the
// lines that were watched are not the victim's.
func TestARouterThatIsNotNew(t *testing.T) {
	p := aPlayedCluster(t, 0)
	r := p.podRig(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	begin(ctx, r.router, r.question(ask{1, 0}), 1, after{}).whole()
	_, err := r.round(ctx, planned(0, 2, r.mostCut))
	if err == nil || !strings.Contains(err.Error(), "start a new router") {
		t.Errorf("%v", err)
	}
}
