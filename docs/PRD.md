# Same tokens: what we are building

Status: accepted by the owner on 2026-12-23. All five milestones are done since 2026-12-27; the [README](../README.md) says what works.
Written 2026-12-23. Facts marked (spike) were measured that day; see [Evidence](#evidence).

## In one minute

Ask a language model the same question twice with randomness turned off, and you expect the same answer. On a shared
server you may not get it. Servers save time by working on several people's requests together, and that can change
the tiny rounding in the sums, which can change a word, after which the rest of the answer goes its own way.

We measured it on a popular server on an ordinary CPU (spike):

| [llama.cpp](https://github.com/ggml-org/llama.cpp), temperature 0, common 8-bit model file | Answers that changed |
|---|---|
| Asked again, nobody else asking | 0 of 48 |
| Asked while seven other questions were running | **16 or 17 of 48** |
| The same, with too little memory for everyone | 11 of 48 |
| Cut off after 32, 64 or 96 of 128 tokens, and finished by a new request | 3, 8 and 3 of 48 |

The last row is what happens when a server dies and another one finishes its answer. Whether the first server was really
killed makes no difference: the same answers change either way. What matters is that the new request reads the first part
again *in one go*.

That is also why answers change when requests run together. When we told the server to take at most one or two tokens in
each step, both rows became 0. But a server that may not take many tokens at once cannot combine many requests either, and combining is
what makes it fast. **This project is about keeping both.**

With a file twice the size (16-bit instead of 8-bit) at most one answer changed. So this is about settings people use to save
memory, not about every server all the time.

**What exists at the end**
1. `sametokens`, a tool that puts a server through all of these situations and reports how many answers change, and where they first change.
2. A small engine we can read from top to bottom, built so that none of these situations changes a single bit: not requests being combined, not one being pushed out of memory, and not its Pod being killed half way while another Pod finishes the answer.
3. The price of that promise, in speed.

A **token** is a piece of text the model reads or writes, roughly a short word.

## Why it is worth doing

- A bug report that cannot be repeated cannot be fixed. The same goes for a test of model quality.
- When a Pod dies half way through a long answer, another one can carry on only if it would have said the same thing. Otherwise the reader gets the first half of one answer and the second half of another.
- It is the clearest way to learn how a model server really works: combining requests, sharing memory between them, and pushing one out to make room.

**Who it is for:** people who run model servers and need to know whether answers can be repeated, and people who want
to read a complete small engine.

## What exists already

This is a busy area, and most of the pieces appeared in the last three months. The README must say so. Last searched on
2026-12-25. We ran none of these projects except llama.cpp. We read their pages, code or tests; of some papers, CoRun and SamePath among
them, only the summary.

| Work | What it does | What is left for us |
|---|---|---|
| **Answers change when requests run together:** [Thinking Machines](https://thinkingmachines.ai/blog/defeating-nondeterminism-in-llm-inference/) explained why, on GPUs. [This article](https://huggingface.co/blog/wwoosshh/temperature-0-different-answers) measured llama.cpp with an 8-bit file: 41 of 100. [This experiment](https://github.com/ancroo/experiment-llm-determinism) ran llama.cpp on Vulkan with other users' requests, and saw answers change without them too. [llama-batch-invariance](https://github.com/ycai06/llama-batch-invariance) saw token numbers change with the micro batch size, on CUDA | Our first table row, already known | Nothing. We say it is known |
| **Answers change with the prompt cache:** [Same Request, Different Answer](https://arxiv.org/abs/2609.04748) | On llama.cpp, more so the smaller the file | We keep the cache off, so the two causes do not mix |
| **Tools to test a server:** [flipbisect](https://github.com/gfxroy/flipbisect), [flipcheck](https://github.com/companys1234/flipcheck), [llm-determinism-harness](https://github.com/pmerrison/llm-determinism-harness), [rashomon-llm](https://github.com/Egzakta-AILab/rashomon-llm) | Compare answers with and without other traffic. rashomon-llm repeats the same requests with others running and reports how often the answers disagree. flipbisect also finds which llama.cpp setting is to blame | Low memory and a killed server, in the same run |
| The same, and they ask the server whether requests really overlapped, and refuse a result if not: [llamacpp-batch-invariance](https://github.com/addiplus/llamacpp-batch-invariance) (llama.cpp), [LockStep](https://github.com/u7k4rs6/LockStep) (its overlap check is for vLLM; it also has its own small GPU engine, tested with planted mistakes and with requests pushed out) | Alone against together | Low memory and a killed server, in the same run. A count of requests for each step |
| **Too little memory:** [llama.cpp](https://github.com/ggml-org/llama.cpp/pull/33562) pushes requests out since 2026-12-18, and counts it. Our low-memory row uses exactly that. [vLLM's own test](https://github.com/vllm-project/vllm/blob/main/tests/v1/e2e/general/test_async_scheduling.py) compares answers with too little memory and fails if nobody was pushed out | The llama.cpp tests check that every request finishes | Whether the answers stay the same on llama.cpp |
| **Finish a killed answer elsewhere:** [undead](https://github.com/Pessimist228/undead) (Nov 2026) | For vLLM on GPUs. [94 of 94 killed answers and 34 of 34 with a frozen server](https://github.com/Pessimist228/undead/blob/78135f5/pilot-2026-11-16/RESULTS.md) were finished with the same tokens, with a seed at temperature 0.7. In 2,124 more tries that cut an answer without a kill, the scores of the chosen tokens were the same bit for bit too. Without vLLM's special setting, 55 to 65% came out different | The same test for llama.cpp, on a CPU, and with low memory. For our engine: the scores of all possible tokens, after a real kill |
| The same idea in big projects: [NVIDIA Dynamo](https://github.com/ai-dynamo/dynamo/blob/main/docs/fern/pages/kubernetes/fault-tolerance/request-migration.md), [LiteLLM](https://github.com/BerriAI/litellm/pull/41127), [Mesh-LLM](https://github.com/Mesh-LLM/mesh-llm/pull/3395) (merged on 2026-12-21) | Continue a half-finished answer on another worker. Mesh-LLM continues the text, not the token numbers. An [open pull request for Dynamo](https://github.com/ai-dynamo/dynamo/pull/19831) kills vLLM and SGLang in the middle of an answer and compares every token and score. With the servers' special settings all 178 and all 120 answers were the same in both; without them 38 of 117 and 11 of 48. The tokens alone were the same in 127 of those 165. One request alone took 2.1 times as long with vLLM's special setting and 1.5 times with SGLang's | The same on llama.cpp and on a CPU |
| [parity](https://github.com/JMBugarin/parity) (Go, Nov 2026) | A plan for a gateway for vLLM that joins the second half to the same stream, with [a list of what it promises and what not](https://github.com/JMBugarin/parity/blob/6b10916/docs/guarantees.md). Its page says that the first stage is done: the plan is checked against vLLM, and there is a made-up server for tests | The gateway itself, and a real kill |
| [Cairn](https://github.com/NakliTechie/cairn) (Python, 2026) and its small copy [warmswap](https://github.com/NakliTechie/warmswap) (Rust, Aug 2026) | Cairn splits one model over several GPU machines. When one part ends, a spare one replays the list of tokens. Its page reports a recovery after an abrupt kill in 0.93 seconds with a very large model, the same bit for bit. [The table we read](https://github.com/NakliTechie/cairn/blob/8a9853b/bench/artifacts/recovery-live.md) shows 8 equal tokens in three setups. warmswap has [no real model](https://github.com/NakliTechie/warmswap/blob/ce8e5cb/README.md#L243) | A whole server that dies, on a CPU, with several requests at once |
| [resume-verify](https://github.com/durable-inference/resume-verify) (Python, Dec 2026) | Cuts streams of a real vLLM at temperature 0 and resumes them. With vLLM's special setting and token numbers, 60 of 60 were the same. Continued as text: 27 of 27 that were cut in the answer, 0 of 33 that were cut while the model was still reasoning | A kill, and temperatures above 0. It shows why we send numbers and not text |
| [llm-d-async](https://github.com/llm-d/llm-d-async/pull/525) (Go, open draft, Oct 2026) | Keeps the first part in Redis and goes on after an error, a push-out or a crash. Tried by hand with a real vLLM in a cluster; its committed test uses made-up servers | We found no comparison with an answer that was not interrupted |
| **What the promise costs, on GPUs:** [LLM-42](https://arxiv.org/html/2601.17768v1) (Jan 2026) | SGLang's deterministic mode wrote 24 to 36% fewer tokens a second in its tests of whole answers, and 56% fewer when one request of 11 asked for it. LLM-42 checks and repairs instead | The price on a CPU, inside one small engine, with the runs beside it |
| [Detent](https://arxiv.org/abs/2611.10611) (Nov 2026) | Fixes only the few choices that depend on the group. 1.04 to 1.17 times the time per token of the standard settings, where the deterministic modes of vLLM and SGLang need 1.67 to 10.3 times | The same |
| [determinism-experiments](https://github.com/lokalniai/determinism-experiments) (Oct 2026) | vLLM and llama.cpp on GPUs with the same token numbers. With 2, 4 or 8 at once llama.cpp repeated its answer alone in 18 to 54% of the tries. vLLM's special mode always did with the one model it accepted, at [49, 86 and 173 tokens a second with 2, 4 and 8 at once instead of 156, 264 and 512](https://github.com/lokalniai/determinism-experiments/blob/HEAD/REPORT.md) | A CPU, low memory and a killed server. Its plan had restarts and the cache, and says those runs are not part of it |
| **vLLM on a CPU:** an [open request](https://github.com/vllm-project/vllm/issues/67696) (Nov 2026) | Its special mode does not start on a CPU. With a small model in 32-bit the scores of a request changed with its neighbours in 12 of 12 tries, on a Mac and on Linux. A prototype mends most of it | The tokens of our model, in the situations that its counters can show. Our table does not see its scores |
| **Engines that keep every bit:** [defer](https://github.com/convo-lang/defer) (Nov 2026) | A small CPU engine in Rust for the same model. Resumes from a log of tokens after a crash | It serves one request at a time |
| [GeulPU](https://github.com/wwoosshh/GeulPUv2) (Oct 2026), [vLLM](https://docs.vllm.ai/en/latest/features/batch_invariance.html) and SGLang settings, [CoRun](https://arxiv.org/abs/2608.14376), [SamePath](https://arxiv.org/abs/2612.11575), an [open draft](https://github.com/ggml-org/llama.cpp/pull/32081) of a llama.cpp setting | Keep the promise with many requests, on GPUs. CoRun: its summary says that kernels made for the promise cut the tokens a second by up to 74% | See the next row |
| **Small CPU engines with many requests.** [LLM-INFERENCE-ENGINE](https://github.com/siddhaantxsingh/LLM-INFERENCE-ENGINE) (Rust, Oct 2026) | Runs the chat version of our model. Shares blocks, pushes requests out, adds every sum in one fixed order, and says the scores depend neither on the other requests nor on the number of threads. Its tests want the same tokens as one at a time, on a small model of its own | **Very little of milestone 3.** All four together have most of it. We found no test of a whole real model that compares every score bit for bit with any number of threads, and no fast path that must fail beside it |
| [inference-engine](https://github.com/SHREYANSHSINGH14/inference-engine) (Go, Oct 2026, many requests since Dec) | Runs exactly our model, without a maths library, and is "written to be read". Its notes explain why together equals alone bit for bit | We found nothing in it that pushes requests out |
| [distributed-llm-inference](https://github.com/zshabb/distributed-llm-inference) (Python, Nov 2026) | The chat version of our model on a CPU in 32-bit: 100 of 100 answers the same as one at a time, with requests pushed out. Random stories are run against its block code and a simple model of it | It compares tokens |
| [invariant](https://github.com/esh-07/invariant) (Python with PyTorch, Dec 2026) | Every score the same bit for bit, with up to 256 requests, with questions read in pieces of 8 or 32 and after being pushed out. The ordinary version differs, and it gives the price in speed: 2.2 times fewer tokens a second with 8 at once and 2.5 with 64 | A tiny model of its own, one thread |
| All four | | Finishing a killed answer. We found it in none of them |
| [Vosti](https://arxiv.org/abs/2609.38981) (2026) | A machine-checked proof that scheduling and shared memory cannot change an answer. Found that the vLLM and SGLang settings still give different scores in some cases | We do not compete with the proof |
| [kiteserve](https://github.com/siddhantmedar/kiteserve) (Python with PyTorch, Nov 2026) | A small engine to show how a server works, on GPUs. Blocks of 16, requests pushed out newest first. Tests that together and pushed out give the same tokens as alone, in 32-bit | It shares no blocks yet, and compares tokens |
| **A model of the blocks, tied to the code:** [dgx-station-autoresearch](https://github.com/tobi/dgx-station-autoresearch) (Rust, Dec 2026) | An engine for one large GPU machine. It has a TLA+ model of who may use which block, with planted mistakes, and checks recordings of the real code against its models | The other direction: every step of our model is played against the code, and every step it forbids must be refused |
| **The cause, mended on the CPU:** two open pull requests of llama.cpp, for [ARM](https://github.com/ggml-org/llama.cpp/pull/35742) (its slower reference path only) and for [x86](https://github.com/ggml-org/llama.cpp/pull/31504), Nov and Dec 2026 | With a 4-bit file, the same row gave other bits alone than beside other rows. They mend that. The one for x86 also changes 32-bit files, and names a second difference that stays: after token 196 of the answer, for 4 of 8 questions | Our 8-bit file. The one for x86 says it measured no difference there and leaves it as it is |

**Does the stop rule below apply?** The rule says: "If one covers our part, use it and move on to the next."

- Milestone 1: no. We found no tool that does all five situations.
- Milestone 2: yes, except for checking the layer values. Several small engines answer one question at a time with a real model.
- Milestone 3: no single engine has all of it, but the four small ones above have most of it together.
- Milestone 4: no. We found no small CPU engine that serves many requests and also finishes a killed answer. Searched again on 2026-12-25: we did not find
  one that compares the scores of all possible tokens after a kill, a checked model of the hand-over, or a version that starts positions again and must fail.
- Milestone 5: no. Prices are published for GPUs and for one tiny model on a CPU. We found none for this model on a CPU,
  and no tool that does all five situations.

So the owner was asked before any code of the real engine was written, and **the engine gets built**: way (a), by
[decision 5](#decisions). There were three ways. (a) Make an exception and build the engine anyway, because the reason for it is to learn, as the next lines say. That is what Claude proposed. (b) Skip to the rescue and
build it on one of those engines. The Rust one and invariant have the MIT licence, distributed-llm-inference has Apache-2.0, and
we found none for the Go one. In the Rust one a random number depends on the ones before it, so a rescue above temperature 0
needs a change there. (c) Stop after milestone 1, which stands on its own.

So be clear about why we build this: it is the project where **you learn how a model server works inside**. As
something new for others it is the weakest of the three. What we have not found in one place is a single command that puts a
server through all five situations, for each server whose API and counters it knows, and a readable CPU engine that
passes all of them.

## Words with a fixed meaning

- **Same answer:** the same list of token numbers, from the first to the last. Compared as numbers, never as text.
- **Same scores:** before choosing a token, the engine gives every possible token a score. Our engine must produce scores that are identical **bit for bit**, because two different scores can give the same token by luck. In high precision a broken engine passes a tokens-only test almost every time (spike: 0 of 64 answers changed although nearly every score did). When a server gives a fingerprint of its scores for every token, `sametokens` compares them all and counts the answers with other scores in a column of its own. Where a server gives none, only tokens are compared. The table of vLLM has to say so. The tables of llama.cpp were made before and do not say it, so the README has to.
- **Same conditions:** one model file, one build of the engine, one type of processor. We promise nothing across types of processor until we have measured it. The number of threads is *not* on this list: our engine must give the same bits with any number.
- **Step:** one calculation: the tokens that go through the model in one go. It is not one *call*, a batch of tokens the server hands over to be calculated: a server can put eight requests in a call and still calculate them apart. On llama.cpp "one token per step" needs `-ub 1` and also `-kvu`, one memory shared by all requests. Without `-kvu` a step [can take one token more](https://github.com/ggml-org/llama.cpp/blob/b13647/src/llama-batch.cpp#L803). The tool reads both settings from the server's log and does not trust the command line.
- **Together:** averaged over the run, the server worked on at least two requests in each step. The tool reads this from the server's own counters before and after, and refuses to report a result if it is less. llama.cpp counts calls, not steps, so the tool works out a number that can only be too low: tokens written / (calls + tokens calculated / largest step). It holds because a request writes at most one token per step, and because cutting a call into steps takes at most one step more than the division says. The first is false with guessing ahead (speculative decoding), so the tool refuses when the server reports drafts. The second is true on llama.cpp only with `-kvu`. "Tokens calculated" are those read, written, and lost when a request was pushed out. A server that counts every step itself and never guesses ahead, as our engine does, needs no such estimate: requests per step are at least tokens written / steps, and the limit of two stays.
- **Sent together, calculated apart:** the name of the row for one token per step, where two requests in a step are impossible. It never counts as "together". It needs its own evidence, or it is refused: the server's log shows the limit of one token per step, and its counters show at least two tokens written per call, so the requests really were there at the same time.
- **Pushed out:** the server took away the memory of a request that was not finished, and had to calculate it again. The low-memory row counts only if the server's counters show this, and show that the tokens lost per push are, on average, more than the longest question has. Then at least one request had already begun its answer. Our engine does not count lost tokens. For it the tool counts the rows calculated more than once. A request may find some of its own blocks again, so that number can only be too low, and the same limit holds for it. vLLM does not count lost tokens either. It logs for each step how many tokens it read and wrote. The tool adds these lines up, refuses the run when they do not fit the server's counters, and the same limit holds. After a push-out no counter checks how many tokens were read again: that one number rests on the log alone, and every table that uses it says so ([decision 6](#decisions)).
- **Layer values:** the numbers inside the model for one token. The parts we compare are: the token's stored row; in each layer the first normalize, the queries, keys and values before they are turned by position, what attention adds, the second normalize, what the second half adds, and the row after the layer; then the last normalize and the scores. The library that gives the reference tokens gives these too. The engine's may differ a little, because the two add in another order. How far a number is off is measured against the largest number of its whole row.
- **Changed at:** the position of the first different token. The first token of the answer is position 1. The early files in [evidence](evidence/README.md) count from 0.

## How it will work

**The tool** is given the command that starts a server, because it has to kill it. It sends the same questions in five
situations and compares: alone, alone again (this must match, or nothing else means anything), together, with too little
memory, and killed half way. For the last one it also asks without killing anything, to see whether the kill itself matters.

**Nothing from a cache.** No token may come from a cache. The tool refuses such a run, for every server. There is one
exception, for our engine and with too little memory: a request that was pushed out may find blocks of its own again. That
can only make the number of rows calculated again too low. Our engine keeps blocks on purpose, so it gets questions that
share no block, and a new start for every run. Within the kills a new engine first finishes one answer and then begins
the next: there the tool checks that the two share no block. That shared blocks change nothing is shown by milestone 3,
not by the tool.

**The engine** is one Go program for one small open model, [SmolLM2-135M](https://huggingface.co/HuggingFaceTB/SmolLM2-135M).
It uses 32-bit numbers, takes token numbers in and gives token numbers out, and can return a short fingerprint of all
scores for every token. Every answer has the length that was asked for: the engine does not stop at the model's
end-of-text token, because the reference does not either. We write the sums ourselves instead of using a maths library, because a library may choose a
different method for different group sizes. Four rules:

1. **One way to do each sum.** The same loop in the same order, whatever the group size, and no sum is ever split between threads. Libraries do the opposite, for speed. To prove the rule matters we also build the opposite: a fast path that handles several requests in one loop with another order. The tool must catch it.
2. **A block of memory is used only by requests with exactly the same beginning, and only once it is complete.** This is the rule in the [model](../specs/README.md). A block that is only partly filled is never shared.
3. **Rebuilding gives the same numbers as keeping.** A request that lost its memory can be recomputed in any pieces.
4. **Randomness depends on the seed and the position, not on what happened before.** The position counts from the first token of the question. So a second Pod can carry on even when temperature is above 0.

**The rescue.** A small router remembers the tokens already sent. If the engine's Pod dies, it sends the question plus
those tokens, the seed and the remaining length to another Pod and continues the same stream.

## Milestones

Weeks assume 20 to 30 hours a week **on this project alone**, and are a guess. Next to the other two projects, count two
to three times as long.

| | You can see | Done when | About |
|---|---|---|---|
| **0. Reference** (setup, now) | `make reference`: the pinned model and the exact tokens a well-known library gives for 16 questions | The tokens match the committed list. The model in [specs/](../specs/README.md) passes and catches its three planted mistakes | now |
| **1. The tool** | A table for llama.cpp in two formats, in all five situations | On this Mac, with the same build: alone twice gives 0, together gives more than 0 for the 8-bit file, and with one token per step everything gives 0. The table also shows what that setting costs in speed. On a GitHub runner it gives a table of its own, whatever that says. A table with a refused row is not a result. One larger model gets a table too: the 8-bit file with the normal setting, whatever it says. A fake server with one wrong token is caught, and so is one that never combines requests | weeks 1 to 2 |
| **2. One question at a time** | The engine answers, slowly, one request at a time | Tokens match the reference for all 16 questions, 64 tokens each. The layer values match too, because a wrong constant can leave every token right. They are taken at the last position of the question and the last one the model reads of the answer. For question 16: every 9th number of each part and every 99th score, within 0.00002. For six questions to a tiny made-up model: every number, within 0.000005. The speed rule under [Risks](#risks-and-when-to-stop) is passed | weeks 3 to 4 |
| **3. Many at once** | The engine combines requests, shares memory and pushes requests out | 0 changed answers and 0 differing fingerprints, in a run whose counters show shared blocks and pushed-out requests. **On the fast path that breaks rule 1, the fingerprints must differ.** Stories produced by the model also pass against the real code | weeks 5 to 7 |
| **4. Kill it** | A Pod is killed in the middle of an answer, and the answer finishes | 100 kills without a grace period, each after the first token and before the last, with both Pods having written part of the answer. 100 identical answers and fingerprints, at temperature 0 and at 0.8 with a seed. A version that starts counting positions again after the hand-over must fail | weeks 8 to 9 |
| **5. The price, and others** | The table of our engine on the safe path and on the fast one, the speed of both, and the tool's table for one more server | `sametokens` puts our engine through all five situations and compares fingerprints: 0 differ, and on the fast path it must report a difference. Every number links to a run. The price is that of our own two paths, measured on an otherwise quiet machine with the load beside it, and the text says that the fast path is not a tuned engine | weeks 10 to 11 |

Milestone 1 stands on its own. If you stop there, you still have a working tool and a small result to publish.

## How we know it is right

Different parts need different kinds of checking. This is the main thing to learn from this project.

| Part | How we check it | Why not something stronger |
|---|---|---|
| Who may use which block of memory | **A model**, [specs/blocks.qnt](../specs/blocks.qnt): the checker tries every order of events within a small size. It passes as written and catches three planted mistakes. Then the stories it produces are replayed against the real Go code | A full proof exists elsewhere (Vosti). It would take most of the project |
| Carrying on after a kill | **A second, smaller model**, written in milestone 4: what the reader has received is always the beginning of the full answer, with nothing lost or doubled. Then 100 real kills | The same |
| The sums | **Testing, bit for bit**, over many group sizes, with one version that must fail | The proof tools we looked at cannot reason about this kind of rounding in Go |
| The engine as a whole | **An outside reference**: a well-known library must give the same tokens, and nearly the same layer values | |

**What this does not show:** a pass means "no difference in these situations, for this model, on this type of
processor". We write it that way every time.

An optional extra, only if you enjoy the first model: prove the block counter correct for any number of blocks, in
[Dafny](https://dafny.org). It is not a milestone.

## Your part and Claude's part

| You | Claude |
|---|---|
| Before each experiment, write how many answers you expect to change, and why | Builds the tool, the engine and the router |
| Read the model line by line, remove one condition, predict, run it | Writes the model and explains any line you ask about |
| Read one part of the engine each week and explain it in [the notebook](NOTEBOOK.md): how a score is made, how memory is shared, how a request is pushed out | Keeps each part small enough to read in one sitting |
| Decide which promise is worth its price in speed | Measures the price |

**What you will learn:** what a model does with your text, step by step; why servers combine requests; how memory
for earlier tokens is stored, shared and taken away; why computer sums depend on their order; and how to stop and
resume work without losing any.

## Not doing

Training, more than one model, a chat page, speed records, GPUs, several machines per answer, an API that copies
every option of other servers, or proving the sums correct.

## Risks and when to stop

| Risk | What we do |
|---|---|
| The engine is too slow in Go. A quick test of the main sum suggests about 40 tokens a second on one core (spike, an estimate) | If a real answer is under 10 tokens a second in milestone 2, stop and decide about Rust. One run is the 16 reference questions one after the other, 64 tokens each, one thread, on this M1 Pro. The speed of an answer is its 64 tokens divided by the time from sending the question to the last token, so reading the question counts. The slowest of the 16 decides, not the average. **Three runs in a row, all published, each with the 1-minute load from just before it started.** A busy machine can only make an answer slower, so if every answer in all three reaches 10, the engine passes at any load. A run with an answer under 10 decides only if its load was under 4: then we stop. Otherwise the three are published as "too busy to say" and taken again. The average, the speed after the first token and the speed with 4 threads are reported too, but do not decide |
| 135M is a toy model and larger ones behave differently | Run the tool on one larger model too, as part of milestone 1 |
| Others get there first; the table [above](#what-exists-already) keeps growing | Check again before each milestone. If one covers our part, use it and move on to the next |
| Different types of processor give different answers | Measure Mac against GitHub's Intel or AMD runner in milestone 3, and publish either way |
| It grows | The engine stays under about 3,000 lines. If it needs more, cut a feature |

## Decisions

Taken by the owner on 2026-12-23.

1. **The project goes ahead now,** next to the other two instead of after them.
2. **The engine is written in Go.** The speed rule above can still change that in milestone 2.
3. **Stopping after milestone 1 stays possible.** The tool must be worth having without the engine.
4. **The repository is public from the start,** so that runs on GitHub are free.

Taken on 2026-12-24, when milestone 1 was finished.

5. **We build our own engine, although similar ones exist.** That is way (a) [above](#what-exists-already), an exception to our own stop rule. The owner was shown the three ways, with (a) as Claude's proposal, and said to continue with everything, without naming one of them. Claude chose (a) on that basis. The owner can still change it: only code would be lost, and milestone 1 stands on its own. The exception covers only the engines listed above. We still check again before each milestone, and every other stop rule stays as it is.

Taken on 2026-12-26, during milestone 5.

6. **For vLLM, and for no other server, the tokens lost in a push-out may come from its log.** vLLM has no counter for them, so by the old words its row "too little memory" could never count, and milestone 5 could not end with vLLM. The owner was asked: "may the count of tokens lost when vLLM runs out of memory come from its log? No counter double-checks that number, so the table would say so." The owner said yes. This accepts more than before: a log that is wrong in this number could make the row count although no request had begun its answer. It cannot change how many answers differ. The number of push-outs, the reads and the tokens written are still held against the counters, and no other rule gets weaker.

Taken on 2026-12-27, when milestone 5 was finished.

7. **The exercise with the hidden mistakes is dropped.** Once per milestone, a separate session was to hide a mistake in the code for the owner to find. It had not been done in any milestone. The owner was asked whether to drop it, and said yes. It was never part of a "Done when", and it decided nothing. The mistakes in `plants/`, which show that our checks can fail, are something else and stay as they are.

## Evidence

The raw files are in [evidence/](evidence/README.md).

Measured on 2026-12-23 on an M1 Pro, on the CPU only.

- **The first table:** llama.cpp build b13647 (CPU only, `-np 8 -kvu`, 4 threads, 4096 tokens of memory), SmolLM2-135M as Q8_0 and as F16, temperature 0, 128 tokens per answer. The 48 questions are 16 openings, each in three lengths. "Together" was run twice for Q8_0: 16 and 17 changed. The server's own counters showed about 9.5 tokens per call, which means at least 7.7 requests per step. The prompt cache was off. The low-memory row used 768 tokens of memory, and requests were pushed out 29 times; it mixes two causes, because requests also ran together. 11 of the 48 changed at one or more of the three kill points.
- **Is it Apple's maths library?** No. The release build includes it, so everything was repeated with a build without it: 0, then 15 and 16, then 16, then 3, 8 and 3. Only the low-memory row moved.
- **The cause,** tested in a separate run. Finishing the answer in a new request without killing anything changed the same 3, 8 and 3 answers. With `-ub 1` and with `-ub 2` (at most one or two tokens per step) the 8-bit file gave 0 for together and for finished by a new request, and the answers were the ones the normal server gives when nobody else is asking. With `-ub 1` a real kill also gave 0. We did not repeat the low-memory row, did not measure the speed, and do not know at how many tokens per step the changes begin.
- **The 16-bit file:** together changed 0 of 48 in one session and 1 of 48 in another; low memory changed 1.
- **A well-known library** (PyTorch with Transformers), 64 questions, memory thrown away and rebuilt after 32, 64 or 96 tokens: 0 changed in 32-bit; 1, 0 and 0 in 16-bit float; 15, 2 and 0 in bfloat16.
- **An early test of rule 1** in a throwaway Python version, where a maths library does the sums. There the way to get one fixed order was to always compute in blocks of the same size, one position at a time. Differing scores went from nearly all to zero, and speed from 49.5 to 29.6 tokens a second: 16 questions, 48 tokens each, one block size, one run for speed.
- The model used is a specific version of SmolLM2-135M, recorded in the reference files. One model. All the changes above were measured on one machine. A larger model and other processors were measured later: see [the results](../results/README.md).
- **Another processor, the easy case:** in 32-bit, one question at a time, PyTorch gave the same 1,024 tokens on a GitHub runner (Intel Xeon 8370C) as on the M1 Pro. One run. It compares tokens, not scores.
