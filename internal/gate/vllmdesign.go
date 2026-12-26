package gate

// What the script of vLLM's run (scripts/vllm-table.sh, V3) pins, in one place,
// so that the two can be held against each other. The wheels and the model are
// those of docs/milestones/5-interfaces.md and of the trial's record in
// docs/evidence/milestone-5-vllm.txt.

import (
	"slices"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

const (
	// vllmModelFolder is the name of the folder the command serves: that of the
	// model's commit, as in reference/tokens.json.
	vllmModelFolder = "93efa2f097d58c2a74874c7e644dbc9b0cee75a2"
	// vllmProgram is the name the command starts, without its folder.
	vllmProgram = "python"
	// vllmBuild is what the server's log says it is, and the version of its wheel.
	vllmBuild  = "vLLM v0.36.0"
	vllmSystem = "linux amd64"

	// Both count blocks of 32 tokens. 128 hold as many as llama.cpp gets. 29 were
	// chosen by push-outs and tokens lost alone, before any answer was compared.
	vllmMemory    = 128
	vllmLowMemory = 29
)

var vllmCuts = []int{32, 64, 96}

// vllmPinned are the files that must be listed, once each.
var vllmPinned = []record.File{
	{Name: "vllm-0.36.0+cpu-cp311-abi3-manylinux_2_39_x86_64.whl",
		SHA256: "e1e801079127b367afb9404728bc55ad78134ad55d0e1b0c463f64e72e08f083"},
	{Name: "triton-3.8.0+cpu-cp312-abi3-manylinux_2_27_x86_64.manylinux_2_28_x86_64.whl",
		SHA256: "693f657501e6d791e889d5fd880d3b84a9bf4d8f3087dbb685534bb8533361fa"},
	{Name: "torch-2.14.0+cpu-cp312-cp312-manylinux_2_28_x86_64.whl",
		SHA256: "a09987c95ec4cffdb6df798d3d641558110a334cfccce22f2f046d83142bc260"},
	{Name: "model.safetensors", SHA256: engineModelSHA256},
}

// vllmTable is one of the two tables: its name, what the command asks for, and
// what the server's log must say it took.
type vllmTable struct{ name, dtype, took string }

var vllmTables = []vllmTable{
	{name: "float32", dtype: "float32", took: "torch.float32"},
	{name: "auto", dtype: "auto", took: "torch.bfloat16"},
}

func vllmTableNamed(name string) vllmTable {
	return vllmTables[slices.IndexFunc(vllmTables, func(t vllmTable) bool { return t.name == name })]
}

// command is that of the design, as a results file has it.
func (t vllmTable) command() []string {
	return strings.Fields(vllmProgram + " -m vllm.entrypoints.cli.main serve " + vllmModelFolder +
		" --host 127.0.0.1 --port {port} --served-model-name m --dtype " + t.dtype + " --seed 0" +
		" --no-enable-prefix-caching --enable-logging-iteration-details --max-num-batched-tokens 2048" +
		" --no-async-scheduling --block-size 32 --max-model-len 256 --num-gpu-blocks-override {memory}")
}

// info is every word the tool takes from the server's log, as the command's
// flags make the server say them.
func (t vllmTable) info() string {
	return "dtype=" + t.took + " max_seq_len=256 seed=0 enable_prefix_caching=False speculative_config=None" +
		" max_num_batched_tokens=2048 async_scheduling=False"
}

// vllmNames are the files of the folder.
func vllmNames() []string {
	var all []string
	for _, t := range vllmTables {
		all = append(all, t.name+".json", t.name+".txt")
	}
	return all
}
