package fake

// The fake of vLLM, taken through every situation of the table by the client
// that the tool uses for the real one. Each situation has servers of its own, as
// in a run of the tool, and a kill is a stream that is left in its middle.

import (
	"bytes"
	"context"
	"io"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/vllm"
)

// The sizes: eight questions of 20 to 27 tokens fit 128 blocks of 32 with their
// answers, and in 13 blocks push each other out after their answers have begun.
const (
	vllmLength, vllmCut  = 64, 32
	vllmMemory, vllmLow  = 128, 13
	vllmMaxLen, vllmMany = 256, 8
)

func vllmQuestions() (all [][]int) {
	for i := range vllmMany {
		var question []int
		for j := range 20 + i {
			question = append(question, 1000*(i+1)+j)
		}
		all = append(all, question)
	}
	return all
}

// sharedLog is a log that is read while the server writes it.
type sharedLog struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *sharedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *sharedLog) read() io.Reader {
	l.mu.Lock()
	defer l.mu.Unlock()
	return bytes.NewReader(bytes.Clone(l.text.Bytes()))
}

type vllmFixture struct {
	t      *testing.T
	server *vllmServer
	client vllm.Client
	log    *sharedLog
}

// honestOptions are what the command of the design sets.
func honestOptions(t *testing.T, lie string, blocks int) VLLMOptions {
	return VLLMOptions{Lie: lie, State: t.TempDir(), Blocks: blocks, MaxModelLen: vllmMaxLen, Dtype: "float32",
		MaxBatched: 2048, NoPrefixCache: true, NoAsync: true, LogSteps: true}
}

func serveVLLM(t *testing.T, o VLLMOptions) vllmFixture {
	t.Helper()
	log := &sharedLog{}
	o.Log = log
	fake, err := newVLLMServer(o)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(fake.handler())
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		t.Fatal(err)
	}
	return vllmFixture{t, fake, vllm.Client{Port: port}, log}
}

// reading is one reading of the counters and of the log, as the tool makes it.
func (f vllmFixture) reading() record.Counters {
	f.t.Helper()
	counters, err := f.client.Counters(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	steps := f.steps()
	counters.Steps = &steps
	return counters
}

func (f vllmFixture) steps() record.Steps {
	f.t.Helper()
	steps, err := vllm.Steps(f.log.read())
	if err != nil {
		f.t.Fatal(err)
	}
	return *steps
}

// asked is one run: what was sent and what came, between two readings.
type oneRun struct {
	before, after    record.Counters
	sent, received   int
	answers, longest int
	length           int
	together         bool
	answered         [][]int
}

func (f vllmFixture) run(sends [][]int, length int, together bool) oneRun {
	f.t.Helper()
	r := oneRun{length: length, together: together, answers: len(sends), answered: make([][]int, len(sends))}
	r.before = f.reading()
	if together {
		// No step before all are in the line, however slowly they arrive.
		f.server.mu.Lock()
		f.server.working = true
		f.server.mu.Unlock()
	}
	var wait sync.WaitGroup
	for i, send := range sends {
		ask := func() {
			defer wait.Done()
			event, err := f.client.Ask(context.Background(), send, length)
			if err != nil {
				f.t.Error(err)
			}
			r.answered[i] = event.Tokens
		}
		wait.Add(1)
		if together {
			go ask()
		} else {
			ask()
		}
	}
	if together {
		f.startWhenAllAreThere(len(sends))
	}
	wait.Wait()
	for i, send := range sends {
		r.sent, r.received = r.sent+len(send), r.received+len(r.answered[i])
		r.longest = max(r.longest, len(send))
	}
	r.after = f.reading()
	return r
}

// startWhenAllAreThere starts the steps that run held back.
func (f vllmFixture) startWhenAllAreThere(requests int) {
	f.t.Helper()
	there := func() int {
		f.server.mu.Lock()
		defer f.server.mu.Unlock()
		return len(f.server.line.waiting)
	}
	for end := time.Now().Add(time.Minute); there() < requests; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			f.t.Fatalf("%d of %d requests arrived", there(), requests)
		}
	}
	go f.server.work()
}

type firstHalf struct {
	before, after record.Steps
	question      []int
	received      []int
}

// half streams a question and leaves at the cut. The log is read before the
// question and after leaving, as before and after a kill.
func (f vllmFixture) half(question []int) firstHalf {
	f.t.Helper()
	h := firstHalf{question: question, before: f.steps()}
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	_ = f.client.Stream(ctx, question, vllmLength, func(e client.Event) {
		h.received = append(h.received, e.Tokens...)
		if len(h.received) >= vllmCut {
			leave()
		}
	})
	if len(h.received) < vllmCut {
		f.t.Fatalf("the stream ended after %d tokens", len(h.received))
	}
	h.after = f.steps()
	return h
}

// played is everything one kind of fake did in every situation.
type played struct {
	runs     []oneRun
	halves   []firstHalf
	earlier  []record.Steps // of each half's server, what its second half left
	settings []record.Server
	complete bool
	dtype    string // as asked for
}

func rest(question, answered []int) []int { return slices.Concat(question, answered[:vllmCut]) }

// play asks for this --dtype, the rest is as the design's command.
func play(t *testing.T, lie, dtype string) played {
	t.Helper()
	var p played
	p.complete, p.dtype = true, dtype
	server := func(blocks int) vllmFixture {
		options := honestOptions(t, lie, blocks)
		options.Dtype = dtype
		f := serveVLLM(t, options)
		settings, complete, err := f.client.Settings(context.Background(), f.log.read())
		if err != nil {
			t.Fatal(err)
		}
		p.settings, p.complete = append(p.settings, settings), p.complete && complete
		return f
	}
	sends := vllmQuestions()
	p.runs = append(p.runs, server(vllmMemory).run(sends, vllmLength, false))
	second := server(vllmMemory)
	p.runs = append(p.runs, second.run(sends, vllmLength, false), second.run(sends, vllmLength, true))
	p.runs = append(p.runs, server(vllmLow).run(sends, vllmLength, true))
	third := server(vllmMemory)
	firsts := third.run(sends, vllmCut, true)
	var rests [][]int
	for i, send := range sends {
		rests = append(rests, rest(send, firsts.answered[i]))
	}
	p.runs = append(p.runs, firsts, third.run(rests, vllmLength-vllmCut, true))
	// Two kills: of a new server, and of the one that answered the second half.
	killed, earlier := server(vllmMemory), record.Steps{}
	for _, send := range sends[:2] {
		h := killed.half(send)
		p.halves, p.earlier = append(p.halves, h), append(p.earlier, earlier)
		killed = server(vllmMemory)
		r := killed.run([][]int{rest(send, h.received)}, vllmLength-vllmCut, false)
		p.runs, earlier = append(p.runs, r), *r.after.Steps
	}
	return p
}
