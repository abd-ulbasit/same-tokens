# Same tokens

Ask a language model the same question twice with randomness turned off. On a shared server, do you get the same
answer? This project asks when a model server's answer changes although the question did not, and aims to build a
small engine whose answer never does. The plan is in [docs/PRD.md](docs/PRD.md).

**Status: being planned, nothing to use yet.** There is no tool and no engine.

## What works today

A test bed, run from this folder. It needs `make`, `git` and [uv](https://docs.astral.sh/uv/).
`make check` and `make reference` run on an Apple silicon Mac or x86-64 Linux only. The lock file makes uv refuse
other platforms.

```bash
make help              # list the targets
make check             # lint, text and file checks; no model download
make reference         # answer 16 questions again, compare with reference/tokens.json
make reference-write   # on purpose only: replace reference/tokens.json
make specs             # check the model in specs/
```

`make reference` uses one pinned version of
[SmolLM2-135M](https://huggingface.co/HuggingFaceTB/SmolLM2-135M), in 32-bit, temperature 0, one question at a
time. The first run downloads Python, libraries and the model into `.cache/` (about 2 GB on a Mac). The first
`make check` downloads Python and two lint tools there.
A match means: the same tokens for these questions, for this model, on this type of processor.

`make specs` needs Java 17 and Node 20 or newer. See [specs/README.md](specs/README.md). On a Mac with Homebrew
Java, first run `export PATH=/opt/homebrew/opt/openjdk/bin:$PATH`.

Two known gaps in the model check:

- `specs/check.sh NAME` can say "the promise holds" when the check did not run, after a misspelled name or a type
  error. If an `error` line is printed above it, do not trust it. `make specs` does not have this problem.
- The first run downloads the Apalache checker from GitHub and runs it without checking its sha256.

## Earlier work

This is a busy area, and most of the pieces already exist.

- Why answers change: [Thinking Machines](https://thinkingmachines.ai/blog/defeating-nondeterminism-in-llm-inference/),
  [llama.cpp measured](https://huggingface.co/blog/wwoosshh/temperature-0-different-answers),
  [prompt cache effects](https://arxiv.org/abs/2609.04748)
- Test tools: [flipbisect](https://github.com/gfxroy/flipbisect), [flipcheck](https://github.com/companys1234/flipcheck),
  [llm-determinism-harness](https://github.com/pmerrison/llm-determinism-harness)
- Finishing a killed answer: [undead](https://github.com/Pessimist228/undead),
  [NVIDIA Dynamo](https://github.com/ai-dynamo/dynamo/blob/main/docs/fern/pages/kubernetes/fault-tolerance/request-migration.md),
  [LiteLLM](https://github.com/BerriAI/litellm/pull/41127), [Mesh-LLM](https://github.com/Mesh-LLM/mesh-llm/pull/3395)
- Engines and settings that keep every bit: [defer](https://github.com/convo-lang/defer),
  [GeulPU](https://github.com/wwoosshh/GeulPUv2),
  [vLLM](https://docs.vllm.ai/en/latest/features/batch_invariance.html), [CoRun](https://arxiv.org/abs/2608.14376),
  [Vosti](https://arxiv.org/abs/2609.38981)

## Who writes this

All code in this repository is written by Claude, an AI model. The owner decides what is built, reviews it, and
keeps a notebook of predictions and explanations.

## Licence

[Apache-2.0](LICENSE).
