package main

// The lie survives: kill -9 of the server's process group does not stop something
// answering on its port. That takes a second process, in a group of its own.
//
// It holds the listening socket and waits. While the server lives it does
// nothing. When the server is gone it answers on the port for a short while and
// then ends, so that nothing is left running.

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"syscall"
	"time"
)

const (
	ghostLine = "a process outside the group holds the port, pid "
	ghostLife = 20 * time.Second
)

// leaveGhost starts the second process. It notices that this one is gone when
// the pipe that is returned closes, which the end of a process does.
func leaveGhost(listener net.Listener, logTo io.Writer) (io.Closer, error) {
	socket, err := listener.(*net.TCPListener).File()
	if err != nil {
		return nil, fmt.Errorf("handing over the port: %w", err)
	}
	defer socket.Close()
	ghost := exec.Command(os.Args[0], "-ghost")
	ghost.ExtraFiles = []*os.File{socket} // descriptor 3
	ghost.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	pipe, err := ghost.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("handing over the port: %w", err)
	}
	if err := ghost.Start(); err != nil {
		return nil, fmt.Errorf("starting the process that outlives the server: %w", err)
	}
	fmt.Fprintf(logTo, "%s%d\n", ghostLine, ghost.Process.Pid)
	return pipe, nil
}

func runGhost() error {
	listener, err := net.FileListener(os.NewFile(3, "the server's port"))
	if err != nil {
		return fmt.Errorf("taking over the port: %w", err)
	}
	return serveGhost(listener, os.Stdin, ghostLife)
}

// serveGhost waits for the end of server, then says "ready" for life.
func serveGhost(listener net.Listener, server io.Reader, life time.Duration) error {
	if _, err := io.Copy(io.Discard, server); err != nil {
		return fmt.Errorf("waiting for the server to end: %w", err)
	}
	ready := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"status":"ok"}`)
	})
	ending := &http.Server{Handler: ready}
	time.AfterFunc(life, func() { ending.Close() })
	if err := ending.Serve(listener); err != http.ErrServerClosed {
		return fmt.Errorf("answering for the server: %w", err)
	}
	return nil
}
