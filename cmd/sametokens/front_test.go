package main

// The test binary standing in front of the real engine, for the engines that are
// asked many questions at once. The tiny model is so quick that it can have
// answered the first before the last one arrives, and then nobody was pushed out
// and "too little memory" is refused. So the first batch is held back until all
// of it is here. The engine is stopped while the batch is written to it, so that
// it cannot begin with one question before the others are there to be read.

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
)

// asFront is the variable of the environment that makes the test binary stand in
// front. Its value is the engine program.
const asFront = "SAMETOKENS_TEST_FRONT"

// batch is how many questions the tool has in progress at once.
const batch = 8

type front struct {
	engine  *os.Process
	address string // where the engine listens
	others  *httputil.ReverseProxy

	mu       sync.Mutex // guards the two below
	held     []heldQuestion
	released bool
}

type heldQuestion struct {
	body []byte
	sent chan net.Conn // gets the connection the question was written to
}

// serveFront starts the engine with args, but on a port of its own, and serves
// where args say. The engine is in our process group, so a kill takes both.
func serveFront(program string, args []string) error {
	at := slices.Index(args, "-serve") + 1
	if at == 0 || at == len(args) {
		return fmt.Errorf("no -serve in %q", args)
	}
	address := args[at]
	args = slices.Clone(args)
	args[at] = "127.0.0.1:0"
	engine := exec.Command(program, args...)
	said, err := engine.StderrPipe()
	if err != nil {
		return err
	}
	if err := engine.Start(); err != nil {
		return err
	}
	lines := bufio.NewReader(said)
	line, err := lines.ReadString('\n')
	port, found := strings.CutPrefix(strings.TrimSpace(line), "engine: listening on ")
	if err != nil || !found {
		return fmt.Errorf("the engine said %q: %v", line, err)
	}
	go func() { _, _ = io.Copy(os.Stderr, lines) }()
	f := &front{engine: engine.Process, address: port,
		others: httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: port})}
	f.others.FlushInterval = -1 // each line as it comes
	return http.ListenAndServe(address, f)
}

func (f *front) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/answer" {
		f.others.ServeHTTP(w, r)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		panic(fmt.Sprintf("front: reading a question: %v", err))
	}
	q := heldQuestion{body, make(chan net.Conn, 1)}
	f.mu.Lock()
	if f.released {
		f.mu.Unlock()
		r.Body = io.NopCloser(bytes.NewReader(body))
		f.others.ServeHTTP(w, r)
		return
	}
	if f.held = append(f.held, q); len(f.held) == batch {
		f.release()
	}
	f.mu.Unlock()
	relay(w, r, <-q.sent)
}

// release writes every held question to the stopped engine and lets it go on.
// The lock is held.
func (f *front) release() {
	must := func(err error) {
		if err != nil {
			panic(fmt.Sprintf("front: sending the batch: %v", err))
		}
	}
	f.released = true
	must(f.engine.Signal(syscall.SIGSTOP))
	sent := make([]net.Conn, len(f.held))
	for i, q := range f.held {
		conn, err := net.Dial("tcp", f.address)
		must(err)
		r, err := http.NewRequest(http.MethodPost, "http://"+f.address+"/answer", bytes.NewReader(q.body))
		must(err)
		must(r.Write(conn))
		sent[i] = conn
	}
	must(f.engine.Signal(syscall.SIGCONT))
	for i, q := range f.held {
		q.sent <- sent[i]
	}
	// For the test: this engine got its batch this way.
	file, err := os.OpenFile("batches", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	must(err)
	_, err = file.WriteString(".")
	must(err)
	must(file.Close())
}

// relay gives the reader what the engine sends on conn, each piece as it comes.
func relay(w http.ResponseWriter, r *http.Request, conn net.Conn) {
	defer conn.Close()
	response, err := http.ReadResponse(bufio.NewReader(conn), r)
	if err != nil {
		panic(fmt.Sprintf("front: reading the answer: %v", err))
	}
	defer response.Body.Close()
	for name, values := range response.Header {
		w.Header()[name] = values
	}
	w.WriteHeader(response.StatusCode)
	flow := http.NewResponseController(w)
	piece := make([]byte, 4096)
	for {
		n, err := response.Body.Read(piece)
		// A reader that is gone needs no more.
		if _, gone := w.Write(piece[:n]); gone != nil || flow.Flush() != nil || err != nil {
			return
		}
	}
}
