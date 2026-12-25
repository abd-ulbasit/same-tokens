package server

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"strconv"
	"syscall"
	"time"
)

// Server ports are 20000 to 24999 and claims are 5000 higher. The system hands
// out neither by itself: Linux starts at 32768
// (https://docs.kernel.org/networking/ip-sysctl.html, ip_local_port_range),
// macOS at 49152 (sysctl net.inet.ip.portrange.first).
const firstPort, portCount, claimOffset = 20000, 5000, 5000

// ErrStillAnswers says that a look at a port was accepted: something is there.
var ErrStillAnswers = errors.New("it still answers")

// NoLocalPorts says what is wrong and what to do when err is that this computer
// has no local ports left, and returns any other error as it is. A connection
// holds a local port while it is open, and the side that closes it first holds
// it for a while after (TIME_WAIT), so many runs side by side can use them all
// up. A refused connection holds none. TIME_WAIT is 60 seconds on Linux
// (https://github.com/torvalds/linux/blob/master/include/net/tcp.h,
// TCP_TIMEWAIT_LEN; it may reuse a port sooner on loopback, see tcp_tw_reuse)
// and 30 on macOS (twice net.inet.tcp.msl, which is 15 seconds,
// https://github.com/apple-oss-distributions/xnu/blob/main/bsd/netinet/tcp_timer.h),
// so "about a minute" is long enough on both.
func NoLocalPorts(err error) error {
	if !errors.Is(err, syscall.EADDRNOTAVAIL) {
		return err
	}
	return fmt.Errorf("this computer has no local ports left, so no connection can be made: "+
		"wait about a minute, or run fewer at once: %w", err)
}

// Variables so that tests can make a busy port and a connection that hangs or
// cannot be made.
var (
	dial      = net.DialTimeout
	pickPort  = func() int { return firstPort + rand.IntN(portCount) }
	dialLimit = time.Second     // for one attempt to connect
	portWait  = 5 * time.Second // for a killed server's port to close
)

// The rule: a port is closed when a connection to it is refused, and only then.
// A connection that is accepted, times out, or is cut off says that something
// may still be there. That can be so for a moment after a kill, because the
// system closes a dead process's sockets a little after the signal, and a child
// may die later than its parent. So we try again until the deadline, and call
// the port open if it never refused. The error then says what the last look saw.
func refusesBefore(port int, deadline time.Time) error {
	address := local(port)
	for {
		conn, err := dial("tcp", address, dialLimit)
		if errors.Is(err, syscall.ECONNREFUSED) {
			return nil
		}
		if err == nil {
			conn.Close()
		}
		// Cut off while connecting is an answer too: somebody there did it.
		if err == nil || errors.Is(err, syscall.ECONNRESET) {
			err = ErrStillAnswers
		}
		if !time.Now().Before(deadline) {
			return NoLocalPorts(err)
		}
		time.Sleep(20 * time.Millisecond) // between two looks
	}
}

func closes(port int) error { return refusesBefore(port, time.Now().Add(portWait)) }

func local(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

// claimPort picks a port for a server that nobody answers on, and claims it by
// listening claimOffset higher until the claim is closed, which the system also
// does when the tool ends. No other user of this package can then have the port.
// The system's own choice of a free port would not do: it can give the number
// to another program before our server listens on it.
func claimPort() (int, net.Listener, error) {
	var last error
	for range 100 {
		port := pickPort()
		claim, err := net.Listen("tcp", local(port+claimOffset))
		if err == nil {
			if err = refusesBefore(port, time.Now()); err == nil {
				return port, claim, nil
			}
			claim.Close()
			// Another port would not help, and "no port was free" would be wrong.
			if errors.Is(err, syscall.EADDRNOTAVAIL) {
				return 0, nil, fmt.Errorf("looking whether port %d is free: %w", port, err)
			}
		}
		last = fmt.Errorf("port %d: %w", port, err)
	}
	return 0, nil, fmt.Errorf("no port from %d to %d was free in 100 tries, the last: %w",
		firstPort, firstPort+portCount-1, last)
}
