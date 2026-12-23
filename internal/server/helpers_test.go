package server

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// patience is how long a test waits for something it can see. It is generous
// because the machine may be busy; a passing test never uses it up.
const patience = 30 * time.Second

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(patience); !done(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("gave up waiting until %s", what)
		}
	}
}

// pidFile names a file for process ids, and kills whatever is listed in it
// when the test is over, also when it failed.
func pidFile(t *testing.T) string {
	file := filepath.Join(t.TempDir(), "pids")
	t.Cleanup(func() {
		for _, pid := range pidsIn(t, file) {
			_ = syscall.Kill(pid, syscall.SIGKILL) // usually gone already
		}
	})
	return file
}

func pidsIn(t *testing.T, file string) []int {
	text, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var pids []int
	for _, field := range strings.Fields(string(text)) {
		pid, err := strconv.Atoi(field)
		if err != nil || pid <= 1 {
			t.Fatalf("not a process id: %q", field)
		}
		pids = append(pids, pid)
	}
	return pids
}

func gone(pid int) bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }

func allGone(t *testing.T, file string, want int) {
	t.Helper()
	pids := pidsIn(t, file)
	if len(pids) != want {
		t.Fatalf("%d processes wrote their id, want %d", len(pids), want)
	}
	for _, pid := range pids {
		eventually(t, "process "+strconv.Itoa(pid)+" is gone", func() bool { return gone(pid) })
	}
}

// start runs this test binary in the given role as a server.
func start(t *testing.T, ctx context.Context, role ...string) *Process {
	t.Helper()
	command := append([]string{os.Args[0]}, role...)
	return startCommand(t, ctx, command)
}

func startCommand(t *testing.T, ctx context.Context, command []string) *Process {
	t.Helper()
	log := filepath.Join(t.TempDir(), "log")
	p, err := Start(ctx, command, 4096, 512, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := p.Kill(); err != nil {
			t.Error(err)
		}
		if text, err := os.ReadFile(log); t.Failed() && err == nil {
			t.Logf("log of the server:\n%s", text)
		}
	})
	return p
}

// up waits until the server answers on its port.
func up(t *testing.T, p *Process) {
	t.Helper()
	eventually(t, "the server answers", func() bool {
		select {
		case <-p.Done():
			t.Fatal("the server ended before it answered")
		default:
		}
		return answers(strconv.Itoa(p.Port))
	})
}

func ended(t *testing.T, p *Process) {
	t.Helper()
	select {
	case <-p.Done():
	case <-time.After(patience):
		t.Fatal("Done was never closed")
	}
}

func kill(t *testing.T, p *Process, want End) {
	t.Helper()
	end, err := p.Kill()
	if err != nil {
		t.Fatal(err)
	}
	if end != want {
		t.Fatalf("End = %+v, want %+v", end, want)
	}
	ended(t, p)
}

// groupGone checks every member of the server's group, also one that was
// killed before it could write its id down.
func groupGone(t *testing.T, p *Process) {
	t.Helper()
	groupEmpties(t, p.group)
}

// groupEmpties waits for a process group to have no members. If that does not
// happen it says who is left, and ends them.
func groupEmpties(t *testing.T, group int) {
	t.Helper()
	defer func() {
		if gone(-group) {
			return
		}
		out, err := exec.Command("ps", "-A", "-o", "pid,ppid,pgid,stat,command").Output()
		for _, line := range strings.Split(string(out), "\n") {
			if fields := strings.Fields(line); len(fields) > 2 && fields[2] == strconv.Itoa(group) {
				t.Log("left over: ", line)
			}
		}
		t.Log("signal 0 to the group:", syscall.Kill(-group, 0), err)
		_ = syscall.Kill(-group, syscall.SIGKILL)
	}()
	eventually(t, "the process group is empty", func() bool { return gone(-group) })
}
