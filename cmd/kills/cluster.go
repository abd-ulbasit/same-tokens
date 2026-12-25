// How the cluster and its node are reached: kubectl with a kubeconfig of its
// own, docker for the node, and one shell on the node that stays open for the
// kills. No command is waited for without a limit.
//
// If it were wrong, another cluster could be changed, or a process of this
// machine killed in place of one on the node.

package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type cluster struct {
	node, kubeconfig string
	shell            *shell
}

// reach checks that the kubeconfig is not the user's and that its cluster is the
// one node, and opens the shell on that node. So the node that docker reaches
// and the cluster that kubectl reaches are of the same name.
func reach(ctx context.Context, node, kubeconfig string) (*cluster, error) {
	if err := notTheUsers(kubeconfig); err != nil {
		return nil, fmt.Errorf("-kubeconfig %s: %w", kubeconfig, err)
	}
	c := &cluster{node: node, kubeconfig: kubeconfig}
	nodes, err := c.kubectl(ctx, "", "get", "nodes", "-o", "name")
	if err == nil && nodes != "node/"+node {
		err = fmt.Errorf("its nodes are %q, want the one node %q: that is not the cluster made for this", nodes, node)
	}
	if err != nil {
		return nil, fmt.Errorf("reaching the cluster of -kubeconfig %s: %w", kubeconfig, err)
	}
	if c.shell, err = openShell(node); err != nil {
		return nil, err
	}
	one, cancel := context.WithTimeout(ctx, commandWithin)
	defer cancel()
	if err := c.shell.run(one, "true"); err != nil {
		c.shell.close()
		return nil, fmt.Errorf("reaching the node -node %s: %w", node, err)
	}
	return c, nil
}

// notTheUsers refuses the file that kubectl uses when nobody says another one:
// the clusters in it are not ours to change.
func notTheUsers(path string) error {
	given, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("looking for the file: %w", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("looking for the user's kubeconfig: %w", err)
	}
	users, err := os.Stat(filepath.Join(home, ".kube", "config"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("looking for the user's kubeconfig: %w", err)
	case os.SameFile(given, users):
		return errors.New("that is the user's own kubeconfig: the cluster needs a file of its own")
	}
	return nil
}

func (c *cluster) kubectl(ctx context.Context, input string, args ...string) (string, error) {
	return runCommand(ctx, input, "kubectl", append([]string{"--kubeconfig", c.kubeconfig}, args...)...)
}

func (c *cluster) onNode(ctx context.Context, args ...string) (string, error) {
	return runCommand(ctx, "", "docker", append([]string{"exec", c.node}, args...)...)
}

// processNumber is the number, on the node, of the process of the one container
// of the Pod with this uid.
func (c *cluster) processNumber(ctx context.Context, uid string) (int, error) {
	container, err := c.onNode(ctx, "crictl", "ps", "--quiet", "--state", "Running",
		"--label", "io.kubernetes.pod.uid="+uid)
	if err == nil && (container == "" || strings.ContainsAny(container, " \n")) {
		err = fmt.Errorf("crictl lists %q, want one running container", container)
	}
	var said string
	if err == nil {
		said, err = c.onNode(ctx, "crictl", "inspect", "--output", "go-template", "--template", "{{.info.pid}}", container)
	}
	number := 0
	if err == nil {
		number, err = strconv.Atoi(said)
		// 0 would be the shell's own group, and 1 the node's first process.
		if err == nil && number < 2 {
			err = fmt.Errorf("it is %d", number)
		}
	}
	if err != nil {
		return 0, fmt.Errorf("finding the process of the Pod %s on the node: %w", uid, err)
	}
	return number, nil
}

// about is what can be said of a Pod that did not start, for the error.
func (c *cluster) about(name string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	said, err := c.kubectl(ctx, "", "get", "pod", name, "-o", words)
	logs, logsErr := c.kubectl(ctx, "", "logs", "--tail=5", name)
	if err = errors.Join(err, logsErr); err != nil {
		return fmt.Sprintf("; and asking about it: %v", err)
	}
	return fmt.Sprintf("; the kubelet says %q, the Pod said %q", said, logs)
}

// runCommand runs one command and gives what it printed, without the space around.
func runCommand(ctx context.Context, input, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandWithin)
	defer cancel()
	run := exec.CommandContext(ctx, name, args...)
	var out, errs bytes.Buffer
	run.Stdin, run.Stdout, run.Stderr = strings.NewReader(input), &out, &errs
	// What it leaves running behind it must not keep this waiting.
	run.WaitDelay = time.Second
	if err := run.Run(); err != nil {
		return "", fmt.Errorf("running %s %q: %w, %v, it said %q",
			name, args, err, ctx.Err(), strings.TrimSpace(errs.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// shell is a shell on the node that waits for lines. It is open before the
// round, so that a kill is only the writing of one line.
type shell struct {
	command *exec.Cmd
	input   io.WriteCloser
	output  io.Closer   // what the replies are read from
	replies chan string // closed when the shell says nothing more
	said    *output     // what it said on its error output
}

func openShell(node string) (*shell, error) {
	s := &shell{command: exec.Command("docker", "exec", "--interactive", node, "sh"),
		replies: make(chan string, 1), said: &output{first: make(chan string, 1)}}
	s.command.Stderr = s.said
	// No group of its own, like the processes of process.go: whoever ends the
	// group of this program ends this one too.
	s.command.WaitDelay = time.Second
	input, err := s.command.StdinPipe()
	var replies io.ReadCloser
	if err == nil {
		replies, err = s.command.StdoutPipe()
	}
	if err == nil {
		err = s.command.Start()
	}
	if err != nil {
		return nil, fmt.Errorf("opening a shell on the node %s: %w", node, err)
	}
	s.input, s.output = input, replies
	go func() {
		defer close(s.replies)
		for lines := bufio.NewScanner(replies); lines.Scan(); {
			s.replies <- lines.Text()
		}
	}()
	return s, nil
}

// run has the shell do one command that prints nothing, and waits for its exit
// status.
func (s *shell) run(ctx context.Context, command string) error {
	if _, err := fmt.Fprintf(s.input, "%s; echo $?\n", command); err != nil {
		return fmt.Errorf("sending %q to the shell: %w, it said %q", command, err, s.said)
	}
	select {
	case status, ok := <-s.replies:
		switch {
		case !ok:
			return fmt.Errorf("sending %q to the shell: it ended, and said %q", command, s.said)
		case status != "0":
			return fmt.Errorf("%q did not do it: status %s, the shell said %q", command, status, s.said)
		}
		return nil
	case <-ctx.Done():
		return fmt.Errorf("waiting for the shell to do %q: %w", command, ctx.Err())
	}
}

// close ends the shell: it reads to the end of its input and stops. One that
// does not is killed.
func (s *shell) close() {
	_ = s.input.Close() // an error means that it is closed already
	ended := make(chan struct{})
	go func() {
		for range s.replies { // until its output ends
		}
		_ = s.command.Wait() // how it ended does not matter
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		_ = s.command.Process.Kill() // it may be gone already
		// What it started could hold the output open.
		_ = s.output.Close() // an error means that it is closed already
		<-ended
	}
}
