package judge

// An honest record of vLLM, made from the one of llama.cpp: the same questions,
// answers and counters, with a log that fits them and the settings the judge
// asks for. Every number of a run starts above 0.

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

const vllmInfo = "dtype=torch.float32 max_seq_len=256 seed=0 enable_prefix_caching=False " +
	"speculative_config=None max_num_batched_tokens=2048 async_scheduling=False"

var vllmUnsaid = []string{"CachedEach", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"}

// vllmCounters takes away what vLLM does not say and adds the log. A read gives
// one token, every later step of a request one more: written = reads + next.
func vllmCounters(before, after *record.Counters, answers int) {
	before.Cached, before.Lost, after.Cached, after.Lost = 0, 0, 0, 0
	sums := record.Steps{Lines: before.Calls, Reads: 1000, Context: 1000, Next: 1000}
	pushed := after.Pushed - before.Pushed
	reads := int64(answers) + pushed
	grown := record.Steps{Lines: after.Calls, Reads: sums.Reads + reads,
		Context: sums.Context + after.Read - before.Read,
		Next:    sums.Next + after.Written - before.Written - reads}
	before.Steps, after.Steps = &sums, &grown
}

// lost adds the tokens of push-outs to the log of a run: context tokens that were
// calculated again, and one for each request that was read again.
func lost(run *record.Run, tokens int64) {
	run.After.Steps.Context += tokens + run.After.Pushed - run.Before.Pushed
}

func vllmHonest() record.Record {
	r := honest()
	r.Speaks, r.Unsaid, r.Features = "vllm", slices.Clone(vllmUnsaid), "avx2 avx512f"
	for i := range r.Servers {
		s := &r.Servers[i]
		s.Build, s.Info, s.Backend = "vLLM v0.36.0", vllmInfo, ""
		s.Limit, s.LargestStep, s.SharedMemory, s.Streams = 0, 0, false, 0
	}
	for i := range r.Runs {
		run := &r.Runs[i]
		vllmCounters(&run.Before, &run.After, len(run.Answers))
	}
	lost(&r.Runs[iLow], 30) // 15 in each of 2 push-outs, the longest question has 9
	for i := range r.Kills {
		k := &r.Kills[i]
		vllmCounters(&k.Before, &k.After, 1)
		n := int64(len(k.Received))
		k.First = &record.FirstHalf{After: record.Steps{Lines: n, Reads: 1,
			Context: int64(len(question(k.Question))), Next: n - 1}}
	}
	return r
}
