package main

// -speaks vllm: the flags of the command that sametokens asks of vLLM, spelled
// as vLLM spells them, so that the tool can start this server with that command.
// Go's flags take one dash or two.

import (
	"flag"
	"fmt"
	"io"
	"net/http"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
)

type vllmFlags struct {
	options     fake.VLLMOptions
	host, model string
	blockSize   int
}

// vllmOnly are the flags that go only with -speaks vllm.
var vllmOnly = []string{"host", "served-model-name", "dtype", "seed", "no-enable-prefix-caching",
	"enable-logging-iteration-details", "max-num-batched-tokens", "no-async-scheduling", "block-size",
	"max-model-len", "num-gpu-blocks-override"}

func (v *vllmFlags) register(flags *flag.FlagSet) {
	o := &v.options
	flags.StringVar(&v.host, "host", "127.0.0.1", "vllm: it listens here and nowhere else")
	flags.StringVar(&v.model, "served-model-name", "m", "vllm: the name of the model")
	flags.StringVar(&o.Dtype, "dtype", "auto", "vllm: float32, bfloat16 or auto")
	flags.IntVar(&o.Seed, "seed", 0, "vllm: as the log says it")
	flags.BoolVar(&o.NoPrefixCache, "no-enable-prefix-caching", false, "vllm: as the log says it")
	flags.BoolVar(&o.LogSteps, "enable-logging-iteration-details", false, "vllm: a line for each step")
	flags.IntVar(&o.MaxBatched, "max-num-batched-tokens", 2048, "vllm: as the log says it")
	flags.BoolVar(&o.NoAsync, "no-async-scheduling", false, "vllm: as the log says it")
	flags.IntVar(&v.blockSize, "block-size", 32, "vllm: tokens in a block")
	flags.IntVar(&o.MaxModelLen, "max-model-len", 8192, "vllm: tokens of a question with its answer")
	flags.IntVar(&o.Blocks, "num-gpu-blocks-override", 128, "vllm: blocks of memory, one of them kept back")
}

// server makes the fake, or says which flag it cannot follow.
func (v *vllmFlags) server(lie, state string, port int, logTo io.Writer) (http.Handler, error) {
	if v.host != "127.0.0.1" || v.model != "m" || v.blockSize != 32 {
		return nil, fmt.Errorf("reading the flags: the fake vLLM takes only --host 127.0.0.1, --served-model-name m "+
			"and --block-size 32, not %q, %q and %d", v.host, v.model, v.blockSize)
	}
	o := v.options
	o.Lie, o.State, o.Port, o.Log, o.Pause = lie, state, port, logTo, fake.EnginePause
	return fake.NewVLLM(o)
}
