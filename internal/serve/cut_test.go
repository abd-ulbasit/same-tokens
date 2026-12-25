package serve

// Over real TCP and on a clock: what ends an answer that is not whole, what does
// not, and what is left behind.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// A reader that closes only its sending side cancels the request, as one that is
// gone does, and can still read. What it reads must not end as a whole answer.
func TestReaderThatClosesItsSendingSide(t *testing.T) {
	for _, before := range []int{0, 3} {
		s := newServer(t, 6)
		url, ended := serve(t, s)
		conn, err := net.Dial("tcp", strings.TrimPrefix(url, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if err := conn.SetDeadline(time.Now().Add(patient)); err != nil {
			t.Fatal(err)
		}
		body := text(t, question(1, 4, 12))
		if _, err := fmt.Fprintf(conn, "POST /answer HTTP/1.1\r\nHost: engine\r\nContent-Length: %d\r\n\r\n%s", len(body), body); err != nil {
			t.Fatal(err)
		}
		hand(t, s)
		response, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil || response.StatusCode != 200 {
			t.Fatalf("%v, %v", response, err)
		}
		in := bufio.NewReader(response.Body)
		for range before {
			if err := s.step(); err != nil {
				t.Fatal(err)
			}
			if _, err := in.ReadBytes('\n'); err != nil {
				t.Fatal(err)
			}
		}
		if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
			t.Fatal(err)
		}
		await(t, ended, "the handler of who closed its sending side")
		if rest, err := io.ReadAll(in); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("after %d tokens: %q ended with %v, want it cut", before, bytes.TrimSpace(rest), err)
		}
	}
}

// Each write has the whole patience, however long the answer takes. The pause is
// longer than the patience: that is the point of the test, it waits for nothing.
func TestPatienceIsForOneWrite(t *testing.T) {
	m := tiny(t)
	s := newServer(t, 6)
	s.patience = time.Second
	url, _ := serve(t, s)
	q := question(1, 4, 4)
	asked := ask(context.Background(), url, text(t, q))
	hand(t, s)
	in := bufio.NewReader(status(t, asked, 200).Body)
	if err := s.step(); err != nil {
		t.Fatal(err)
	}
	first, err := in.ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(s.patience * 3 / 2)
	for s.line.Len() > 0 {
		if err := s.step(); err != nil {
			t.Fatal(err)
		}
	}
	got, err := lines(io.MultiReader(bytes.NewReader(first), in))
	if want := alone(t, m, q); err != nil || !slices.Equal(got, want) {
		t.Errorf("%v, %v; alone %v", got, err, want)
	}
}

// A server that runs for days must not keep a channel for every answer it gave.
func TestFinishedAnswersAreForgotten(t *testing.T) {
	m := tiny(t)
	s := newServer(t, 6)
	url, _ := serve(t, s)
	go s.Run()
	for i := range 3 {
		q := question(i, 5, 4)
		answered(t, url, q, alone(t, m, q))
	}
	finished(t, url)
	left := -1
	s.note(func() { left = len(s.answers) })
	if left != 0 {
		t.Errorf("%d answers are still kept", left)
	}
}
