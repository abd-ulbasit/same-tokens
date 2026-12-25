# Milestone 5, for the builders

**Owner: this whole file gives results away. Write your prediction for milestone 5 into the [notebook](../NOTEBOOK.md) before you read on.**

Goes with [5.md](5.md). What is not named here stays as in [1-interfaces.md](1-interfaces.md) and [4-interfaces.md](4-interfaces.md). Numbers marked (probe) are from
[milestone-5-probes.txt](../evidence/milestone-5-probes.txt): the real engine program with the tiny model, asked over HTTP. The engine has 2,997 of its 3,000 lines, so **no task changes a file that `scripts/check-size.sh` counts.**

## Shared types

```go
package client // what the tool asks of any server on this machine, and the one way to send it (from llama: no proxy, a connection for each request)

type Client interface {
	Ready(ctx context.Context) bool
	Ask(ctx context.Context, send []int, length int) (Event, error) // the whole answer as one event
	Stream(ctx context.Context, send []int, length int, each func(Event)) error
	Counters(ctx context.Context) (record.Counters, error)
	Settings(ctx context.Context, log io.Reader) (s record.Server, complete bool, err error) // Start, Memory and Limit are filled in by situations
}
type Event struct { // as llama.Event, and:
	Tokens        []int
	Scores        []string // one fingerprint for each token; nil when the server gives none
	Start         string   // the mark in the lines; "" when they have none
	Count, Cached int
	Final         bool
}
type Kind struct {
	Name  string                // "" is llama.cpp, "engine", "vllm". Goes into Head.Speaks
	New   func(port int) Client
	Keeps bool                  // it uses again what it calculated: a new server for each run, and the kept row
}

package record // every new field is left out of the file when empty, so the committed files keep their bytes (probe)

type Head     struct { /* as before */ Speaks string }                  // Kind.Name
type Server   struct { /* as before */ Broken string }                  // State.Broken
type Counters struct { /* as before */ Unsaid []string; Counted *Counted }
type Counted  struct { Asked, Rows int64 }                              // State.Questions and State.Rows
type Answer   struct { /* as before */ Scores []string; Start string }
type Kill     struct { /* as before */ Scores []string; Marked string } // of Received
const Kept = "together, blocks kept"                                    // one run, only for "engine"

type Price struct { // the third kind of file: WritePrice, ReadPrice
	Head
	Switch string       // the one argument that the fast rounds have more
	Rounds []PriceRound // 16
}
type PriceRound struct {
	Fast   bool
	AtOnce int // Plan.AtOnce or 1
	Run    Run
}

package judge

const (
	NotSaid       Code = "not-said"       // the rule needs a number that this server does not give
	NoScores      Code = "no-scores"      // a fingerprint is missing or malformed, or one is there where none can be
	Contradiction Code = "contradiction"  // another token, and no other score at or before it
	OtherEngine   Code = "other-engine"   // a token with the mark of another start
	Uncounted     Code = "uncounted"      // more rows than the questions explain
	NotKept       Code = "not-kept"       // the kept row, and not exactly the rows missing that must be
	TooBusy       Code = "too-busy"       // the price
	WrongPath     Code = "wrong-path"     // the price: safe rounds differ, fast ones do not, or Broken says something else
)
type Row struct { /* as before */ Compared, OtherScores, ScoresFirst, ScoresLast int } // Compared: fingerprints. 0 when there are none
type Ratio struct{ Middle, Low, High float64 }
func (r Ratio) Tells() bool // 1 is not between Low and High
type Paths struct {
	Safe, Fast, SafeOne, FastOne float64 // tokens a second, middle of four rounds
	AtEight, AtOne               Ratio   // fast / safe
	Code                         Code
	Refused                      string
}
func PathPrice(p record.Price) Paths
```

- `Changed` keeps its meaning: answers with another **token**. `OtherScores` counts answers with another **fingerprint**, and `ScoresFirst` and `ScoresLast` say where, as `First` and `Last` do.
- `Unsaid` may name `Cached`, `Lost` and `Drafts`. The writer refuses another name, and a number above 0 in a counter that is named there.
- `Plan` gets `Kind client.Kind`. It is the only place where `situations` learns which server it has.

## Our engine behind `client`: package `own`

It uses `wire.Question`, `listen.ReadToken` and `listen.ReadState`, nothing else of the engine. Temperature 0, seed 0.

| Ours | From `/answer` and `/state` |
|---|---|
| `Ready` | `/state` answers |
| `Event`, one for each line | `Count` = position - tokens sent + 1. `Final` with the last line that was asked for. An error: a position out of order, two marks in one answer, a line too many or an answer that ends early |
| `Calls`, `Read`, `Written`, `Pushed`, `Start` | `steps`, `read`, `written`, `pushed`, `engine`. Here a call is a step |
| `Counted` | `questions`, `rows` |
| `Unsaid` | all three: `/state` has none of them |
| `Settings` | `Build`: the `program=` and `system=` words of `conditions`. `Info`: all of `conditions`. `Broken`. `LargestStep` 0, `SharedMemory` false, `Streams` 0: not said. `complete` at once, no log is read |

## Rules for our engine

`judge` has one small table: for each `Speaks`, which rules hold. A name it does not know refuses every row (`not-said`). **For `""` no rule, limit or word changes.**

| Rule | For `engine` |
|---|---|
| stopped, missing, wrong-length, other-traffic, restarted, ownRun, noServer, newServer, not-alone, pushed-out, not-pushed-out, all rules of a kill | as for llama.cpp. `differing` also compares `Broken` |
| `no-scores` | every new token has one fingerprint of 16 small hex digits, the first half of a kill too. **For every other `Speaks` a `Scores`, `Start`, `Marked`, `Counted`, `Broken` or a kept run refuses the file:** no file can borrow half of the rules |
| `other-engine` | `Answer.Start` = `Before.Start`, `Kill.Marked` = `Kill.Start` |
| asked | `Asked` grew by the number of answers, else `other-traffic` |
| **cached: decided by the sum, not by a counter** | `Before.Asked` and `Before.Rows` are 0: the engine is new. `Rows` grew by exactly `read + written - answers`. Fewer: `cached`. More: `uncounted`. The second half of a kill is a run of one answer |
| too little memory | nobody can say how many rows were found again, so: no two questions of the run, each with its answer behind it, have the same first 16 tokens, else `cached`. Then what is found again is the request's own. `again = rows - (read + written - answers)`, and `again / pushed` must be more than the longest question, as for llama.cpp. What was found again only lowers it |
| drafts | not said, taken on trust: the engine has none. A right guess would show only as more than one token of a request in a step |
| together | `written >= 2 * steps` and `steps >= length`. The steps are counted, so no largest step is needed. The table shows `written / steps`, "at least", because a step may only read |
| kept row | asked once, right after the second "together" and on its server: `Before` = that run's `After`. Missing rows = the sum over all questions of `16 * floor((tokens - 1) / 16)`, exactly, else `not-kept`. Nobody pushed out, together as above. It is held to all other rules but the two of the new engine |
| `contradiction` | in each answer the first other token stands at or after the first other fingerprint |
| the control | alone, again: 0 other tokens **and** 0 other fingerprints, else `control-changed` for all rows |

**The 16** is the size of a block. The file cannot say it, so a test pins it: the real engine is asked two questions with the same first 16 tokens, and two with the same first 15. 16 rows must be missing, then none.

**Why this is an addition.** The rule `cached` still refuses every token from a cache in the five situations, for every server. For our engine the sum decides it, and no counter has to be believed that says 0. Every file in
`results/` is judged as before. A file of another server cannot pass for one of `engine`: it lacks the counts, marks and fingerprints that are asked there. New is the kept row, which no other server gets. The one place to argue about is a request that finds its own blocks
again after a push-out. It stands in 5.md, and the review of J4 has to answer it.

**What the judge takes on trust:** the engine's own counts of steps and rows, which come from the same program. An engine that hides a shared row in both could pass. The stories of milestone 3 and `make together`, where every row of every step is written down, are the check of that.

## The questions, and what we send

`questions/48-apart.json`: `48.json` with opening 9 cut to `The recipe calls for two cups of flour,`, so questions 9, 25 and 41 change. In `48.json` those three begin with the same 19 tokens, and two of them find a block of 16 (probe). In the new file no
two longer than 16 tokens have the same first 16, and the longest has 70 tokens instead of 74. `reference.py` writes and checks it as it does the other. llama.cpp and vLLM keep `48.json`.

```
sametokens run -server engine -questions questions/48-apart.json -memory 256 -low-memory 80 -o results/engine-mac/safe.json -- \
  engine -serve 127.0.0.1:{port} -model model.safetensors -sizes smollm2 -together 8 -blocks {memory} -threads 4
sametokens run ... -cuts 64 -o results/engine-mac/fast.json -- engine ... -threads 4 -break-rule-1
sametokens price -server engine -questions questions/48-apart.json -length 64 -memory 256 -switch=-break-rule-1 -o results/engine-mac/price.json -- engine ...
```

- `-server llama.cpp|engine|vllm`, llama.cpp when it is missing. With `engine` the flag `-limit` is refused, and `{memory}` is blocks of 16 tokens. `-also FILE`, as often as needed: more files whose sha256 goes into the head, for a server whose files the command does not name.
- **256 blocks** are room for eight at once and for all beginnings that must stay. **80** is a guess: with the tiny model 80 passed 3 of 3 tries, 72 passed 2, 56 none, 96 pushed nobody out (probe). The slower real engine may need another. **It is chosen by push-outs and rows again, before anybody looks at the scores,** and then fixed in the gate.
- Exit codes as before: 0 every row or the price counts, whatever it says; 1 something is refused; 2 the tool could not run. So the fast table ends with 0 too. **It is the gate that asks for a difference.**
- The table for `engine` has two columns more, `scores changed` and `at`, a line that says which path, and below it: `Compared: a fingerprint of all scores for every new token.` For every other server the text is, byte for byte, that of today. For vLLM one line more: `Only tokens are compared: scores can differ where tokens do not.`

## The price

| | |
|---|---|
| rounds | 16, S safe and F fast, at eight and at one: `S8 F8 F8 S8 S1 F1 F1 S1 S1 F1 F1 S1 S8 F8 F8 S8`. Neighbours are a pair, as in milestone 1 |
| each round | a new engine, 8 warm-up questions, all 48 questions with 64 tokens. The warm-up asks the first 8, which are shorter than a block, so nothing is kept. The sum of the rows checks that |
| the engine's command | the same for eight and for one. Only what we send differs |
| `too-busy` | the load before round 1 is 2 or more, or before a later round above threads + 2. The tool looks before it starts anything, and ends with 2 then. The script waits up to 15 minutes for a load under 2 |
| `too-noisy` | in either ratio, highest / lowest above 1.2. Milestone 1 has 1.5, and our two paths may be only a tenth apart ([2.md](2.md)) |
| `wrong-path` | `Broken` is not "" in S or not "rule 1" in F; a fingerprint of an S round is not that of round 1; no fingerprint of an F8 round differs from it |
| together | S8 and F8: `written >= 2 * steps`. S1 and F1: `steps >= written` |

**At one, the fast path is fast only while it reads:** it needs four rows in a step. So that pair shows what is left when nobody else is there, and is half a control.

Under the number stand these words, and a test holds them: *This is the price of one fixed order of the sums inside this engine, in plain Go. The fast path is wrong on purpose and not tuned. It does not say what the promise costs in a tuned engine. Reading the questions is in the time, and only written tokens are counted.*

**How often.** One run on this Mac under the machine's lock, one on GitHub, and one more on each to compare. The first that counts is the result. All others, the refused ones with their reason, go to `docs/evidence/price/`. If the Mac does not get quiet, its price is missing and the README says so.

**In the README,** a table with a column "what is compared": our two paths; llama.cpp normal against one token a step ([results/](../../results/README.md)); and what others published for GPUs, with links. No sum over the rows and no "x times cheaper than".

**The open choice of [2.md](2.md)** (vector instructions) stays with the owner. Nothing here needs it.

**Time, worked out.** Alone, 48 questions of 128 tokens are 7,736 rows. At about 30 rows a second, near what the [speed runs](../evidence/milestone-2-speed.txt) had after the first token on one thread, that is a bit over 4 minutes for a run. The safe table has the rows of about 14 such runs, the fast one of about 9: 60 and 37 minutes, and the starts. A round of the price has 4,664 rows, 16 of them take about 41 minutes, and the warm-ups 5 more.

## The gate

Folders `engine-mac`, `engine-runner` (each `safe`, `fast`, `price`, as `.json` and `.txt`) and `vllm-runner` (`normal`). `gate milestone-5 DIR` for the two of our engine:

1. The command, the questions, the lengths, the cuts, the memory and the model's sha256 are those above, and all three files have one program, system and processor.
2. **safe:** `Broken` is "", every row counts, `Changed` and `OtherScores` are 0 in every row, the kept row too.
3. **fast:** `Broken` is "rule 1", every row counts, `OtherScores` is above 0 in both "together" rows. What the others say is printed and not asked.
4. **price:** counts.
5. **From outside:** questions 1, 2, 3, 5, 6, 7 and 8 are also in the reference. Their first 64 tokens in the safe "alone" are those of `reference/tokens.json`, and on the Mac their fingerprints those of `reference/fingerprints.json`.

`gate evidence results/vllm-runner`: "alone, again" and both "together" count. A list in the gate, committed before the real run, names every other row that may be refused, with its code. Today it holds one: too little memory, `not-said`.

## The second server

Written from vLLM's code at v0.36.0 ([metrics](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/metrics/loggers.py), [statistics](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/metrics/stats.py), [requests](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/entrypoints/openai/completion/protocol.py)). **Nothing was run. The trial decides.**

| Ours | vLLM |
|---|---|
| `Ask`, `Stream` | `/v1/completions` with `prompt` as numbers, `temperature` 0, `ignore_eos`, `return_token_ids`. A chunk can hold more than one token, so `lost-token` needs a count that is the server's: the usage in each chunk, if it is there |
| `Calls` | the count of the histogram `iteration_tokens_total`: one entry for each step that gave a token. A step that only reads a part of a question gives none, so the formula of llama.cpp stays, with the largest step from the log |
| `Read`, `Written`, `Pushed`, `Cached` | `prompt_tokens`, `generation_tokens`, `num_preemptions`, `prompt_tokens_cached` |
| `Lost` | **not said.** We found no counter for it. So "too little memory" is refused with `not-said` |
| `Drafts` | not said, unless the log shows that guessing ahead is off |
| Memory | `--num-gpu-blocks-override {memory}`, if it holds on a CPU |

**Needed from the trial,** each with the raw output:

1. Alone, is the histogram's count at least the tokens written? With eight, how many tokens per step?
2. Which log lines or metrics show the largest step, that the cache is off, and that nothing guesses ahead? What is the start mark?
3. Does the streamed answer hold a count that is the server's own? Is every token there?
4. Does `--num-gpu-blocks-override` push somebody out on a CPU? Does anything say how many tokens that lost?
5. After signal 9 to the process group, is every process gone and the port closed? How long does a start take? A table with three cuts needs 145 of them for the kills: with 30 s each that is over an hour, and then one cut is enough.
6. Alone twice on GitHub's machine: 0 other tokens? If not, the table is all refused, and that is a finding, not a fault of the tool.
7. The size on disk, and the sha256 of what was installed.

**If it fails:** OpenVINO GenAI, a small server of ours in Python that speaks llama.cpp's part of the API as far as it is true and names the rest in `Unsaid`. We found no counter for push-outs there. A server we wrote ourselves is a weaker witness, and the table must say so.

## Planted mistakes

`fakeserver -speaks engine -lie NAME` speaks `/answer` and `/state`. All old lies that make sense there run too. New:

| Lie | Must give |
|---|---|
| none | 0 and 0 in every row, no refusal, the kept row counts |
| `other-score` (one fingerprint, the token stays, when together) | 0 answers changed, 1 with other scores, at exactly that position |
| `same-scores` (another token with the old fingerprint) | `contradiction` |
| `no-scores`, `short-score` (15 digits) | `no-scores` |
| `other-mark` (one line with another mark) | the run is refused |
| `keeps-secretly` (one block shared in "alone") | `cached`, and with it every row |
| `works-twice` (one row more) | `uncounted` |
| `keeps-nothing`, `keeps-too-much` (kept row) | `not-kept` |
| `wrong-when-kept` | only the kept row: 1 changed |
| `asked-too-often` | `other-traffic` |
| `says-safe` (the fast path under the name of the safe one) | the table counts and shows changed scores; the gate fails |

By plant: the judge takes a file without `Speaks` that has fingerprints; the new engine is not asked for; the 16 is 8; the gate does not ask for the difference; `OtherScores` is not in the control; a refused row prints a number; price with S and F exchanged, with load 2, with a ratio of 1.21; a README line that is not in its file.

**The real engine, on every change:** `TestTinyEngine` in `cmd/sametokens` starts `cmd/engine` with the tiny model, 12 questions, one cut. Safe: 0 and 0. Fast: scores changed in both "together" rows. Without one of the two it proves nothing.

## Tasks

The waves are in [5.md](5.md#the-tasks). At most 4 GitHub jobs run at once: the workflow for our engine has two jobs, tables and price, the one for vLLM one, all started by hand.

| Task | Files | Proof |
|---|---|---|
| **J0** PRD | `docs/PRD.md`: the words [below](#proposal-for-the-prd) | Reading |
| **J1** Notebook | `docs/NOTEBOOK.md`: a heading, how it runs in two sentences, and empty tables: scores and answers changed in each row, safe and fast; how many times as fast, at eight and at one; vLLM together. This design, `docs/evidence/` | Reading |
| **1** Client | `internal/client`, `internal/llama`, `internal/situations`, `cmd/sametokens`: llama.cpp behind the interface | Nothing else changes: every lie as before |
| **J2** Frozen verdicts | `internal/judge/frozen_test.go`, `testdata/frozen.txt`: 2,000 spoiled records and speed files from fixed seeds, the sha256 of the rows for each. Made with the judge of today, **before** J4 | One limit moved by one: it fails. After this the file is never written again |
| **J3** Questions | `questions/48-apart.json`, `reference/reference.py` | One changed number; two questions with the same first 16 tokens |
| **2** Fields | `internal/record` | The committed files give the same bytes. Fuzz test |
| **3** Own | `internal/own` | Against `internal/serve` with the tiny model; the 16 is pinned here. Fuzz test |
| **J4** Rules | `internal/judge/engine.go`, `compare`, the table of kinds | Each rule just inside and just outside. Mutants. The frozen verdicts |
| **J5** Fake | `internal/fake/engine.go`, `cmd/fakeserver` | The counts add up; each lie does what it says |
| **4** Table | `internal/table` | Saved rows give saved text; the old texts byte for byte |
| **5** Situations | `internal/situations`: `Kind.Keeps`: a new server for each "together", each cut of "finished"; the kept run; scores and marks copied. `-server`, `-also` | The honest fake gives the expected record |
| **J6** Price | `internal/judge/paths.go`, `record.Price` | Each limit, the order. Mutants |
| **6** Price, the run | `internal/situations/price.go`, `cmd/sametokens`, its words in `internal/table` | The order and the warm-up, seen from the fake's side. A busy machine: nothing starts |
| **J7** Lies | `cmd/sametokens`: the table above, `TestTinyEngine` | |
| **J8** Gate | `internal/gate`: a table of designs instead of constants for llama.cpp; `milestone-5` | Each of the 5 points broken once. The gate of milestone 1 as before |
| **7** Scripts | `scripts/engine-tables.sh` with its test, `Makefile`, `engine-tables.yml` | With an engine played by the test: old files go first, exit codes stay |
| **8**, **9** Real runs | `results/engine-*`, `docs/evidence/price/` | The gate. One after the other, under the lock |
| **V1** vLLM | `internal/vllm`, saved replies of the real server | Fuzz test |
| **JV2** Its rules | the row `vllm` in the judge's table, its folder in the gate with the list of refusals | A refusal that is not in the list fails |
| **V3** Its run | `scripts/vllm-table.sh`, pinned with hashes, a workflow | The gate |
| **J9** Quoted lines | `scripts/check-numbers.sh`: each block in the README between `<!-- from FILE -->` and `<!-- end -->` stands in that file, line by line; in the part on milestone 5 a number outside a block has a link in its paragraph | One digit changed; a block without a file |
| **10**, **11** | `README.md`; `docs/milestones/5.md` after a fresh clone by an agent that knows only the README | |

- **J4 is the pull request to read slowly.** Its reviewer looks for a file of llama.cpp that is refused today and counts tomorrow, and for a run of our engine with a kept block that counts outside the kept row. J2 has to be merged before.
- **5.** For llama.cpp and vLLM the order and number of servers stay as they are.
- **8.** Results are not repeated to the owner before the notebook is filled in. A refused table is kept in `docs/evidence/` with its reason and made again. **A table that counts is never made again to get other numbers.**
- **V1 to V3** touch no file of ours but the list of kinds, the judge's table and the gate. Without them everything else can finish.

## Proposal for the PRD

For J0, a pull request of its own. Nothing in it gets weaker. **Reason:** the words "together" and "pushed out" are written for llama.cpp's counters, and a server that counts its steps needs the same idea in its own numbers. And milestone 5 has to say what a refused row of the second server is.

**1. Words, *Together*,** one sentence more at the end:
> A server that counts its steps itself, as our engine does, needs no such estimate: requests per step are at least tokens written / steps, and the limit of two stays.

**2. Words, *Pushed out*,** at the end:
> Our engine does not count lost tokens. For it the tool counts the rows calculated more than once. A request may find some of its own blocks again, so that number can only be too low, and the same limit holds for it.

**3. Words, *Same scores*,** at the end:
> When a server gives a fingerprint of its scores for every token, `sametokens` compares them all and counts the answers with other scores in a column of its own. For a server that gives none the table says that only tokens are compared.

**4. How it will work, *The tool*,** a paragraph more:
> **Nothing from a cache.** In these situations no token may come from what an earlier request left. The tool refuses such a run, for every server. Our engine keeps blocks on purpose, so it gets questions that share no block, a new start for every run, and one row more in which kept blocks are wanted and counted exactly.

**5. Milestones, row 5, *You can see*:**
> The table of our engine on the safe path and on the fast one, the speed of both, and the tool's table for one more server

***Done when*,** the words of today and after them:
> The price is that of our own two paths, measured on an otherwise quiet machine with the load beside it, and the text says that the fast path is not a tuned engine. In the table of the other server a row that cannot count is shown as refused, with its reason, and alone twice and together must count.

**6. What exists already.** Each link was opened on 2026-12-25, and the numbers are from the pages themselves. For Detent and CoRun only the summary was read. We ran none of them.

New rows, before "**Engines that keep every bit**":

```
| **What the promise costs, on GPUs:** [LLM-42](https://arxiv.org/html/2601.17768v1) (Jan 2026) | SGLang's deterministic mode wrote 24 to 36% fewer tokens a second in its tests of whole answers, and 56% fewer when one request of 11 asked for it. LLM-42 checks and repairs instead | The price on a CPU, inside one small engine, with the runs beside it |
| [Detent](https://arxiv.org/abs/2611.10611) (Nov 2026) | Fixes only the few choices that depend on the group. 1.04 to 1.17 times the time per token of the standard settings, where the deterministic modes of vLLM and SGLang need 1.67 to 10.3 times | The same |
| [determinism-experiments](https://github.com/lokalniai/determinism-experiments) (Oct 2026) | vLLM and llama.cpp on GPUs with the same token numbers. With 2, 4 or 8 at once llama.cpp repeated its answer alone in 18 to 54% of the tries. vLLM's special mode always did with the one model that was tried in it, at [49, 86 and 173 tokens a second with 2, 4 and 8 at once instead of 156, 264 and 512](https://github.com/lokalniai/determinism-experiments/blob/HEAD/REPORT.md) | A CPU, low memory and a killed server. Its plan had restarts and the cache, and says those runs are not part of it |
| **vLLM on a CPU:** an [open request](https://github.com/vllm-project/vllm/issues/67696) (Nov 2026) | Its special mode does not start on a CPU. With a small model in 32-bit the scores of a request changed with its neighbours in 12 of 12 tries, on a Mac and on Linux. A prototype mends most of it | Tokens of our model, in all five situations. Our table does not see its scores |
```

Added to rows that are there:

- **CoRun:** "Its summary says that kernels made for the promise cut the tokens a second by up to 74%."
- **The open pull request for Dynamo:** "One request alone took 2.1 times as long with vLLM's special setting and 1.5 times with SGLang's."
- **invariant:** its price, now only mentioned, in numbers: "2.2 times fewer tokens a second with 8 at once and 2.5 with 64."

"Does the stop rule apply?" one line more: "Milestone 5: no. Prices are published for GPUs and for one tiny model on a CPU. We found none for this model on a CPU, and no tool that does all five situations for several servers."

## Probes

2026-12-25, M1 Pro, load 15 to 50, throwaway code, tiny model. [Raw output](../evidence/milestone-5-probes.txt). Nothing about speed: the machine was busy.

- **The sum of the rows holds exactly,** in every run without a push-out, on both paths and for all 48 second halves of the kills: 0 over, 0 missing.
- **The kept row is exact too:** 1,184 rows missing, as worked out from the questions, on both paths.
- **With `48.json` as it is** 32 rows are missing in every run without a push-out. So today's rule would refuse our engine there, and rightly.
- **Safe path:** 0 tokens and 0 fingerprints differ in all situations.
- **Fast path: no token differs, and in every situation but alone, again all 48 answers have other fingerprints.** The table of today would have shown 0 everywhere. That is why the scores need a column.
- **Together:** 6.9 to 7.8 tokens written per step over HTTP, although the tiny engine is far quicker than the real one.
- **The results files:** with the new fields, `gate` still passes for everything in `results/`.
- **Not tried:** the real model, a price, the judge's new rules as code, anything of vLLM.
