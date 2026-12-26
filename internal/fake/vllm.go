package fake

// The fake of vLLM 0.36.0 on a CPU: /health, /v1/completions and /metrics, and
// the log its stderr has, with the settings and a line for each step. The books
// are kept in vllm_line.go, the lies are in vllm_lies.go.
//
// Simpler than the real one, and why that is enough for the tool:
//   - it answers only at temperature 0, which is all the tool asks;
//   - a prompt is always read in one step, as with --max-num-batched-tokens 2048;
//   - a step takes a fixed short time, and an idle server waits a moment before
//     its first one, so that questions sent together share it;
//   - the text of a token is its number, as there is no tokenizer.
//
// It exists so that the client, the tool and the rules for vLLM can be held
// against a server whose right table is known. If its log and counters did not
// fit as the real ones do, a rule that refuses honest numbers, or one that lets
// wrong ones pass, would look right.

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// VLLMOptions say how a fake of vLLM behaves. All but Lie, State, Log and Pause
// are what flags of the real command set.
type VLLMOptions struct {
	Lie   string
	State string    // folder that outlives the process
	Log   io.Writer // the standard error of the server
	Port  int       // as the log says it
	// Pause is waited before the last token of a stream, so that there is time
	// to kill the server: 0 in a test, where nobody is killed.
	Pause time.Duration

	Blocks      int    // --num-gpu-blocks-override; one of them is kept back
	MaxModelLen int    // --max-model-len
	Dtype       string // --dtype: float32, bfloat16 or auto
	Seed        int
	MaxBatched  int // --max-num-batched-tokens
	// The switches --no-enable-prefix-caching, --no-async-scheduling and
	// --enable-logging-iteration-details.
	NoPrefixCache, NoAsync, LogSteps bool
}

const (
	vllmBlockSize = 32
	// Longer than for the other fakes: a question that misses the first step of
	// the others changes who is pushed out, and a test must not depend on that.
	vllmGather = 100 * time.Millisecond
)

type vllmServer struct {
	options VLLMOptions
	start   int // of a server in this state folder, for the start mark
	arrived chan struct{}
	gathers time.Duration // how long with no new request before the steps start

	mu      sync.Mutex // guards all below
	line    *vllmLine
	working bool
}

// NewVLLM gives a fake of vLLM that has just started, and writes the log of its
// start.
func NewVLLM(o VLLMOptions) (http.Handler, error) {
	s, err := newVLLMServer(o)
	if err != nil {
		return nil, err
	}
	return s.handler(), nil
}

func newVLLMServer(o VLLMOptions) (*vllmServer, error) {
	if o.Lie == "" {
		o.Lie = "none"
	}
	lie, known := vllmLies[o.Lie]
	if !known {
		return nil, fmt.Errorf("starting the fake vLLM: there is no lie %q for it, only %s",
			o.Lie, strings.Join(VLLMLies(), ", "))
	}
	if o.Blocks < 2 || o.MaxModelLen < 2 || o.MaxBatched < 1 || o.State == "" || o.Log == nil {
		return nil, fmt.Errorf("starting the fake vLLM: blocks %d and max model length %d must each be 2 or more, "+
			"max batched tokens %d 1 or more, and it needs a state folder and a log", o.Blocks, o.MaxModelLen, o.MaxBatched)
	}
	if !slices.Contains([]string{"float32", "bfloat16", "auto"}, o.Dtype) {
		return nil, fmt.Errorf("starting the fake vLLM: dtype %q, want float32, bfloat16 or auto", o.Dtype)
	}
	start, err := countStart(o.State)
	if err != nil {
		return nil, fmt.Errorf("starting the fake vLLM: %w", err)
	}
	s := &vllmServer{options: o, start: start, arrived: make(chan struct{}, 1), gathers: vllmGather}
	s.line = &vllmLine{usable: o.Blocks - 1, log: o.Log, logSteps: o.LogSteps,
		settings: vllmSettingsOf(o), vllmHabits: honestVLLM()}
	lie(s.line)
	if err := s.line.writeStart(o.Port); err != nil {
		return nil, fmt.Errorf("starting the fake vLLM: writing its log: %w", err)
	}
	s.line.started(s.line)
	return s, nil
}

func (s *vllmServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /metrics", s.metrics)
	mux.HandleFunc("POST /v1/completions", s.completions)
	return mux
}

func (s *vllmServer) health(w http.ResponseWriter, _ *http.Request) { vllmHeader(w) }

// refuses says why this server would not take a prompt and its answer.
func (s *vllmServer) refuses(q vllmQuestion) error {
	if len(q.Prompt) >= s.options.MaxModelLen {
		return fmt.Errorf("This model's maximum context length is %d tokens. However, your prompt contains %d "+
			"input tokens.", s.options.MaxModelLen, len(q.Prompt))
	}
	for _, token := range q.Prompt {
		if token < 0 || token >= vocabulary {
			return fmt.Errorf("Token id %d is out of vocabulary", token)
		}
	}
	// The real server would push it out again and again; better said at once.
	if need := blocksFor(len(q.Prompt) + q.MaxTokens - 1); need > s.line.usable {
		return fmt.Errorf("it needs %d blocks, there are %d", need, s.line.usable)
	}
	return nil
}

// join takes a question into the line and sees that steps are made.
func (s *vllmServer) join(q vllmQuestion) (*vllmRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refuses(q); err != nil {
		return nil, err
	}
	// As the real one: an answer that does not fit the length of the model is
	// cut short, and nothing says so.
	want := min(q.MaxTokens, s.options.MaxModelLen-len(q.Prompt))
	if want < 1 {
		return nil, errors.New("there is no room for an answer")
	}
	r := s.line.add(q.Prompt, want)
	r.stream = q.Stream
	select {
	case s.arrived <- struct{}{}:
	default: // a signal is already waiting
	}
	if !s.working {
		s.working = true
		go s.work()
	}
	return r, nil
}

func (s *vllmServer) leave(r *vllmRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.line.drop(r)
}

func (s *vllmServer) work() {
	s.gather()
	for {
		wait, more := s.call()
		if !more {
			return
		}
		time.Sleep(wait)
	}
}

// gather waits for requests that are about to arrive.
func (s *vllmServer) gather() {
	quiet := time.NewTimer(s.gathers)
	defer quiet.Stop()
	for {
		select {
		case <-s.arrived:
			quiet.Reset(s.gathers)
		case <-quiet.C:
			return
		}
	}
}

// call makes one step.
func (s *vllmServer) call() (wait time.Duration, more bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.line.step()
	wait = callCost
	if slices.ContainsFunc(s.line.running, func(r *vllmRequest) bool { return r.stream && r.left() == 1 }) {
		wait += s.options.Pause
	}
	s.working = len(s.line.running)+len(s.line.waiting) > 0
	return wait, s.working
}
