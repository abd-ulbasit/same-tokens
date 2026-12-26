package gate

// Honest tables of vLLM, built in code: the record of llama.cpp of the other
// tests, with what vLLM does not say taken away, a log that fits its counters,
// and the settings, files and command of the design.

import (
	"slices"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The design's own values again, not taken from the gate.
const (
	vllmSnapshot = "93efa2f097d58c2a74874c7e644dbc9b0cee75a2"
	vllmWheel    = "vllm-0.36.0+cpu-cp311-abi3-manylinux_2_39_x86_64.whl"
)

func vllmWords(dtype string) []string {
	return strings.Fields("python -m vllm.entrypoints.cli.main serve " + vllmSnapshot +
		" --host 127.0.0.1 --port {port} --served-model-name m --dtype " + dtype + " --seed 0" +
		" --no-enable-prefix-caching --enable-logging-iteration-details --max-num-batched-tokens 2048" +
		" --no-async-scheduling --block-size 32 --max-model-len 256 --num-gpu-blocks-override {memory}")
}

func vllmFilesListed() []record.File {
	return []record.File{
		{Name: "model.safetensors", SHA256: "80521b40281d6ce74e35c9282c22539e75aa0ac8578892b2a59955ef78d55da1"},
		{Name: "python", SHA256: strings.Repeat("c", 64)},
		{Name: "torch-2.14.0+cpu-cp312-cp312-manylinux_2_28_x86_64.whl",
			SHA256: "a09987c95ec4cffdb6df798d3d641558110a334cfccce22f2f046d83142bc260"},
		{Name: "triton-3.8.0+cpu-cp312-abi3-manylinux_2_27_x86_64.manylinux_2_28_x86_64.whl",
			SHA256: "693f657501e6d791e889d5fd880d3b84a9bf4d8f3087dbb685534bb8533361fa"},
		{Name: vllmWheel, SHA256: "e1e801079127b367afb9404728bc55ad78134ad55d0e1b0c463f64e72e08f083"},
	}
}

func vllmTableNamed(name string) vllmTable {
	return vllmTables[slices.IndexFunc(vllmTables, func(t vllmTable) bool { return t.name == name })]
}

// logged adds to the two readings of a run a log that fits them: a read gives one
// token, and every later step of a request one more.
func logged(before, after *record.Counters, reads int64) {
	sums := record.Steps{Lines: before.Calls, Reads: 1000, Context: 1000, Next: 1000}
	grown := record.Steps{Lines: after.Calls, Reads: sums.Reads + reads, Context: sums.Context + after.Read - before.Read,
		Next: sums.Next + after.Written - before.Written - reads}
	before.Steps, after.Steps = &sums, &grown
}

// honestVLLM is one table. In float32 one answer differs when together, in auto
// none: the gate asks for neither.
func honestVLLM(name string) *result {
	format, dtype, said := "q8_0", "float32", "torch.float32"
	if name == "auto" {
		format, dtype, said = "f16", "auto", "torch.bfloat16"
	}
	r := honestRecord("mac", format, 512, []int{32, 64, 96})
	r.Head = record.Head{Format: 1, System: "linux amd64", Processor: "processor of " + name, Command: vllmWords(dtype),
		Files: vllmFilesListed(), QuestionsSHA256: designSum, Questions: 48, Length: 128, Servers: r.Servers,
		Speaks: "vllm", Features: "avx2 avx512f",
		Unsaid: []string{"CachedEach", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"}}
	info := "dtype=" + said + " max_seq_len=256 seed=0 enable_prefix_caching=False speculative_config=None" +
		" max_num_batched_tokens=2048 async_scheduling=False"
	for i := range r.Servers {
		r.Servers[i] = record.Server{Start: r.Servers[i].Start, Memory: 128, Build: "vLLM v0.36.0", Info: info}
	}
	vllmRuns(r)
	return &result{stem: stem{name: name, kind: normal}, path: "vllm/" + name + ".json", head: r.Head, record: *r}
}

func vllmRuns(r *record.Record) {
	for i := range r.Runs {
		run := &r.Runs[i]
		run.Before.Lost, run.After.Lost = 0, 0
		pushed := run.After.Pushed - run.Before.Pushed
		logged(&run.Before, &run.After, int64(len(run.Answers))+pushed)
		if run.Situation == record.LowMemory {
			at := slices.IndexFunc(r.Servers, func(s record.Server) bool { return s.Start == run.Before.Start })
			r.Servers[at].Memory = 29
			// 100 tokens lost in each push-out, and the longest question has 74.
			run.After.Steps.Context += 101 * pushed
		}
	}
	for i := range r.Kills {
		k := &r.Kills[i]
		logged(&k.Before, &k.After, 1)
		arrived := int64(len(k.Received))
		k.First = &record.FirstHalf{After: record.Steps{Lines: arrived, Reads: 1,
			Context: int64(len(sent(k.Question))), Next: arrived - 1}}
	}
}
