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

func TestVLLMHeldRefusesAsNewVLLM(t *testing.T) {
	t.Parallel()
	if _, err := NewVLLMHeld(VLLMOptions{Lie: "nothing"}, 0, 2); err == nil {
		t.Error("a lie that is not there")
	}
}
