package server

import (
	"context"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// pick makes the package draw its port numbers from next.
func pick(t *testing.T, next func() int) {
	old := pickPort
	pickPort = next
	t.Cleanup(func() { pickPort = old })
}

// inOrder gives these numbers, and then the last one for ever.
func inOrder(numbers ...int) func() int {
	return func() int {
		n := numbers[0]
		if len(numbers) > 1 {
			numbers = numbers[1:]
		}
		return n
	}
}

// freeNumber is a number that nobody had claimed or answered on just now.
func freeNumber(t *testing.T) int {
	t.Helper()
	port, claim, err := claimPort()
	must(err)
	must(claim.Close())
	return port
}

// free says whether the package can claim the number now.
func free(t *testing.T, port int) bool {
	t.Helper()
	old := pickPort
	defer func() { pickPort = old }()
	pickPort = inOrder(port)
	_, claim, err := claimPort()
	if err != nil {
		return false
	}
	must(claim.Close())
	return true
}

// freeElsewhere asks the same of another program that uses this package.
func freeElsewhere(t *testing.T, port int) bool {
	t.Helper()
	out, err := exec.Command(os.Args[0], "claim", strconv.Itoa(port)).Output()
	must(err)
	yes, err := strconv.ParseBool(strings.TrimSpace(string(out)))
	must(err)
	return yes
}

func startRole(command []string, log string) (*Process, error) {
	return Start(context.Background(), command, 1, 1, log)
}

func TestPortNumbersAreNotOnesTheSystemHandsOut(t *testing.T) {
	// Linux starts at 32768, macOS at 49152.
	for range 10_000 {
		port := pickPort()
		if port < 20000 || port+claimOffset >= 32768 {
			t.Fatalf("picked %d, claim %d", port, port+claimOffset)
		}
	}
}

func TestAPortWithSomebodyOnItIsNeverUsed(t *testing.T) {
	busy, other := freeNumber(t), freeNumber(t)
	for other == busy {
		other = freeNumber(t)
	}
	listener, err := net.Listen("tcp", local(busy))
	must(err)
	defer listener.Close()
	log := filepath.Join(t.TempDir(), "log")
	pids := pidFile(t)
	command := []string{os.Args[0], "listen", pids, "{port}"}

	pick(t, inOrder(busy))
	p, err := startRole(command, log)
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(busy)) {
		t.Fatalf("Start = %v, %v; want an error that names port %d", p, err, busy)
	}
	if len(pidsIn(t, pids)) != 0 {
		t.Fatal("a program was started although the port was busy")
	}
	if !freeElsewhere(t, other) {
		t.Fatalf("%d should be free", other)
	}

	pick(t, inOrder(busy, busy, other))
	p = startCommand(t, context.Background(), command)
	if p.Port != other {
		t.Fatalf("Port = %d, want %d", p.Port, other)
	}
}

func TestAClaimedPortIsNeverUsed(t *testing.T) {
	// The server does not listen, so only the claim can keep others away.
	pids := pidFile(t)
	p := start(t, context.Background(), "idle", pids, "{port}")
	if free(t, p.Port) {
		t.Errorf("port %d could be claimed twice in one process", p.Port)
	}
	if freeElsewhere(t, p.Port) {
		t.Errorf("port %d could be claimed by a second process", p.Port)
	}
	kill(t, p, killed)
	if !freeElsewhere(t, p.Port) {
		t.Errorf("port %d is still claimed after Kill", p.Port)
	}
}

func TestAFailedStartLeavesNoClaim(t *testing.T) {
	port, dir := freeNumber(t), t.TempDir()
	log := filepath.Join(dir, "log")
	pick(t, inOrder(port))
	cases := map[string]struct {
		command []string
		log     string
	}{
		"no {port}":  {[]string{os.Args[0], "say"}, log},
		"no program": {[]string{filepath.Join(dir, "nothing"), "{port}"}, log},
		"no log":     {[]string{os.Args[0], "{port}"}, filepath.Join(dir, "no", "log")},
	}
	for name, c := range cases {
		if p, err := startRole(c.command, c.log); err == nil {
			t.Fatalf("%s: Start = %v, want an error", name, p)
		}
		if !free(t, port) {
			t.Fatalf("%s: the claim on %d stayed behind", name, port)
		}
	}
}

func TestEightStartsAtOnce(t *testing.T) {
	// Sixteen numbers for eight servers: they must often draw the same one.
	first := freeNumber(t)
	pick(t, func() int { return first + rand.IntN(16) })
	pids, dir := pidFile(t), t.TempDir()
	command := []string{os.Args[0], "listen", pids, "{port}"}
	type result struct {
		p   *Process
		err error
	}
	results := make(chan result)
	for i := range 8 {
		go func() {
			p, err := startRole(command, filepath.Join(dir, strconv.Itoa(i)))
			results <- result{p, err}
		}()
	}
	var servers []*Process
	var ports []int
	for range 8 {
		r := <-results
		if r.err != nil {
			t.Error(r.err)
			continue
		}
		t.Cleanup(func() { _, _ = r.p.Kill() })
		servers, ports = append(servers, r.p), append(ports, r.p.Port)
	}
	slices.Sort(ports)
	if len(slices.Compact(slices.Clone(ports))) != 8 {
		t.Fatalf("want 8 different ports, got %v", ports)
	}
	eventually(t, "8 servers wrote their id", func() bool { return len(pidsIn(t, pids)) == 8 })
	for _, p := range servers {
		up(t, p)
	}
	for _, p := range servers {
		kill(t, p, killed)
	}
}

// A connection that is neither accepted nor refused says nothing, so it must
// not count as closed. A time limit of 1 ns makes such a connection at will.
func TestOnlyARefusalClosesThePort(t *testing.T) {
	port := freeNumber(t)
	if refusesBefore(port, time.Now()) != nil {
		t.Fatalf("nobody is on port %d, yet it was not refused", port)
	}
	old := dialLimit
	dialLimit = time.Nanosecond
	defer func() { dialLimit = old }()
	if refusesBefore(port, time.Now().Add(50*time.Millisecond)) == nil {
		t.Fatal("a connection that timed out counted as refused")
	}
}

// A killed server's port can stay open for a moment. Here it is open when we
// first look and closes a little later, so one look is not enough.
func TestAPortThatClosesALittleLaterIsClosed(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	defer listener.Close()
	go func() {
		conn, err := listener.Accept() // somebody has looked
		if err != nil {
			return // the test is over
		}
		conn.Close()
		// Not a wait for anything: how long the port stays open after that.
		time.Sleep(100 * time.Millisecond)
		listener.Close()
	}()
	if closes(listener.Addr().(*net.TCPAddr).Port) != nil {
		t.Fatal("a port that closed after 100 ms counted as open")
	}
}

// A real survivor cannot be made to order, so the sweeper is replaced by one
// that gives up at once, the way the real one does after its last round.
func TestKillSaysWhenTheSweeperGivesUp(t *testing.T) {
	command := []string{os.Args[0], "exit", "{port}", "0"}
	p, err := Start(context.Background(), command, 1, 1, filepath.Join(t.TempDir(), "log"))
	must(err)
	real := p.sweeper
	defer func() { must(real.release()) }()
	p.sweeper, err = startGuard("read -r line; exit 1")
	must(err)
	defer func() { must(p.claim.Close()) }() // Kill fails, so it is still held
	if _, err := p.Kill(); err == nil || !strings.Contains(err.Error(), "processes are left") {
		t.Fatalf("Kill = %v, want an error that says processes are left", err)
	}
	if free(t, p.Port) {
		t.Fatalf("Kill failed and gave up the claim on %d all the same", p.Port)
	}
}

// noting is a claim that says when it is given up.
type noting struct {
	io.Closer
	closed func()
}

func (n noting) Close() error {
	n.closed()
	return n.Closer.Close()
}

// The port stays claimed while Kill looks at it, or another server could take
// the number and answer the look. Here the port is open until somebody looks.
func TestKillGivesUpTheClaimAfterItHasLooked(t *testing.T) {
	p := start(t, context.Background(), "exit", "{port}", "0")
	ended(t, p)
	listener, err := net.Listen("tcp", local(p.Port))
	must(err)
	defer listener.Close()
	var looked atomic.Bool
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return // the test is over
		}
		conn.Close()
		looked.Store(true) // before the port can refuse anybody
		listener.Close()
	}()
	var early, given atomic.Bool
	p.claim = noting{p.claim, func() {
		if !given.Swap(true) {
			early.Store(!looked.Load())
		}
	}}
	kill(t, p, End{Signal: noSignal, PortClosed: true})
	if !given.Load() || early.Load() {
		t.Fatalf("claim given up: %v, before the look at the port: %v", given.Load(), early.Load())
	}
}
