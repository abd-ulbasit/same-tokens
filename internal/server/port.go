package server

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"syscall"
	"time"
)

// Variables so that tests can make a busy port and a connection that hangs.
var (
	pickPort  = freePort
	dialLimit = time.Second     // for one attempt to connect
	portWait  = 5 * time.Second // for a killed server's port to close
)

// The rule: a port is closed when a connection to it is refused, and only then.
// A connection that is accepted, times out, or is cut off says that something
// may still be there. That can be so for a moment after a kill, because the
// system closes a dead process's sockets a little after the signal, and a child
// may die later than its parent. So we try again until the deadline, and call
// the port open if it never refused.
func refusesBefore(port int, deadline time.Time) bool {
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	for {
		conn, err := net.DialTimeout("tcp", address, dialLimit)
		if errors.Is(err, syscall.ECONNREFUSED) {
			return true
		}
		if err == nil {
			conn.Close()
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond) // between two looks
	}
}

func closes(port int) bool { return refusesBefore(port, time.Now().Add(portWait)) }

// freePort asks the system for a port that nothing listens on.
func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("pick a free port: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	return port, listener.Close()
}

// unusedPort picks a port and makes sure that nobody answers there: the tool
// must never talk to a server it did not start.
//
// Two calls of Start at the same moment can make a free port look busy: the
// program that one of them starts holds the other's listener for an instant.
// The tool starts one server after another.
func unusedPort() (int, error) {
	port, err := pickPort()
	if err != nil {
		return 0, err
	}
	if !refusesBefore(port, time.Now()) {
		return 0, fmt.Errorf("port %d of 127.0.0.1 is busy: it does not refuse a connection", port)
	}
	return port, nil
}
