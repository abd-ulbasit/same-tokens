package main

// Serving from inside the test's own process, where what the program is made of
// can be replaced.

import (
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/schedule"
	"github.com/abd-ulbasit/same-tokens/internal/serve"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// A file that is replaced while the model loads must not give its sum: a wrong
// model file and a program that cannot be read give the program's error.
func TestProgramIsReadBeforeTheModel(t *testing.T) {
	unread := errors.New("the program cannot be read")
	program = func() ([]byte, error) { return nil, unread }
	defer func() { program = readProgram }()
	o := options{model: "there is no such file", sizeName: "tiny", sizes: engine.Tiny}
	if err := serveQuestions(o, io.Discard); !errors.Is(err, unread) {
		t.Errorf("%v, want %v", err, unread)
	}
}

// Serving gets a pool of -blocks blocks. An address that is taken ends it after
// the pool is made.
func TestPoolOfServe(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	made := 0
	makePool = func(s engine.Sizes, blocks int) *memory.Pool { made = blocks; return newPool(s, blocks) }
	defer func() { makePool = newPool }()
	o, _ := tinyModel(t)
	o.together, o.blocks, o.serve = 2, 7, taken.Addr().String()
	if err := serveQuestions(o, io.Discard); err == nil || made != 7 {
		t.Errorf("%v and a pool of %d blocks, want the address refused and 7", err, made)
	}
}

// deaf is a port that cannot take a connection.
type deaf struct{ err error }

func (d deaf) Accept() (net.Conn, error) { return nil, d.err }
func (d deaf) Close() error              { return nil }
func (d deaf) Addr() net.Addr            { return &net.TCPAddr{} }

// An engine that no longer takes connections must end, not stay and look alive.
func TestEndOfTheHTTPServerIsReported(t *testing.T) {
	o, model := tinyModel(t)
	line := schedule.New(model, newPool(o.sizes, 1), o.settings(1))
	broken := errors.New("accept failed")
	ended := make(chan error, 1)
	go func() { ended <- answerOn(deaf{broken}, serve.New(model, line, wire.State{})) }()
	select {
	case err := <-ended:
		if !errors.Is(err, broken) {
			t.Errorf("%v, want %v", err, broken)
		}
	case <-time.After(within):
		t.Fatalf("still serving after %v", within)
	}
}

// Two long questions at once share steps. Each alone takes a step for each token
// of its answer, so both in less than the sum of that were in the line together.
// The second can come after the first has its answer, so pairs are sent until
// one shared: with one at a time, none ever does.
func TestServedTogether(t *testing.T) {
	s := startTiny(t, "-blocks", "32")
	q := wire.Question{Tokens: []int{1, 2, 3, 4}, Length: 250}
	for end := time.Now().Add(within / 2); ; {
		before := s.state(t).Steps
		var both sync.WaitGroup
		for range 2 {
			both.Add(1)
			go func() {
				defer both.Done()
				response, err := s.post(t, q)
				if err != nil {
					t.Error(err)
					return
				}
				defer response.Body.Close()
				if _, err := io.Copy(io.Discard, response.Body); err != nil || response.StatusCode != 200 {
					t.Errorf("status %d, %v", response.StatusCode, err)
				}
			}()
		}
		both.Wait()
		if steps := s.state(t).Steps - before; steps < 2*q.Length {
			return
		} else if t.Failed() || time.Now().After(end) {
			t.Fatalf("two answers of %d tokens took %d steps: they never shared one", q.Length, steps)
		}
	}
}
