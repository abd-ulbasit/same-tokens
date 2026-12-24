package sums

import (
	"fmt"
	"runtime"
	"runtime/metrics"
	"testing"
)

// started is how many goroutines this process has ever started. A goroutine that
// has already ended is still counted, so the number does not depend on time.
func started(t *testing.T) uint64 {
	s := []metrics.Sample{{Name: "/sched/goroutines-created:goroutines"}}
	metrics.Read(s)
	if s[0].Value.Kind() != metrics.KindUint64 {
		t.Fatalf("no metric %s", s[0].Name)
	}
	return s[0].Value.Uint64()
}

// The bits are the same if Multiply does all the work in its caller, so no other
// test notices when the other threads are never started. This one counts them.
// It does not show how the work was shared among them.
//
// Neither this test nor any other of the package may call t.Parallel: the count is
// of the whole process.
func TestMultiplyStartsThreads(t *testing.T) {
	// The garbage collector starts goroutines of its own when it first runs. After
	// one full run they all exist and cannot be counted below.
	runtime.GC()
	weights, in, out := ones(64*8), [][]float32{ones(8)}, [][]float32{ones(64)}
	for _, threads := range []int{1, 4, 8} {
		t.Run(fmt.Sprint(threads), func(t *testing.T) {
			before := started(t)
			Multiply(weights, in, out, threads)
			// The caller is one of the threads.
			if got, want := started(t)-before, uint64(threads-1); got != want {
				t.Fatalf("Multiply with %d threads started %d goroutines, want %d", threads, got, want)
			}
		})
	}
}
