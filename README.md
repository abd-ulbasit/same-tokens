# Same tokens

Ask a language model the same question twice with randomness turned off. On a shared server, do you get the same
answer? This project asks when a model server's answer changes although the question did not, and builds a small engine
made so that it does not. The plan is in [docs/PRD.md](docs/PRD.md).

**Status: milestone 2 of 5.** The [tool](#what-the-tool-found) that measures a server works. The [engine](#the-engine) answers one
question at a time. It does not combine requests yet, and nobody can ask it over a network yet.

## What the tool found

`sametokens` starts a model server, asks it 48 questions in five situations, and counts the answers that change, token by
token. This is [llama.cpp](https://github.com/ggml-org/llama.cpp) b13647 at temperature 0 with an 8-bit file of a small
model, on an Apple M1 Pro. The numbers come from [these](results/mac/q8_0-normal.txt) [two](results/mac/q8_0-one.txt) tables:

| Situation | Changed answers, up to 512 tokens calculated at once | One token at a time |
|---|---|---|
| Asked again, nobody else asking | 0 of 48 | 0 of 48 |
| Asked together with seven others, twice | **21 and 20 of 48** | 0 and 0 of 48 |
| Together, with too little memory for all | **20 of 48** | 0 of 48 |
| Cut off after 32, 64 or 96 tokens, the rest asked as a new request | **8, 8 and 3 of 48** | 0, 0 and 0 of 48 |
| The server killed after 32, 64 or 96 tokens, the rest asked of a new server | **8, 8 and 3 of 48** | 0, 0 and 0 of 48 |

- **The kill is not to blame.** The same answers change when nothing is killed. Read one token at a time, the same new
  requests changed nothing. So what matters here is reading the first part again in one go.
- **Safety has a price.** One token at a time changed nothing, but with eight people asking the normal setting was 3.79 times
  as fast (3.61 to 4.28, on a Mac that was [not idle](results/README.md)).
- With a 16-bit file nothing changed in these tables. In [early runs](docs/evidence/README.md) with other questions, 1 of 48
  sometimes did. "0 of 48" does not mean "never".

Another processor and a larger model have tables of their own in [results/](results/README.md). All of this is about these
situations, these models and these types of processor.

The tool refuses a row when the server's own counters do not show that the situation really happened: a server that
says it works on eight requests but takes them one by one gets no result for "together". It is tested against a
[fake server that lies](#see-it-catch-a-lie). What it cannot see is
[written down](docs/milestones/1.md#how-this-could-pass-while-being-wrong) too.

## The engine

A program in plain Go that reads the file of a small model, [SmolLM2-135M](https://huggingface.co/HuggingFaceTB/SmolLM2-135M),
and answers with it: token numbers in, token numbers out. It takes this file, known by its sha256, or the tiny made-up one of the tests, and no other. No library does the sums. It runs on the processor alone, in 32-bit.

- **The right answer.** For 16 questions of 64 tokens each it gives the tokens that a
  [well-known library](https://github.com/huggingface/transformers) gives. For question 16 the numbers inside the model are nearly
  the same too, layer by layer.
- **The same bits, asked in two ways.** Every token comes with a short fingerprint of the 49,152 scores it was chosen from. With a
  question read up to 16 tokens at a time on one thread, or up to 7 on four threads, all 1,024 fingerprints are the same.
  A question is read in blocks of 16 tokens, so no step holds more of one. `-piece` is the most rows one step may have, 0
  for no limit of its own, and `largest_step` in a run file is the most rows that one step had.
- **Fast enough to go on with.** On one thread the slowest of the 16 answers came at 12.31 to 16.41 tokens a second in
  [six runs](docs/evidence/milestone-2-speed.txt), on an M1 Pro that was not idle. Our limit was 10.

The first two also hold on
[a GitHub machine](https://github.com/abd-ulbasit/same-tokens/actions/runs/51614133279/job/159533473334) with an Intel processor.
What is not shown yet: that the real model gives the same bits on both, or that a request keeps its bits next to other requests. A
tiny made-up model passes both in the tests. [How it is built](docs/milestones/2.md), and how
[this could pass while being wrong](docs/milestones/2.md#how-this-could-pass-while-being-wrong).

You need an Apple silicon Mac or x86-64 Linux, with `make`, `git`, [Go](https://go.dev/dl/) 1.26 and
[uv](https://docs.astral.sh/uv/). On Linux also a C compiler, for Go's race detector. Run these from this folder, in this order:

```bash
make check         # lint and tests, also with a tiny model that is in this repository: 26 minutes on a busy M1 Pro
make reference     # downloads the model and the library: 2 GB. Answers the 16 questions with the library: 5 minutes
make engine        # our engine answers them in two ways, and a judge compares: about two minutes
make engine-speed  # only on an M1 Pro: three more speed runs, then the judge. Run nothing else meanwhile
```

A command that finds something wrong ends with an error of `make`. Without one it passed.

`make engine` needs 4 processors. `ok      verdict runs` means that all 1,024 tokens are those of the library and all 1,024
fingerprints are the same both ways. What went in and what came out is then in `.cache/engine/`: `ask.json` holds the questions,
`whole.json` and `pieces.json` the two runs. The engine takes token numbers only, and only in exactly this form.

`make engine-speed` empties that folder first. It adds its runs to the ones in
[docs/evidence/engine-speed/](docs/evidence/engine-speed/), never replaces one, and judges the newest three:

- `fast enough`: every answer in them came at 10 tokens a second or more.
- `too slow: stop`: an answer was slower although the machine was quiet, with a load under 4 when the run began. One such run decides
  for good, also an old one.
- `too busy to say`: an answer was slower, but the machine was busy. Make three more.

If you stop it, the start stays in the list beside the folder: the next call ends with an error that says so, and one more call makes
the three that count. It asks you to commit the runs: that is for us. To take your own away again:
`git checkout docs/evidence && git clean -f docs/evidence/engine-speed`.

## Measure a server yourself

You need the same as for the engine, and `curl`. Run these from this folder, in this order:

```bash
make check     # lint and tests, no model
make models    # llama.cpp and the small model in two formats, into .cache/: about 2 GB with Python
make tables    # the four tables, about 25 minutes on the M1 Pro
make speed     # the price of one token at a time, 6 minutes there: run nothing else meanwhile
make gate      # are the results complete, and the ones milestone 1 asks for?
```

Your numbers replace those in `results/mac` or `results/runner`. `git diff 'results/*.txt'` shows what changed, and
`git checkout results` brings ours back. `make tables` takes the speed out of a table until `make speed` has run.

Who is calculated together with whom depends on timing. So expect the counts of "together" and "too little memory" to move a
little, and the speed too. Which answers change moves more: when we
[measured a second time](docs/evidence/milestone-1-fresh-clone.txt) on the same Mac, 10 and 15 of the 48 answers asked
together, and 22 of those with too little memory, had other tokens than before. Every answer of the other rows was the same. A row that says `REFUSED` has its reason below it, and the command ends with an error. Leave the
lid of a laptop open. `make larger` makes the table of the larger model: a download of 3.4 GB, and half an hour in all
on GitHub's machine.

For another llama.cpp server, the command itself (`.cache/bin/sametokens`, built by `make tables`) takes the server's
command after `--`:

```bash
.cache/bin/sametokens run -o mine.json -limit 512 -memory 4096 -low-memory 768 -- \
  llama-server -lv 4 -m model.gguf -np 8 -kvu --metrics --port '{port}' -c '{memory}' -ub '{limit}'
```

It fills in the words in braces. `-limit` is the most tokens calculated at once. `-memory` and `-low-memory` are in tokens;
the low one must be too small for eight answers. llama.cpp must be from 2026-12-18 or later: older ones lack a counter,
and rows are refused. This uses the graphics chip if there is one; add `--device none -ngl 0` for the processor alone.
The questions are token numbers of SmolLM2. For another model, give a file in the form of `questions/48.json` with
`-questions`.

## See it catch a lie

This needs Go and nothing else, and takes about two minutes. The fake server gives one wrong token when several requests
are served together:

```bash
mkdir -p .cache/bin .cache/fake
go build -o .cache/bin/ ./cmd/sametokens ./cmd/fakeserver
.cache/bin/sametokens run -o .cache/wrong.json -limit 512 -memory 4096 -low-memory 768 -- \
  .cache/bin/fakeserver -lie wrong-middle -state .cache/fake -np 8 --port '{port}' -c '{memory}' -ub '{limit}'
```

The table must show 1 changed answer, at position 64, in both rows "together" and in "too little memory". With
`-lie never-combines` and another name after `-o`, those three rows must be `REFUSED`, and the command ends with an error:
that server takes the requests one by one. `.cache/bin/fakeserver -list` names all lies.

## Everything else

```bash
make help              # list the targets
make mutants           # change the judging code one place at a time; a test must fail each time
make reference         # check questions/48.json, answer 16 questions again, compare tokens and layer values
make reference-write   # on purpose only: replace reference/tokens.json, values.json, sampled.json and tiny/ (not the weights)
make specs             # check the two models in specs/
```

To write only the two files of the tiny model in `reference/tiny/`, run `uv run --project reference --locked python
reference/reference.py write tiny`; `write values` writes only `reference/values.json`.

`make reference` uses one pinned version of the model, in 32-bit, temperature 0, one question at a time. A match means: the same
tokens for these questions, for this model, on this type of processor.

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
  [rashomon-llm](https://github.com/Egzakta-AILab/rashomon-llm),
  [llamacpp-batch-invariance](https://github.com/addiplus/llamacpp-batch-invariance),
  [LockStep](https://github.com/u7k4rs6/LockStep),
  [determinism-experiments](https://github.com/lokalniai/determinism-experiments)
- Too little memory: [llama.cpp](https://github.com/ggml-org/llama.cpp/pull/33562) pushes requests out and counts it, and our
  low-memory row uses that; [vLLM's own test](https://github.com/vllm-project/vllm/blob/main/tests/v1/e2e/general/test_async_scheduling.py)
- Finishing a killed answer: [undead](https://github.com/Pessimist228/undead),
  [NVIDIA Dynamo](https://github.com/ai-dynamo/dynamo/blob/main/docs/fern/pages/kubernetes/fault-tolerance/request-migration.md),
  an [open pull request for it](https://github.com/ai-dynamo/dynamo/pull/19831) that compares every token after a kill,
  [LiteLLM](https://github.com/BerriAI/litellm/pull/41127), [Mesh-LLM](https://github.com/Mesh-LLM/mesh-llm/pull/3395)
- Small CPU engines that combine requests: [LLM-INFERENCE-ENGINE](https://github.com/siddhaantxsingh/LLM-INFERENCE-ENGINE),
  [invariant](https://github.com/esh-07/invariant),
  [distributed-llm-inference](https://github.com/zshabb/distributed-llm-inference),
  [inference-engine](https://github.com/SHREYANSHSINGH14/inference-engine). On GPUs, also small:
  [kiteserve](https://github.com/siddhantmedar/kiteserve)
- A model of the memory blocks, checked against real code:
  [dgx-station-autoresearch](https://github.com/tobi/dgx-station-autoresearch)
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
