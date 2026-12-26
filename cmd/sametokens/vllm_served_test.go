package main

// The test binary as the fake of vLLM, started with the command of the design.
// Two things that could depend on who is faster are taken out here:
//
//   - A stream is what gets killed. Its last token is held until the reader is
//     gone, so it cannot have ended when the kill arrives.
//   - Requests sent together are held until all of them are there, so that the
//     first step of the fake has all of them, however late one of them is.

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
)

// asVLLM is the variable of the environment that makes the test binary serve.
const asVLLM = "SAMETOKENS_TEST_VLLM"

// vllmScript writes vllm.sh: it notes its process, runs first, and serves.
func (b bench) vllmScript(first string) {
	b.t.Helper()
	b.write("vllm.sh", fmt.Sprintf("#!/bin/sh\ncd '%s'\necho $$ >>pids\n%s\n%s=1 exec '%s' \"$@\"\n",
		b.folder, first, asVLLM, os.Args[0]))
}

// batches holds requests back until as many are there as were sent together.
// The first skip requests were sent one at a time.
type batches struct {
	skip, size int

	mu      sync.Mutex
	arrived int
	open    chan struct{}
}

func (b *batches) wait(gone <-chan struct{}) {
	b.mu.Lock()
	b.arrived++
	n := b.arrived - b.skip
	if b.size == 0 || n <= 0 {
		b.mu.Unlock()
		return
	}
	if n%b.size == 1 {
		b.open = make(chan struct{})
	}
	open := b.open
	if n%b.size == 0 {
		close(open)
	}
	b.mu.Unlock()
	select {
	case <-open:
	case <-gone:
	}
}

// batchesOf says what the server that is this start of a run is sent. The tool's
// second server answers alone again and then twice together, its third answers
// together with little memory. No other server is sent more than one at a time.
func batchesOf(start int64, questions int) *batches {
	switch start {
	case 2:
		return &batches{skip: questions, size: questions}
	case 3:
		return &batches{size: questions}
	}
	return &batches{}
}

func serveVLLM(args []string) error {
	o := fake.VLLMOptions{Log: os.Stderr}
	flags := flag.NewFlagSet(asVLLM, flag.ContinueOnError)
	flags.StringVar(&o.State, "state", "", "")
	flags.StringVar(&o.Lie, "lie", "", "")
	flags.StringVar(&o.Dtype, "dtype", "auto", "")
	flags.IntVar(&o.Seed, "seed", 0, "")
	flags.BoolVar(&o.NoPrefixCache, "no-enable-prefix-caching", false, "")
	flags.BoolVar(&o.LogSteps, "enable-logging-iteration-details", false, "")
	flags.IntVar(&o.MaxBatched, "max-num-batched-tokens", 0, "")
	flags.BoolVar(&o.NoAsync, "no-async-scheduling", false, "")
	flags.IntVar(&o.MaxModelLen, "max-model-len", 0, "")
	flags.IntVar(&o.Blocks, "num-gpu-blocks-override", 0, "")
	flags.IntVar(&o.Port, "port", 0, "")
	for _, unused := range []string{"host", "served-model-name", "block-size"} {
		flags.String(unused, "", "")
	}
	questions := flags.Int("questions", 0, "how many are sent together")
	late := flags.Duration("late", 0, "every second request arrives so much later")
	if err := flags.Parse(args); err != nil {
		return err
	}
	handler, err := fake.NewVLLM(o)
	if err != nil {
		return err
	}
	starts, err := startNumber(o.State)
	if err != nil {
		return err
	}
	together := batchesOf(starts, *questions)
	var count sync.Mutex
	requests := 0
	held := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			handler.ServeHTTP(w, r)
			return
		}
		count.Lock()
		requests++
		second := requests%2 == 0
		count.Unlock()
		if second {
			time.Sleep(*late) // the lateness is the point, nothing to observe
		}
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		var q struct {
			Length int  `json:"max_tokens"`
			Stream bool `json:"stream"`
		}
		if err := json.Unmarshal(body, &q); err == nil && q.Stream {
			w = &allButLastEvent{ResponseWriter: w, left: q.Length, gone: r.Context().Done()}
		}
		together.wait(r.Context().Done())
		handler.ServeHTTP(w, r)
	})
	return http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", o.Port), held)
}

// allButLastEvent sends every event with a token but the last one, and then
// waits for the reader to go.
type allButLastEvent struct {
	http.ResponseWriter
	left int
	gone <-chan struct{}
}

func (w *allButLastEvent) Write(event []byte) (int, error) {
	if w.left -= bytes.Count(event, []byte(`"token_ids"`)); w.left <= 0 {
		<-w.gone
		return 0, errors.New("the reader is gone, the last token was never sent")
	}
	return w.ResponseWriter.Write(event)
}

func (w *allButLastEvent) Unwrap() http.ResponseWriter { return w.ResponseWriter }
