package fake

// The log of v0.36.0: the arguments that are not the default, the settings the
// engine took, the line that ends the start, and a line for each step. The
// settings have many more words in the real log; those here are in its order.

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// vllmSettings are the words the log says about the server, as it writes them.
type vllmSettings struct {
	dtype, speculative, prefixCache string
	maxLen, seed, maxBatched        int
	maxSeqs                         int    // 0: left out, the default
	async                           string // "": left out
	blocks                          int
	argDtype                        string // "": auto, the default, is left out
}

func vllmSettingsOf(o VLLMOptions) vllmSettings {
	s := vllmSettings{dtype: "torch.float32", speculative: "None", prefixCache: "True",
		maxLen: o.MaxModelLen, seed: o.Seed, maxBatched: o.MaxBatched, blocks: o.Blocks}
	// What vLLM takes for our model when nobody says anything.
	if o.Dtype != "float32" {
		s.dtype = "torch.bfloat16"
	}
	if o.Dtype != "auto" {
		s.argDtype = o.Dtype
	}
	if o.NoPrefixCache {
		s.prefixCache = "False"
	}
	// A CPU turns planning ahead off by itself and says nothing.
	if o.NoAsync {
		s.async = "False"
	}
	return s
}

func stamp() string { return time.Now().Format("01-02 15:04:05") }

func (l *vllmLine) writeStart(port int) error {
	s, pid := l.settings, os.Getpid()
	args := []string{"'model_tag': 'MODEL'", "'host': '127.0.0.1'", fmt.Sprintf("'port': %d", port), "'model': 'MODEL'"}
	if s.argDtype != "" {
		args = append(args, fmt.Sprintf("'dtype': '%s'", s.argDtype))
	}
	args = append(args, fmt.Sprintf("'max_model_len': %d", s.maxLen), "'served_model_name': ['m']",
		fmt.Sprintf("'block_size': %d", vllmBlockSize), fmt.Sprintf("'num_gpu_blocks_override': %d", s.blocks))
	if s.prefixCache == "False" {
		args = append(args, "'enable_prefix_caching': False")
	}
	if l.logSteps {
		args = append(args, "'enable_logging_iteration_details': True")
	}
	args = append(args, fmt.Sprintf("'max_num_batched_tokens': %d", s.maxBatched))
	if s.maxSeqs != 0 {
		args = append(args, fmt.Sprintf("'max_num_seqs': %d", s.maxSeqs))
	}
	if s.async != "" {
		args = append(args, "'async_scheduling': "+s.async)
	}
	_, err := fmt.Fprintf(l.log, "(APIServer pid=%d) INFO %s [startup.py:96] non-default args: {%s}\n"+
		"(EngineCore pid=%d) INFO %s [core.py:162] Initializing a V1 LLM engine (v0.36.0) with config: "+
		"model='MODEL', speculative_config=%s, tokenizer='MODEL', trust_remote_code=False, dtype=%s, "+
		"max_seq_len=%d, download_dir=None, kv_cache_dtype=auto, device_config=cpu, seed=%d, served_model_name=m, "+
		"enable_prefix_caching=%s, enable_chunked_prefill=True, pooler_config=None, "+
		"compilation_config={'mode': <CompilationMode.DYNAMO_TRACE_ONCE: 2>, 'debug_dump_path': None}\n"+
		"INFO:     Application startup complete.\n",
		pid, stamp(), strings.Join(args, ", "), pid+1, stamp(), s.speculative, s.dtype, s.maxLen, s.seed, s.prefixCache)
	return err
}

// vllmStep is what one line of the log says of a step.
type vllmStep struct {
	engine                int // 0 for this server's own
	reads, context        int
	generating, generated int
	usage                 float64 // of the blocks, in percent
	again                 bool    // one of the reads is a second one
}

// writeSteps writes one line each, numbered in the order they are written.
func (l *vllmLine) writeSteps(steps ...vllmStep) {
	for _, s := range steps {
		_, err := fmt.Fprintf(l.log, "(APIServer pid=%d) INFO %s [loggers.py:209] Engine %03d: Iteration(%d): "+
			"%d context requests, %d context tokens, %d generation requests, %d generation tokens, "+
			"CPU KV cache usage: %.1f%%\n",
			os.Getpid(), stamp(), s.engine, l.lines, s.reads, s.context, s.generating, s.generated, s.usage)
		if err != nil {
			// A server that cannot write its log would mislead the next test.
			panic(fmt.Sprintf("fake vLLM: writing the line of a step: %v", err))
		}
		l.lines++
	}
}
