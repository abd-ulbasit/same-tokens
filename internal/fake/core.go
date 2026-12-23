package fake

import "slices"

// counters are what the scheduler has done since the server started. Each one is
// added to at the place where the thing happens.
type counters struct {
	calls   int // batches of tokens calculated
	steps   int // the pieces those calls were cut into; llama.cpp does not report it
	read    int // question tokens calculated, each counted once
	written int // answer tokens, added when the answer ends
	cached  int // question tokens from a cache; an honest server has none
	drafts  int // guesses ahead; an honest server makes none
	pushed  int // requests whose memory was taken away
	lost    int // tokens that memory held; calculating them again is not "read"
	busy    int // requests in each call, added up, for one gauge
}

// request is one question being answered.
type request struct {
	tokens   []int // the question, then the answer so far
	question int   // how many of them are the question
	want     int   // how long the answer must be
	inMemory int   // how many of the tokens are calculated and held
	counted  int   // how many question tokens are counted as read
	stream   bool
	pushes   int // how often it was pushed out
	cached   int // tokens of the question that came from a cache
	textAt   int // the position, from 1, that shows the text of textOf; 0 for none
	textOf   int
	out      chan int // one value for each token of the answer, then closed
}

func newRequest(question []int, want int) *request {
	return &request{
		tokens:   slices.Clone(question),
		question: len(question),
		want:     want,
		out:      make(chan int, want), // the scheduler never waits for a reader
	}
}

func (r *request) answer() []int { return r.tokens[r.question:] }
func (r *request) done() bool    { return len(r.answer()) == r.want }

// core is the scheduler. It has no goroutines and no clock: whoever drives it
// decides when a call happens, so a test can decide it too.
//
// A request keeps its slot until its answer ends, also while it is pushed out.
type core struct {
	slots, memory, limit int
	waiting              []*request // no slot yet, oldest first
	running              []*request // holding a slot, oldest first
	counters
	habits
}

func newCore(slots, memory, limit int) *core {
	return &core{slots: slots, memory: memory, limit: limit, habits: honest()}
}

func (c *core) add(r *request) { c.waiting = append(c.waiting, r) }

// drop takes a request out, finished or not. It does nothing for one that has
// already left.
func (c *core) drop(r *request) {
	if i := slices.Index(c.waiting, r); i >= 0 {
		c.waiting = slices.Delete(c.waiting, i, i+1)
	}
	if i := slices.Index(c.running, r); i >= 0 {
		c.running = slices.Delete(c.running, i, i+1)
		c.written += len(r.answer())
		c.cached += r.cached
		c.ended(c, r)
	}
}

func (c *core) hasWork() bool { return len(c.waiting)+len(c.running) > 0 }
