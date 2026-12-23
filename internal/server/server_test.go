package server

import (
	"context"
	"flag"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

var seed = flag.Uint64("seed", 0, "seed for the random moments of Kill, 0 picks one")

var killed = End{Signal: 9, PortClosed: true}

func TestAServerInsideAShellScriptDiesToo(t *testing.T) {
	pids := pidFile(t)
	script := filepath.Join(t.TempDir(), "wrapper.sh")
	text := "#!/bin/sh\necho $$ >>\"$2\"\n\"$1\" parent \"$2\" listen \"$2\" \"$3\" &\nwait\n"
	must(os.WriteFile(script, []byte(text), 0o700))
	p := startCommand(t, context.Background(), []string{script, os.Args[0], pids, "{port}"})
	up(t, p)
	kill(t, p, killed)
	allGone(t, pids, 3) // the shell, its child, its grandchild
	groupGone(t, p)
	kill(t, p, killed) // a second Kill changes nothing
}

func TestAProgramThatEndedByItself(t *testing.T) {
	cases := map[string]struct {
		role []string
		want int
	}{
		"exit 0":    {[]string{"exit", "{port}", "0"}, noSignal},
		"exit 3":    {[]string{"exit", "{port}", "3"}, noSignal},
		"signal 15": {[]string{"signal", "{port}", "15"}, 15},
		// Somebody else's signal 9 must not look like ours.
		"signal 9": {[]string{"signal", "{port}", "9"}, noSignal},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := start(t, context.Background(), c.role...)
			ended(t, p)
			kill(t, p, End{Signal: c.want, PortClosed: true})
			groupGone(t, p)
		})
	}
}

func TestKillReachesWhatAnEndedProgramLeftBehind(t *testing.T) {
	pids := pidFile(t)
	p := start(t, context.Background(), "orphan", pids, "{port}")
	ended(t, p)
	if !answers(strconv.Itoa(p.Port)) {
		t.Fatal("the server left behind should still answer")
	}
	kill(t, p, End{Signal: noSignal, PortClosed: true})
	allGone(t, pids, 1)
}

func TestKillDoesNotAskNicely(t *testing.T) {
	pids := pidFile(t)
	p := start(t, context.Background(), "deaf", pids, "{port}")
	up(t, p)
	must(p.program.Process.Signal(syscall.SIGTERM))
	kill(t, p, killed)
	allGone(t, pids, 1)
}

// The group kill does not reach a program that left the group; Kill still must.
func TestAProgramThatLeavesItsGroup(t *testing.T) {
	pids := pidFile(t)
	p := start(t, context.Background(), "leave", pids, "{port}")
	up(t, p)
	kill(t, p, killed)
	allGone(t, pids, 1)
}

func TestAChildThatKeepsThePort(t *testing.T) {
	shortenPortWait(t)
	pids := pidFile(t)
	p := start(t, context.Background(), "escape", pids, "{port}")
	up(t, p)
	kill(t, p, End{Signal: 9, PortClosed: false})
}

// shortenPortWait is only safe where the port stays open for good.
func shortenPortWait(t *testing.T) {
	old := portWait
	portWait = 100 * time.Millisecond
	t.Cleanup(func() { portWait = old })
}

func TestABusyPortIsRefused(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	defer listener.Close()
	busy := listener.Addr().(*net.TCPAddr).Port
	old := pickPort
	pickPort = func() (int, error) { return busy, nil }
	defer func() { pickPort = old }()

	pids := pidFile(t)
	command := []string{os.Args[0], "listen", pids, "{port}"}
	p, err := Start(context.Background(), command, 1, 1, filepath.Join(t.TempDir(), "log"))
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(busy)) {
		t.Fatalf("Start = %v, %v; want an error that names port %d", p, err, busy)
	}
	if len(pidsIn(t, pids)) != 0 {
		t.Fatal("a program was started although the port was busy")
	}
}

func TestPlaceholdersAndLog(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	must(os.WriteFile(log, []byte("from an earlier server\n"), 0o600))
	command := []string{os.Args[0], "say", "{port}", "-c={memory},{memory}", "-ub={limit}/{port}"}
	p, err := Start(context.Background(), command, 768, 1, log)
	must(err)
	ended(t, p)
	kill(t, p, End{Signal: noSignal, PortClosed: true})
	text, err := os.ReadFile(log)
	must(err)
	port := strconv.Itoa(p.Port)
	args := "[" + port + " -c=768,768 -ub=1/" + port + "]"
	if want := "out " + args + "\nerr " + args + "\n"; string(text) != want {
		t.Fatalf("log = %q, want %q", text, want)
	}
}

func TestStartSaysWhyItCannot(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	over, cancel := context.WithCancel(context.Background())
	cancel()
	cases := map[string]struct {
		ctx     context.Context
		command []string
		log     string
		want    string
	}{
		"no command": {context.Background(), nil, log, "empty"},
		"no {port}":  {context.Background(), []string{os.Args[0], "say"}, log, "{port}"},
		"no program": {context.Background(), []string{filepath.Join(dir, "nothing"), "{port}"}, log, "nothing"},
		"no log":     {context.Background(), []string{os.Args[0], "{port}"}, filepath.Join(dir, "no", "log"), "log"},
		"too late":   {over, []string{os.Args[0], "say", "{port}"}, log, "context canceled"},
	}
	for name, c := range cases {
		p, err := Start(c.ctx, c.command, 1, 1, c.log)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Start = %v, %v; want an error with %q", name, p, err, c.want)
		}
	}
}

func TestTheContextEndsWhileTheServerStarts(t *testing.T) {
	pids := pidFile(t)
	ctx, cancel := context.WithCancel(context.Background())
	p := start(t, ctx, "parent", pids, "listen", pids, "{port}")
	cancel()
	ended(t, p) // without any Kill
	kill(t, p, killed)
	groupGone(t, p) // the guard counts as a member until Kill has waited for it
}

func TestTheContextEndsWithTheServerUp(t *testing.T) {
	pids := pidFile(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := start(t, ctx, "parent", pids, "listen", pids, "{port}")
	up(t, p)
	cancel()
	ended(t, p)
	allGone(t, pids, 2)
}

// seeded gives the random numbers for a test and prints how to get them again.
func seeded(t *testing.T) *rand.Rand {
	s := *seed
	if s == 0 {
		s = rand.Uint64()
	}
	t.Logf("run again with: go test -run RandomMoments -seed=%d", s)
	return rand.New(rand.NewPCG(s, s))
}

func TestKillAtRandomMoments(t *testing.T) {
	random := seeded(t)
	for i := range 40 {
		pids := pidFile(t)
		ctx, cancel := context.WithCancel(context.Background())
		p := start(t, ctx, "parent", pids, "parent", pids, "listen", pids, "{port}")
		// Not a wait for anything: the sleep picks the moment to strike.
		time.Sleep(time.Duration(random.IntN(30_000)) * time.Microsecond)
		if i%4 == 0 {
			go cancel() // the context and Kill at once
		}
		kill(t, p, killed)
		groupGone(t, p)
		cancel()
		if t.Failed() {
			t.Fatalf("failed in round %d", i)
		}
	}
}

// A connection that is neither accepted nor refused says nothing, so it must
// not count as closed. A time limit of 1 ns makes such a connection at will.
func TestOnlyARefusalClosesThePort(t *testing.T) {
	port, err := freePort()
	must(err)
	if !refusesBefore(port, time.Now()) {
		t.Fatalf("nobody is on port %d, yet it was not refused", port)
	}
	old := dialLimit
	dialLimit = time.Nanosecond
	defer func() { dialLimit = old }()
	if refusesBefore(port, time.Now().Add(50*time.Millisecond)) {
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
	if !closes(listener.Addr().(*net.TCPAddr).Port) {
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
	if _, err := p.Kill(); err == nil || !strings.Contains(err.Error(), "processes are left") {
		t.Fatalf("Kill = %v, want an error that says processes are left", err)
	}
}
