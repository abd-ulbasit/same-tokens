package server

// When the tool stops, for any reason, no server is left.

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// startTool runs a program that starts a server, and reads the number of the
// server's process group.
func startTool(t *testing.T, pids, ending string) (tool *exec.Cmd, say io.Writer, hear *bufio.Reader, group int) {
	t.Helper()
	tool = exec.Command(os.Args[0], "tool", pids, ending, filepath.Join(t.TempDir(), "log"))
	tool.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	say, err := tool.StdinPipe()
	must(err)
	out, err := tool.StdoutPipe()
	must(err)
	must(tool.Start())
	t.Cleanup(func() { _ = tool.Process.Kill() })
	hear = bufio.NewReader(out)
	line, err := hear.ReadString('\n')
	group, bad := strconv.Atoi(strings.TrimSpace(line))
	if bad != nil || group <= 1 {
		t.Fatalf("the tool said %q, %v", line, err)
	}
	return tool, say, hear, group
}

func TestNothingIsLeftWhenTheToolStops(t *testing.T) {
	cases := map[string]struct {
		ending string
		send   syscall.Signal
		group  bool // to the tool's whole group, as Ctrl-C in a terminal does
	}{
		"Ctrl-C":  {"wait", syscall.SIGINT, true},
		"SIGINT":  {"wait", syscall.SIGINT, false},
		"SIGTERM": {"wait", syscall.SIGTERM, false},
		"SIGHUP":  {"wait", syscall.SIGHUP, false},
		"SIGKILL": {"wait", syscall.SIGKILL, false},
		"panic":   {"panic", 0, false},
		"os.Exit": {"exit", 0, false},
		"no Kill": {"return", 0, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			pids := pidFile(t)
			tool, say, hear, group := startTool(t, pids, c.ending)
			line, err := hear.ReadString('\n')
			if line != "up\n" {
				t.Fatalf("the tool said %q, %v", line, err)
			}
			_, err = say.Write([]byte("\n"))
			must(err)
			if c.send != 0 {
				target := tool.Process.Pid
				if c.group {
					target = -target
				}
				must(syscall.Kill(target, c.send))
			}
			_ = tool.Wait() // it ends in many ways, all of them wanted
			allGone(t, pids, 3)
			groupEmpties(t, group)
		})
	}
}

// The server is still forking when the tool dies.
func TestTheToolDiesAtRandomMoments(t *testing.T) {
	random := seeded(t)
	for i := range 20 {
		tool, _, _, group := startTool(t, pidFile(t), "wait")
		// Not a wait for anything: the sleep picks the moment to strike.
		time.Sleep(time.Duration(random.IntN(30_000)) * time.Microsecond)
		must(tool.Process.Kill())
		_ = tool.Wait()
		groupEmpties(t, group)
		if t.Failed() {
			t.Fatalf("failed in round %d", i)
		}
	}
}
