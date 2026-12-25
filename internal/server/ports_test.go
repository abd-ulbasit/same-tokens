package server

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// everyLookFails makes every look at a port end as a connect that gives errno.
func everyLookFails(t *testing.T, errno syscall.Errno) {
	old := dial
	dial = func(string, string, time.Duration) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", errno)}
	}
	t.Cleanup(func() { dial = old })
}

func saysNoPorts(err error) bool {
	return errors.Is(err, syscall.EADDRNOTAVAIL) && strings.Contains(err.Error(), "no local ports left") &&
		strings.Contains(err.Error(), "wait about a minute, or run fewer at once")
}

func TestAStartWithoutLocalPorts(t *testing.T) {
	everyLookFails(t, syscall.EADDRNOTAVAIL)
	port, claim, err := claimPort()
	if err == nil {
		claim.Close()
		t.Fatalf("got port %d although none could be looked at", port)
	}
	if !saysNoPorts(err) || strings.Contains(err.Error(), "was free") {
		t.Error(err)
	}
}

// The port is not seen to close, so it does not count as closed, but nothing
// answered either.
func TestAKillWithoutLocalPorts(t *testing.T) {
	shortenPortWait(t)
	p := start(t, context.Background(), "idle", pidFile(t), "{port}")
	everyLookFails(t, syscall.EADDRNOTAVAIL)
	end, err := p.Kill()
	must(err)
	if end.PortClosed || errors.Is(end.Open, ErrStillAnswers) || !saysNoPorts(end.Open) {
		t.Errorf("%+v", end)
	}
}

func TestOnlyAnAnswerCountsAsAnswering(t *testing.T) {
	for errno, answered := range map[syscall.Errno]bool{syscall.ECONNRESET: true, syscall.ETIMEDOUT: false} {
		everyLookFails(t, errno)
		if err := refusesBefore(1, time.Now()); errors.Is(err, ErrStillAnswers) != answered || err == nil {
			t.Errorf("%v: %v", errno, err)
		}
	}
}

// The claim is what keeps others off a port. A start that gives up must not keep it.
func TestAStartWithoutLocalPortsKeepsNoClaim(t *testing.T) {
	port := freeNumber(t)
	pick(t, inOrder(port))
	everyLookFails(t, syscall.EADDRNOTAVAIL)
	if _, _, err := claimPort(); !saysNoPorts(err) {
		t.Fatal(err)
	}
	claim, err := net.Listen("tcp", local(port+claimOffset))
	if err != nil {
		t.Fatalf("the claim is still held: %v", err)
	}
	must(claim.Close())
}
