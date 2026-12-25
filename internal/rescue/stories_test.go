// TestStories walks the real router through the model of the hand-over,
// specs/rescue.qnt. The model checker wrote down every state the model can be in
// and every step it allows there (specs/rescue.map). For each state and each of
// its steps the test takes a new router by the shortest way to the state, takes
// that step, and compares what the reader got, what the router remembers and
// which engines it asked with the state the map names. The test plays the three
// engines and the reader, over HTTP. Then it lets the answer end, so that every
// line the router sent is compared, also one nobody waited for.
//
// What the router remembers cannot be read from outside, but it says it: in the
// log line when it leaves an engine, and in the question to the next one.
//
// What it shows: in these sizes (3 tokens, 3 tries, one answer) the router does
// what the model does. It does not know of engines that send other things than
// the model does, and the longer ways to a state are not walked. Two things the
// model leaves out: before the rest of an answer the router reads the state of
// the engine, so an engine here answers that, with the same conditions. And the
// model stops at three tries, while the router stops after three in a row that
// gave no new token: after progress it may ask once more where the map ends.
// That is no fault. The story ends there, with that question looked at.
//
// Without it a router that loses, doubles or changes a token in one rare order
// of events would pass.
package rescue

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// The steps of the map (docs/milestones/4-interfaces.md, "The model of the
// hand-over"). With fewer, a part of the model was not asked about.
const allStories = 27937

// With -short the stories with the shortest ways are played, so that a plant is
// done well within its minute. scripts/check-go.sh does not use -short: the full
// number above is what counts.
const shortStories = 3000

// front is the server of one router at a time, for one worker.
type front struct {
	conns   chan net.Conn
	closed  chan struct{}
	current atomic.Pointer[world]
}

func (f *front) Accept() (net.Conn, error) {
	select {
	case c := <-f.conns:
		return c, nil
	case <-f.closed:
		return nil, net.ErrClosed
	}
}

func (f *front) Close() error   { close(f.closed); return nil }
func (f *front) Addr() net.Addr { return &net.UnixAddr{Name: "front", Net: "unix"} }

func (f *front) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	world := f.current.Load()
	defer close(world.done) // also when the router cuts the answer by a panic
	world.router().ServeHTTP(w, r)
}

// tell plays story number: the way to a state, then the step a.
func (f *front) tell(states []modelState, number int, way []arrow, a arrow) error {
	reader, router, err := pair()
	if err != nil {
		return err
	}
	w := &world{
		dials: make(chan dialled, 8), logs: make(chan string, 8), lines: make(chan string, 8),
		done: make(chan struct{}), quit: make(chan struct{}), reader: reader,
	}
	// The number is the first token, so that no request of another story passes for one of this.
	s := &story{world: w, question: wire.Question{Tokens: []int{number, 2, 3}, Length: answerLong, Temperature: 0.8, Seed: 7}}
	defer w.close()
	f.current.Store(w)
	f.conns <- router
	go w.read(reader, s.question)
	for i, step := range append(slices.Clip(way), a) {
		if err := s.play(step, states[step.from], states[step.to]); err != nil {
			return fmt.Errorf("at step %d, %v: %w", i+1, step, err)
		}
	}
	return s.finish(states[a.to])
}

// tally is what was played. Of the stories that end by leaving a living engine,
// half do it by a wrong line.
type tally struct{ stories, endCut, endWrong int }

var wholeModel = tally{stories: allStories, endCut: 1124, endWrong: 1123}

// failure is the failed story with the lowest number among those that were played.
type failure struct {
	mu     sync.Mutex
	number int
	err    error
}

func (f *failure) add(number int, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err == nil || number < f.number {
		f.number, f.err = number, err
	}
}

func (f *failure) happened() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err != nil
}

// playAll plays the first stories of the map, 4 at once, and stops at a
// failure. The states are numbered in order of the length of their way.
func playAll(states []modelState, ways [][]arrow, first int) (tally, error) {
	var arrows []arrow
	for _, s := range states {
		arrows = append(arrows, s.arrows...)
	}
	var next, played, endCut, endWrong atomic.Int64
	var failed failure
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			f := &front{conns: make(chan net.Conn), closed: make(chan struct{})}
			server := &http.Server{Handler: f, ErrorLog: quietLog()}
			go func() { _ = server.Serve(f) }() // it ends when the server is closed
			defer server.Close()
			for n := int(next.Add(1) - 1); n < min(first, len(arrows)) && !failed.happened(); n = int(next.Add(1) - 1) {
				a := arrows[n]
				if err := f.tell(states, n, ways[a.from], a); err != nil {
					failed.add(n, fmt.Errorf("story %d: state %d (%s), reached by %v, then %v to state %d (%s)\n%w",
						n, a.from, states[a.from].text, ways[a.from], a, a.to, states[a.to].text, err))
					return
				}
				played.Add(1)
				if from := states[a.from]; a.what == "leave" && from.lives(from.hears) {
					if a.wrongLine {
						endWrong.Add(1)
					} else {
						endCut.Add(1)
					}
				}
			}
		})
	}
	workers.Wait()
	return tally{int(played.Load()), int(endCut.Load()), int(endWrong.Load())}, failed.err
}

func rescueFiles(t *testing.T) (text string, model []byte) {
	t.Helper()
	written, err := os.ReadFile("../../specs/rescue.map")
	if err != nil {
		t.Fatal(err)
	}
	model, err = os.ReadFile("../../specs/rescue.qnt")
	if err != nil {
		t.Fatal(err)
	}
	return string(written), model
}

func TestStories(t *testing.T) {
	states, err := readMap(rescueFiles(t))
	if err != nil {
		t.Fatal(err)
	}
	ways, err := shortestWays(states)
	if err != nil {
		t.Fatal(err)
	}
	first := allStories + 1 // one more, so that a map that is too long shows
	if testing.Short() {
		first = shortStories
	}
	seen, err := playAll(states, ways, first)
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case testing.Short() && seen.stories != shortStories:
		t.Fatalf("played %d stories, want %d", seen.stories, shortStories)
	case !testing.Short() && seen != wholeModel:
		t.Fatalf("played %+v, the whole model is %+v", seen, wholeModel)
	}
	if testing.Short() {
		t.Logf("played %d of %d stories", seen.stories, allStories)
	} else {
		t.Logf("played all %d stories", seen.stories)
	}
}
