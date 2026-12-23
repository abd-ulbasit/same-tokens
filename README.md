# Same tokens

Ask a language model the same question twice with randomness turned off. On a shared server, do you get the same
answer? This project asks when a model server's answer changes although the question did not, and aims to build a
small engine whose answer never does. The plan is in [docs/PRD.md](docs/PRD.md).

**Status: being built, nothing to use yet.** There is no tool and no engine.

## What works today

A test bed, run from this folder. It needs `make`, `git`, [Go](https://go.dev/dl/) 1.26 and [uv](https://docs.astral.sh/uv/).
`make check` and `make reference` run on an Apple silicon Mac or x86-64 Linux only. The lock file makes uv refuse
other platforms.

```bash
make help              # list the targets
make check             # lint, text and file checks; no model download
make mutants           # change the judging code one place at a time; a test must fail each time
make reference         # check questions/48.json, answer 16 questions again, compare with reference/tokens.json
make reference-write   # on purpose only: replace reference/tokens.json
make specs             # check the model in specs/
```

`make reference` uses one pinned version of
[SmolLM2-135M](https://huggingface.co/HuggingFaceTB/SmolLM2-135M), in 32-bit, temperature 0, one question at a
time. The first run downloads Python, libraries and the model into `.cache/` (about 2 GB on a Mac). The first
`make check` downloads Python and two lint tools there.
A match means: the same tokens for these questions, for this model, on this type of processor.

`make specs` needs Java 21 and Node 20, or newer. See [specs/README.md](specs/README.md). On a Mac with Homebrew
Java, first run `export PATH=/opt/homebrew/opt/openjdk/bin:$PATH`. The first run also downloads the model checker
into `~/.quint`, checked by sha256.

## Earlier work

This is a busy area, and most of the pieces already exist.

- Why answers change: [Thinking Machines](https://thinkingmachines.ai/blog/defeating-nondeterminism-in-llm-inference/),
  [llama.cpp measured](https://huggingface.co/blog/wwoosshh/temperature-0-different-answers),
  [prompt cache effects](https://arxiv.org/abs/2609.04748),
  [llama.cpp on Vulkan](https://github.com/ancroo/experiment-llm-determinism),
  [micro batch sizes on CUDA](https://github.com/ycai06/llama-batch-invariance)
- Test tools: [flipbisect](https://github.com/gfxroy/flipbisect), [flipcheck](https://github.com/companys1234/flipcheck),
  [llm-determinism-harness](https://github.com/pmerrison/llm-determinism-harness),
  [rashomon-llm](https://github.com/Egzakta-AILab/rashomon-llm)
- Finishing a killed answer: [undead](https://github.com/Pessimist228/undead),
  [NVIDIA Dynamo](https://github.com/ai-dynamo/dynamo/blob/main/docs/fern/pages/kubernetes/fault-tolerance/request-migration.md),
  [LiteLLM](https://github.com/BerriAI/litellm/pull/41127), [Mesh-LLM](https://github.com/Mesh-LLM/mesh-llm/pull/3395)
- Engines and settings that keep every bit: [defer](https://github.com/convo-lang/defer),
  [GeulPU](https://github.com/wwoosshh/GeulPUv2),
  [vLLM](https://docs.vllm.ai/en/latest/features/batch_invariance.html), [CoRun](https://arxiv.org/abs/2608.14376),
  [Vosti](https://arxiv.org/abs/2609.38981), [SamePath](https://arxiv.org/abs/2612.11575),
  [a llama.cpp draft](https://github.com/ggml-org/llama.cpp/pull/32081)

## Who writes this

All code in this repository is written and reviewed by Claude, an AI model. The owner decides what is built and
keeps a notebook of predictions and explanations.

## Licence

[Apache-2.0](LICENSE).
