// The holdback is what the design calls the gate. It is not called gate here:
// internal/gate is another thing in this repository.
//
// It stands between the router and one engine. An engine that writes a tiny
// model is often done before it can be killed. So the holdback lets only the
// first lines of an answer through, and the kill comes while the rest waits
// here. It makes the network slow, not the engine. All else passes as it is.
// If it were wrong, the hand-over would be somewhere else than the plan says,
// or the router would not see the end that a dead program leaves.

package main

import (
	"bufio"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"sync"
)

// partOf is how much of the line behind the cut passes: the cut mod this many
// bytes. A line is longer, so it is never whole.
const partOf = 40

// holding is what one round asks of the holdback.
type holding struct {
	cut      int           // whole lines that pass, 0 to pass everything
	reached  chan struct{} // gets one for each answer that is held
	released chan struct{} // closed at the kill
}

type holdback struct {
	client *http.Client

	mu     sync.Mutex
	engine string // host:port of the engine behind it
	now    holding
}

func newHoldback() *holdback {
	// A connection of its own for each request, as the router makes them.
	return &holdback{client: &http.Client{Transport: &http.Transport{DisableKeepAlives: true, DisableCompression: true}}}
}

// aim says which engine is behind the holdback from now on.
func (h *holdback) aim(engine string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.engine = engine
}

// hold has the answers that begin from now on stop after cut lines. The channel
// gets one for each of the two answers that got there.
func (h *holdback) hold(cut int) <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.now = holding{cut: cut, reached: make(chan struct{}, 2), released: make(chan struct{})}
	return h.now.reached
}

// release throws away what is held and cuts those connections.
func (h *holdback) release() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.now.released != nil {
		close(h.now.released)
	}
	h.now = holding{}
}

func (h *holdback) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	engine, now := h.engine, h.now
	h.mu.Unlock()
	request := r.Clone(r.Context())
	request.RequestURI = ""
	request.URL = &url.URL{Scheme: "http", Host: engine, Path: r.URL.Path}
	response, err := h.client.Do(request)
	if err != nil {
		// Like the engine that cannot be reached: the connection just ends.
		panic(http.ErrAbortHandler)
	}
	defer response.Body.Close()
	maps.Copy(w.Header(), response.Header)
	w.WriteHeader(response.StatusCode)
	send(w, nil)
	if now.cut == 0 || r.URL.Path != "/answer" || response.StatusCode != http.StatusOK {
		pass(w, response.Body)
		return
	}
	holdAt(w, r, bufio.NewReader(response.Body), now)
}

// send writes data to the router now. When it cannot, the connection is cut.
func send(w http.ResponseWriter, data []byte) {
	_, err := w.Write(data)
	if err == nil {
		err = http.NewResponseController(w).Flush()
	}
	if err != nil {
		panic(http.ErrAbortHandler)
	}
}

// pass sends all that comes, as it comes. An end that is not in order is passed
// on as one.
func pass(w http.ResponseWriter, body io.Reader) {
	data := make([]byte, 4096)
	for {
		n, err := body.Read(data)
		if n > 0 {
			send(w, data[:n])
		}
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			panic(http.ErrAbortHandler)
		}
	}
}

// holdAt sends the lines up to the cut and a part of the next one, says that it
// got there, and waits for the release. An answer that ends before the cut
// passes as it is.
func holdAt(w http.ResponseWriter, r *http.Request, lines *bufio.Reader, now holding) {
	for i := 0; i <= now.cut; i++ {
		line, err := lines.ReadBytes('\n')
		switch {
		case err != nil && errors.Is(err, io.EOF):
			send(w, line)
			return
		case err != nil:
			send(w, line)
			panic(http.ErrAbortHandler)
		case i == now.cut:
			line = line[:min(now.cut%partOf, len(line))]
		}
		send(w, line)
	}
	now.reached <- struct{}{}
	// The rest is read and thrown away, so that the engine is not held up. This
	// ends when its answer is complete or the engine is gone.
	_, _ = io.Copy(io.Discard, lines) // how it ends does not matter: none of it passes
	select {
	case <-now.released:
	case <-r.Context().Done():
	}
	panic(http.ErrAbortHandler)
}
