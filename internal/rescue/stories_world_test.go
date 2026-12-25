// The three engines and the reader as TestStories plays them, around one real
// router. All connections are pairs of unix sockets: no ports, no files, and the
// engines see which of them the router dials.
package rescue

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

var storyEngines = []string{"engine-1:1", "engine-2:1", "engine-3:1"}

// dialled is one connection the router has made to an engine.
type dialled struct {
	address string
	conn    net.Conn // the end of the engine
}

// world is one story: what the router does arrives on the channels, and the
// test waits there. No wait ends a story that goes right.
type world struct {
	dials chan dialled
	logs  chan string
	lines chan string   // what the reader got, line by line, closed at the end
	done  chan struct{} // the handler of the router has returned
	quit  chan struct{} // the story is over

	reader net.Conn
	conns  []net.Conn // every end of an engine, to close them
	// How the answer ended, set before lines is closed.
	status     int
	conditions string
	broken     error // nil when the answer was ended in order
}

func pair() (ours, theirs net.Conn, err error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("making a pair of sockets: %w", err)
	}
	var ends [2]net.Conn
	for i, fd := range fds {
		file := os.NewFile(uintptr(fd), "pair")
		end, ferr := net.FileConn(file) // takes a copy of the file
		ends[i], err = end, errors.Join(err, ferr, file.Close())
	}
	return ends[0], ends[1], err
}

func (w *world) dial(ctx context.Context, _, address string) (net.Conn, error) {
	router, engine, err := pair()
	if err != nil {
		return nil, err
	}
	select {
	case w.dials <- dialled{address, engine}:
		return router, nil
	case <-ctx.Done(): // a router that dials for ever must not stay behind
		return nil, errors.Join(ctx.Err(), router.Close(), engine.Close())
	}
}

// Write takes the log of the router, one line for each call.
func (w *world) Write(p []byte) (int, error) {
	select {
	case w.logs <- strings.TrimSuffix(string(p), "\n"):
	case <-w.quit:
	}
	return len(p), nil
}

func (w *world) router() *Router {
	// The two long limits are there so that no time of the router decides anything.
	return &Router{Engines: storyEngines, Patience: time.Hour, status: time.Hour, dial: w.dial, Log: log.New(w, "", 0)}
}

// read is the reader: it puts the question over connection and takes the answer.
func (w *world) read(conn net.Conn, question wire.Question) {
	defer close(w.lines)
	body, err := json.Marshal(question)
	if err != nil {
		w.broken = err
		return
	}
	request, err := http.NewRequest(http.MethodPost, "http://router/answer", bytes.NewReader(body))
	if err != nil {
		w.broken = err
		return
	}
	request.Close = true
	if err := request.Write(conn); err != nil {
		w.broken = err
		return
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), request)
	if err != nil {
		w.broken = err
		return
	}
	defer response.Body.Close()
	w.status, w.conditions = response.StatusCode, response.Header.Get(wire.Conditions)
	lines := bufio.NewReader(response.Body)
	for {
		line, err := lines.ReadString('\n')
		if line != "" {
			select {
			case w.lines <- line:
			case <-w.quit:
				return
			}
		}
		if err != nil {
			if err != io.EOF {
				w.broken = err
			}
			return
		}
	}
}

// request reads what the router sends on one connection to an engine.
func request(conn net.Conn) (*http.Request, error) {
	if err := conn.SetReadDeadline(time.Now().Add(hang)); err != nil {
		return nil, err
	}
	r, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return nil, fmt.Errorf("reading a request of the router: %w", err)
	}
	return r, nil
}

// write sends one chunk of an answer.
func write(conn net.Conn, text string) error {
	_, err := fmt.Fprintf(conn, "%x\r\n%s\r\n", len(text), text)
	return err
}

// close ends the story: the reader goes away, so the router does too.
func (w *world) close() {
	close(w.quit)
	_ = w.reader.Close() // the story has its verdict
	for _, c := range w.conns {
		_ = c.Close() // most are closed already
	}
}

// short is what the reader got, without what is the same in every line.
func short(lines string) string {
	return "[" + strings.ReplaceAll(lines, `,"fingerprint":"0123456789abcdef","engine":"MARK"}`+"\n", "} ") + "]"
}

// quietLog is for the server: it says when a router cuts an answer.
func quietLog() *log.Logger { return log.New(io.Discard, "", 0) }
