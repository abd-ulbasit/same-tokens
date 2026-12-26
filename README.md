# Same tokens

Ask a language model the same question twice with randomness turned off. On a shared server, do you get the same
answer? This project asks when a model server's answer changes although the question did not, and builds a small engine
made so that it does not. The plan is in [docs/PRD.md](docs/PRD.md).

**Status: milestone 4 of 5.** The [tool](#what-the-tool-found) that measures a server works. The [engine](#the-engine) answers
several questions at once, also over HTTP, and when it is killed, [another one finishes the answer](#a-killed-answer-is-carried-on).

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
- These tables compare tokens only. llama.cpp gives no short mark of all its scores, so a score can have changed where no token did.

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
- **Fast enough to go on with.** On one thread the slowest of the 16 answers came at 12.31 to 16.41 tokens a second in
  [six runs](docs/evidence/milestone-2-speed.txt) of the milestone 2 engine, on an M1 Pro that was not idle. Our limit was 10.

The first two also held for that engine on
[a GitHub machine](https://github.com/abd-ulbasit/same-tokens/actions/runs/51614133279/job/159533473334) with an Intel processor.

### Several at once

Requests stand in one line, in order of arrival. One step, one calculation through the model, can hold rows of several of
them. A row is one token going through the model. The model's memory of the tokens it has read comes in blocks of 16 positions.
Requests with exactly the same beginning share its blocks, once a block is full. When no block is free, the last request
that is running is pushed out. It keeps the tokens of its answer, and its memory is calculated again later
([the design](docs/milestones/3.md)).

`make together` asks 32 questions of 64 tokens each, in four runs. They are the 16 above, and the same 16 behind a common
beginning of 48 tokens.

1. Each question alone, one row a step.
2. Each alone again, up to 7 rows a step, on another number of threads. It must give what run 1 gave.
3. Together: up to 8 at once, 32 blocks, up to 32 rows a step.
4. As run 3, on a fast path that is **wrong on purpose**. It takes four rows through one loop and adds in another order.
   Our [rule 1](docs/PRD.md#how-it-will-work) forbids that: each sum is done in one order, whatever the group size. Run 4
   is there to show that the check can fail.

A judge holds runs 3 and 4 against run 1, token by token and fingerprint by fingerprint. It prints `ok` when nothing differs
and `differ` when something does. **For run 4, `differ` is what we want:** the fast path was caught, and the command has
not failed. It counts a run only if the log of steps shows requests together, blocks shared and a request pushed out.
The last lines say how it ended:

- Passed: `together: passed: the safe path changes no bit, and the fast path is caught`.
- Failed, the script ends with 1: `together: the safe path did not pass`, or a line that starts with
  `together: the fast path was not caught`.
- No verdict, the script ends with 2: the judge refused (`refused, comparing ...`, then `could not be judged`), or something
  could not run, and a line that starts with `together:` says what.

**What was found.** To predict it first, fill in [the notebook](docs/NOTEBOOK.md) before you open this or the
[files](docs/evidence/together/).

<details>
<summary>Show the result</summary>

| Together, against alone | Safe path | Fast path that breaks rule 1 |
|---|---|---|
| Answers with another token | 0 of 32 | 0 of 32 |
| Fingerprints that differ | **0 of 2,048** | **2,046 of 2,048** |

- **Together as alone.** No fingerprint changed, although at least 12 times a request was pushed out in the middle of its
  answer and 66 blocks were shared.
- **The fast path is caught, but only by the fingerprints.** At 2,046 of 2,048 tokens at least one score changed, yet no
  token did, for these questions and this model. Who compares tokens alone would have called it safe.

The four runs, on an M1 Pro and on three GitHub machines with [AMD](docs/evidence/together/github-1.txt) and
[Intel](docs/evidence/together/github-2.txt) [processors](docs/evidence/together/github-3.txt), all gave this table, and
[the same bits](docs/evidence/together/same-bits.txt).

</details>

### A killed answer is carried on

The engine can also take its questions over HTTP. Two of them stand behind a small program, the router. The router remembers
every token it has passed on. When the engine that writes an answer is killed, the router asks the other one an ordinary
question: the old question, then all those tokens, then the length that is left. Positions count from the first token of the
question, so both engines mean the same by them. The reader gets one answer, and each line names the engine that calculated it.

At temperature 0 the engine takes the token with the best score. Above 0 a better token is only more likely. The choice follows
a number made from the seed and the position, so the second engine chooses as the first would have
([the design](docs/milestones/4.md)).

`make kills` puts two engines and the router into Pods of a [kind](https://kind.sigs.k8s.io) cluster on your machine, with the
real model. First each engine answers 16 questions alone, at temperature 0 and at 0.8. Then 100 rounds: four questions at once,
signal 9 to one engine in the middle of its two answers, and the other finishes them. A judge holds every answer against the same
question alone, token by token and fingerprint by fingerprint, and refuses the whole run if one kill did not count. Then two
versions that are **wrong on purpose** get 10 kills each, and the judge must find them different: one counts positions from the
first new token of each request, so the second engine starts again at 0, and one is the fast path above.

- It needs `make reference` first, Docker, `kind`, `kubectl`, `curl`, and the ports 23100 to 23102 free. Each engine holds about
  1.2 GB. With Colima, this folder must be under your home folder.
- It makes the cluster `same-tokens-kills` and the image `same-tokens:kills`, deletes both at the end, and refuses if one of
  them is there already.
- What was said and written is kept in `.cache/kills/passed-pods/`: `right`, `rule-4` (positions start again) and `rule-1` (the
  fast path), after the [rule](docs/PRD.md#how-it-will-work) each one breaks. `.json` has every kill and every answer with its
  fingerprints, `.txt` what the judge said, `.log` what the programs said. The package
  [internal/kills](internal/kills/kills.go) says what each field means. A run that did not pass stays in a folder of its own.
- It took 36 minutes on a busy M1 Pro. On GitHub it took
  [47 minutes](https://github.com/abd-ulbasit/same-tokens/actions/runs/51793101643): 31 for the job with the 100 kills, then
  15 for the one with the wrong versions.
- Passed: `kills: passed: the judge ended with 0 for the right version and with 1 for each wrong one`. As above, `differ` is
  what we want for a wrong version. Else lines that start with `kills: not as wanted:` say why, and the script ends with 1 (judged,
  and not as wanted) or 2 (no verdict). A few `curl: (52)` or `curl: (56)` lines while a router starts are normal.

`make check` kills processes too, with the tiny model, no Docker and no download. There a gate holds tokens back, so it tests the
hand-over after many different numbers of tokens, but says nothing about an engine that dies while it calculates. It leaves the
same files in `.cache/kills/passed/`.

**What was found** is in [docs/evidence/kills/](docs/evidence/kills/). To predict it first, fill in
[the notebook](docs/NOTEBOOK.md) before you open it.

#### Try it by hand

With the tiny model, in bash or zsh:

```bash
mkdir -p .cache/bin && go build -o .cache/bin/ ./cmd/engine ./cmd/router
model=reference/tiny/model.safetensors sizes=tiny
.cache/bin/engine -model $model -sizes $sizes -serve 127.0.0.1:8101 -together 8 -blocks 64 & first=$!
.cache/bin/engine -model $model -sizes $sizes -serve 127.0.0.1:8102 -together 8 -blocks 64 & second=$!
.cache/bin/router -listen 127.0.0.1:8100 -engines 127.0.0.1:8101,127.0.0.1:8102 & router=$!
```

When both engines have said `listening`, ask. Write the question as it stands here, with all four fields and no spaces:

```bash
curl -N http://127.0.0.1:8100/answer -d '{"tokens":[1,2,3],"length":20,"temperature":0.8,"seed":7}'
kill -9 $first     # ask again: the same tokens and fingerprints, from the other engine
kill $second $router
```

The tiny model is too fast to kill in the middle by hand. For that, start all three again with
`model=$(find -L .cache/hf -name model.safetensors) sizes=smollm2`, ask for `"tokens":[19556]` and `"length":200`, and while
the lines come, run `kill -9` from a second terminal with the number the shell printed for the first engine. The lines go on,
with the other engine's mark, and the router says where it left the first one.

### What is not shown yet

"No difference" means: in these situations, for this model, on this type of processor. That two types of processor always give
the same bits is not promised. Nor is an answer whose router dies: it is one program, and it keeps nothing on disk. Nor an
answer whose engine hangs: the router waits. No signal but 9 was measured, and the kills say nothing about speed. That
`sametokens` catches the fast path is not shown: here the engine's own judge does it. Nor is anything about thousands of
positions. More ways to pass while being wrong are listed for
[one question at a time](docs/milestones/2.md#how-this-could-pass-while-being-wrong),
[many at once](docs/milestones/3.md#how-this-could-pass-while-being-wrong) and
[kills](docs/milestones/4.md#how-this-could-pass-while-being-wrong).

**Next, milestone 5:** the price in speed of the safe path, and `sametokens` with our engine as one more server
([plan](docs/PRD.md#milestones)).

### Run it

You need an Apple silicon Mac or x86-64 Linux, with `make`, `git`, [Go](https://go.dev/dl/) 1.26 and
[uv](https://docs.astral.sh/uv/). On Linux also a C compiler, for Go's race detector. `make specs` needs Java 21 and Node 20,
or newer: see [specs/README.md](specs/README.md). `make engine` and `make together` need 4 processors, and `make kills`
[more, above](#a-killed-answer-is-carried-on). Run these from this folder, in this order:

```bash
PLANTS_AT_ONCE=4 make check  # lint, tests, planted mistakes (four at once), kills of processes
make specs         # check both written models, and that their committed maps are current
make reference     # downloads the model and the library: 2 GB. Answers the questions with the library: 5 minutes
make engine        # our engine answers them in two ways, and a judge compares: 2 minutes, 10 on a very busy M1 Pro
make together      # many at once, four runs: 7 minutes on a GitHub machine, 21 on a very busy M1 Pro
make kills         # kills of Pods in kind: 36 minutes on a busy M1 Pro
make engine-speed  # only on an M1 Pro: three more speed runs, then the judge. Run nothing else meanwhile
```

On [GitHub](https://github.com/abd-ulbasit/same-tokens/actions/workflows/check.yml) each pull request runs `make check`, `make specs` and
`make mutants` in parts that run side by side. `make check` took 36 and 45 minutes on a busy M1 Pro. With the planted mistakes one after
the other and Go held to two processors it took over two hours there. A command that finds something wrong
ends with an error of `make`. Without one it passed. On a Mac with Homebrew Java, run
`export PATH=/opt/homebrew/opt/openjdk/bin:$PATH` before `make specs`, which also downloads its checker into `~/.quint`.

`ok      verdict runs` means that all 1,024 tokens are those of the library and all 1,024 fingerprints are
the same both ways. What went in and what came out is then in `.cache/engine/`: `ask.json` holds the questions,
`whole.json` and `pieces.json` the two runs. The engine takes token numbers only, and only in exactly this form.

A second line, `verdict processors`, compares the first run with [fingerprints kept](reference/fingerprints.json) from the
milestone 2 engine on an M1 Pro. On an Apple silicon Mac a difference fails. On other machines `differ` is only printed: we
promise the same bits for one type of processor.

`make together` leaves the same in `.cache/together/`: `ask.json`, and `alone.json`, `again.json`, `together.json` and
`fast.json` for its four runs. They look like `whole.json`. The list `steps` at their end has a line for each step: `[2,0,16]` in
it says that question 2 calculated 16 rows from position 0 on. The package [internal/report](internal/report/report.go) says what each field means.

The memory of the engine is also held against the [written model](specs/README.md) of who may use which block: `make check` takes
every step in the map of that model, plays it with the real code and compares ([how](docs/milestones/3.md#how-we-know)). The hand-over has a written model too, and every step of it is played through the real router. To see
only the memory's: `go test -run TestStories -v ./internal/memory`.

The program is `.cache/engine/bin/engine`. `-piece N` allows at most N rows in one step (0, the default: no limit).
`-together N -blocks B`, both or neither, answers up to N questions at once in B shared blocks. `-serve ADDRESS` takes
questions over HTTP, in place of `-ask` and `-out`, and needs `-together` and `-blocks`. `-break-rule-1` takes the fast path that is wrong on
purpose, and `-break-rule-4`, only with `-serve`, counts positions from the first new token of each request.

How to read and repeat the speed runs: [beside the measurements](docs/evidence/README.md#speed-of-our-own-engine).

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

This needs Go only and takes about two minutes. The fake server gives one wrong token when it serves several requests together:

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
make reference-write   # on purpose only: replace reference/tokens.json, values.json, sampled.json and tiny/ (not the weights)
```

To write only the files of the tiny model in `reference/tiny/`, run `uv run --project reference --locked python
reference/reference.py write tiny`; `write values` writes only `reference/values.json`.

`make reference` uses one pinned version of the model, in 32-bit, one question at a time, at temperature 0 and at 0.8 with a
seed. A match means: the same tokens for these questions, for this model, on this type of processor.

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
  [LiteLLM](https://github.com/BerriAI/litellm/pull/41127), [Mesh-LLM](https://github.com/Mesh-LLM/mesh-llm/pull/3395),
  [parity](https://github.com/JMBugarin/parity/blob/6b10916/docs/guarantees.md)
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
