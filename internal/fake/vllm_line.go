package fake

// The books of the fake of vLLM, as its scheduler keeps them: running requests
// take a block when their next token needs one, and when none is free the one
// that joined last is pushed out. It reads all it had again, later, in one
// step. A step that pushes somebody out lets nobody in.
//
// A step that gives a token is one call of the counters and one line of the log,
// and both are made where the thing happens, never worked out from a formula.

import (
	"io"
	"slices"
)

type vllmRequest struct {
	question []int
	known    []int // the question, then the answer so far
	want     int   // len(known) when the answer has its length
	blocks   int
	counted  bool // its question is in the count of tokens read
	stream   bool
	out      chan int // one token each, then closed
}

// left is how many tokens of the answer have not come.
func (r *vllmRequest) left() int { return r.want - len(r.known) }

type vllmCounters struct {
	calls, read, written, pushed int
}

type vllmLine struct {
	usable, used     int // blocks
	running, waiting []*vllmRequest
	counters         vllmCounters
	log              io.Writer
	logSteps         bool
	lines            int // of steps written, and so the number of the next
	settings         vllmSettings
	// done holds what a lie has done since the server was last idle.
	done map[string]int
	vllmHabits
}

func blocksFor(tokens int) int { return (tokens + vllmBlockSize - 1) / vllmBlockSize }

func (l *vllmLine) add(question []int, length int) *vllmRequest {
	if len(l.running)+len(l.waiting) == 0 {
		l.done = map[string]int{}
	}
	r := &vllmRequest{question: slices.Clone(question), known: slices.Clone(question),
		want: len(question) + length, out: make(chan int, length)} // nobody waits for a reader
	l.waiting = append(l.waiting, r)
	return r
}

func (l *vllmLine) release(r *vllmRequest) { l.used, r.blocks = l.used-r.blocks, 0 }

// drop takes out a request whose reader is gone.
func (l *vllmLine) drop(r *vllmRequest) {
	is := func(x *vllmRequest) bool { return x == r }
	if slices.ContainsFunc(l.running, is) {
		l.release(r)
	}
	l.running, l.waiting = slices.DeleteFunc(l.running, is), slices.DeleteFunc(l.waiting, is)
}

// room gives every running request the block its next token needs, and says
// whether somebody was pushed out for it.
func (l *vllmLine) room() (pushed bool) {
	for i := 0; i < len(l.running); i++ {
		r := l.running[i]
		need := blocksFor(len(r.known)) - r.blocks
		for need > l.usable-l.used {
			last := l.running[len(l.running)-1]
			l.running = l.running[:len(l.running)-1]
			l.release(last)
			l.waiting = slices.Insert(l.waiting, 0, last)
			pushed = true
			l.push(l)
			if last == r {
				return true
			}
		}
		r.blocks, l.used = r.blocks+need, l.used+need
	}
	return pushed
}

// admit lets in who has room for all it has to read, and says what they read.
func (l *vllmLine) admit() (reads, context int, again bool) {
	for len(l.waiting) > 0 && len(l.running) < l.most {
		r := l.waiting[0]
		need := blocksFor(len(r.known))
		if need > l.usable-l.used {
			break
		}
		r.blocks, l.used = need, l.used+need
		l.waiting, l.running = l.waiting[1:], append(l.running, r)
		reads, context = reads+1, context+len(r.known)
		if r.counted {
			again = true
			continue
		}
		// What is read again is not counted a second time.
		r.counted = true
		l.counters.read += len(r.question)
		context -= l.cached(r)
	}
	return reads, context, again
}

// step pushes out, lets in and gives each request that runs one token. The line
// of the log is written before any token leaves, as the real server does.
func (l *vllmLine) step() {
	pushed := l.room()
	written := vllmStep{generating: len(l.running)}
	if !pushed {
		written.reads, written.context, written.again = l.admit()
	}
	written.generated = written.generating
	if len(l.running) == 0 {
		return
	}
	now := slices.Clone(l.running)
	tokens := make([]int, len(now))
	for i, r := range now {
		tokens[i] = l.choose(r)
		r.known = append(r.known, tokens[i])
		l.counters.written++
		if r.left() == 0 {
			l.release(r)
			l.running = slices.DeleteFunc(l.running, func(x *vllmRequest) bool { return x == r })
		}
	}
	l.counters.calls++
	written.usage = 100 * float64(l.used) / float64(l.usable)
	if l.logSteps {
		l.write(l, written)
	}
	for i, r := range now {
		r.out <- tokens[i]
		if r.left() == 0 {
			close(r.out)
		}
	}
}
