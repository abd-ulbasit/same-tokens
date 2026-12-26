package main

// The test binary standing in front of the real engine, for the engines that are
// asked many questions at once. The tiny model is so quick that it can have
// answered the first before the last one arrives, and then nobody was pushed out
// and "too little memory" is refused. So the first batch is held back until all
// of it is here. The engine is stopped while the batch is written to it, so that
// it cannot begin with one question before the others are there to be read. That
// holds when this process is slow between two writes. No test here fails without
// it on a quiet machine. With 30 ms put between two writes, the tiny test failed
// 5 of 5 times without the stop and 0 of 5 with it. What the engine does once it
// goes on is not held.

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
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
	if err := note("behind", engine.Process.Pid); err != nil {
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

// note adds a line to a file of the folder, for the test to read.
func note(name string, what int) error {
	file, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(file, what)
	return errors.Join(err, file.Close())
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
	// A panic here would leave the lock held and the other questions waiting.
	// The end of the program cuts them all, and the tool ends the engine too.
	must := func(err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, "front: sending the batch:", err)
			os.Exit(1)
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
	// For the test: this engine got so many questions as one batch.
	must(note("batches", len(f.held)))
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
		if _, gone := w.Write(piece[:n]); gone != nil || flow.Flush() != nil || err == io.EOF {
			return
		}
		// A return would end the answer in order, as if it were whole.
		if err != nil {
			panic(http.ErrAbortHandler)
		}
	}
}

// An engine that breaks the connection gives the same error through the front.
func TestFrontKeepsABrokenAnswerBroken(t *testing.T) {
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "the last line\n")
		_ = http.NewResponseController(w).Flush()
		panic(http.ErrAbortHandler)
	}))
	defer broken.Close()
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := net.Dial("tcp", broken.Listener.Addr().String())
		if err == nil {
			err = r.Write(conn)
		}
		if err != nil {
			t.Error(err)
			return
		}
		relay(w, r, conn)
	}))
	defer front.Close()
	read := func(url string) (string, string) {
		response, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		text, err := io.ReadAll(response.Body)
		return string(text), fmt.Sprint(err)
	}
	text, said := read(broken.URL)
	through, got := read(front.URL)
	if said == "<nil>" || through != text || got != said {
		t.Errorf("through the front %q and %s, directly %q and %s", through, got, text, said)
	}
}
