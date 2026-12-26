package fake

import (
	"context"
	"io"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/vllm"
)

// Requests that start much further apart than the fake waits for the next one
// are still all read in the first step.
func TestVLLMHeldReadsABatchInOneStep(t *testing.T) {
	t.Parallel()
	log := &sharedLog{}
	o := honestOptions(t, "none", vllmMemory)
	o.Log = log
	handler, err := NewVLLMHeld(o, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	ask := func() {
		if _, err := (vllm.Client{Port: port}).Ask(ctx, []int{1, 2, 3}, 4); err != nil {
			t.Error(err)
		}
	}
	ask() // alone: not held
	for range 2 {
		var wait sync.WaitGroup
		for range 3 {
			wait.Go(ask)
			time.Sleep(2 * vllmGather) // the lateness is the point
		}
		wait.Wait()
	}
	text, err := io.ReadAll(log.read())
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(text), " 3 context requests, "); got != 2 {
		t.Errorf("%d steps read all 3, want one for each batch:\n%s", got, text)
	}
}

// A batch with a request missing does not wait for the tool to give up.
func TestVLLMHeldEndsWhenABatchStaysShort(t *testing.T) {
	t.Parallel()
	log := &sharedLog{}
	o := honestOptions(t, "none", vllmMemory)
	o.Log = log
	s, err := newVLLMServer(o)
	if err != nil {
		t.Fatal(err)
	}
	s.hold()
	if _, err := s.join(vllmQuestion{Prompt: []int{1, 2, 3}, MaxTokens: 4}); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go s.stepWhen(2, 10*time.Millisecond, func() { close(ended) })
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("still waiting for the second request")
	}
	text, err := io.ReadAll(log.read())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "\nfakeserver: 1 of 2 requests arrived after 10ms\n") {
		t.Errorf("the log does not say how many arrived:\n%s", text)
	}
}

func TestVLLMHeldRefusesAsNewVLLM(t *testing.T) {
	t.Parallel()
	if _, err := NewVLLMHeld(VLLMOptions{Lie: "nothing"}, 0, 2); err == nil {
		t.Error("a lie that is not there")
	}
}
