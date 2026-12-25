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
	Fresh  bool                 // it uses again what it calculated: a new server for each run
	Unsaid []string             // what this kind never says. Goes into Head.Unsaid
}

package record // every new field is left out of the file when empty, so the committed files keep their bytes (probe)

type Head     struct { /* as before */ Speaks string; Unsaid []string } // Kind.Name, Kind.Unsaid
type Server   struct { /* as before */ Broken string }                  // State.Broken
type Counters struct { /* as before */ Counted *Counted }
type Counted  struct { Asked, Rows int64 }                              // State.Questions and State.Rows
type Answer   struct { /* as before */ Scores []string; Start string }
type Kill     struct { /* as before */ Scores []string; Marked string } // of Received

type Price struct { // the third kind of file: WritePrice, ReadPrice
	Head
	Switch string       // the one argument that the fast rounds have more
	Rounds []PriceRound // 16
}
type PriceRound struct {
	Fast bool
	Run  Run // of "together"
}

package judge

const (
	NotSaid       Code = "not-said"       // the rule needs a number that this server does not give
	NoScores      Code = "no-scores"      // a fingerprint is missing or malformed, or one is there where none can be
	Contradiction Code = "contradiction"  // another token, and no other score at or before it
	OtherEngine   Code = "other-engine"   // a token with the mark of another start
	Uncounted     Code = "uncounted"      // more rows than the questions explain
	TooBusy       Code = "too-busy"       // the price
	WrongPath     Code = "wrong-path"     // the price: safe rounds differ, fast ones do not, or Broken says something else
)
type Row struct { /* as before */ Compared, OtherScores, ScoresFirst, ScoresLast int } // Compared: fingerprints. 0 when there are none
type Ratio struct{ Middle, Low, High float64 }
func (r Ratio) Tells() bool // 1 is not between Low and High
type Paths struct {
	Safe, Fast float64 // tokens a second, middle of eight rounds: the mean of the two middle ones
	Ratio      Ratio   // fast / safe, of eight pairs
	Code       Code
	Refused    string
}
func PathPrice(p record.Price) Paths
```

- `Changed` keeps its meaning: answers with another **token**. `OtherScores` counts answers with another **fingerprint**, and `ScoresFirst` and `ScoresLast` say where, as `First` and `Last` do.
- **`Unsaid`** may name `Cached` (in the counters, in every answer **and in every kill**), `Lost`, `Drafts`, `LargestStep`, `SharedMemory` and `Streams`. The file then holds 0 or false there, and this list says that it means nothing. The writer refuses
  another name, and anything but 0 or false in a field that is named.
- `Plan` gets `Kind client.Kind`. It is the only place where `situations` learns which server it has.

## Our engine behind `client`: package `own`

It uses `wire.Question`, `listen.ReadToken` and `listen.ReadState`, nothing else of the engine. Temperature 0, seed 0.

| Ours | From `/answer` and `/state` |
|---|---|
| `Ready` | `/state` answers |
| `Event`, one for each line | `Count` = position - tokens sent + 1. `Final` with the last line that was asked for. An error: a position out of order, two marks in one answer, a line too many or an answer that ends early |
| `Calls`, `Read`, `Written`, `Pushed`, `Start` | `steps`, `read`, `written`, `pushed`, `engine`. Here a call is a step |
| `Counted` | `questions`, `rows` |
| `Unsaid` | all six: `/state` has none of them |
| `Settings` | `Build`: the `program=` and `system=` words of `conditions`. `Info`: all of `conditions`. `Broken`. `complete` at once, no log is read |

## Rules for our engine

`judge` has one small table: for each `Speaks`, which rules hold and what `Unsaid` must be, word for word. A name it does not know refuses every row (`not-said`). **For `""` no rule, limit or word changes.**

**No file borrows half of the rules.** These are the new fields: `Head.Speaks`, `Head.Unsaid`, `Server.Broken`, `Counters.Counted`, `Answer.Scores`, `Answer.Start`, `Kill.Scores`, `Kill.Marked`. A file whose `Speaks` is empty and that has **any** of the others is refused as a whole, table and speed file
alike. A speed file with `Speaks` is refused too, and a price file with any other than `engine`. For `vllm`, all but `Speaks` and `Unsaid` are refused. Until the rules are there nobody may use the fields at all: from task 2 on `record` neither writes nor reads a file with one of them, whatever the server. The last
commit of J4b takes that away and puts these rules in its place, and `vllm` stays unknown until JV2.

**The frozen verdicts must see this.** They work on the text of a file, not on Go values. So today's judge can already be shown a file with `"Unsaid":["Cached","Drafts"]` or `"Speaks":"vllm"` in it: `record` does not read it, and the frozen verdict is "no row counts". Each new field is put, alone and in pairs, into honest
files and into spoiled ones, `Unsaid` also beside a cache that was used. Whatever J4a and J4b do, no row of those may count. A second test fills every field of a record and fails when its text has a key that is neither an old one nor in that list, so a field added later cannot be forgotten.
One pair is left out: `"Speaks":"vllm"` with exactly the `Unsaid` of vLLM, because from JV2 on that is an honest file of vLLM. JV2 refuses every other `Unsaid` in a file of vLLM, also a missing one, and has its own tests for it.

| Rule | For `engine` |
|---|---|
| stopped, missing, wrong-length, other-traffic, restarted, ownRun, noServer, newServer, not-alone, pushed-out, not-pushed-out, all rules of a kill | as for llama.cpp. `differing` also compares `Broken` |
| `no-scores` | every new token has one fingerprint of 16 small hex digits, the first half of a kill too |
| `other-engine` | `Answer.Start` = `Before.Start`, `Kill.Marked` = `Kill.Start` |
| asked | `Asked` grew by the number of answers, else `other-traffic` |
| **cached: decided by the sum, not by a counter** | `Before.Asked` and `Before.Rows` are 0: the engine is new. `Rows` grew by exactly `read + written - answers`. Fewer: `cached`. More: `uncounted`. The second half of a kill is a run of one answer |
| **the first half of a kill** | the engine dies before it can say its rows, so no sum covers it. Instead: the engine that is killed answered nothing in this file but, at most, one second half before (`Before.Start` of one other kill, which had to be new and to answer once). The first 16 tokens of that request with its answer are not those of this question with what arrived. Then there was no block to find. `Cached` stands in `Unsaid`. Traffic that is not in the file is not seen here, as for llama.cpp, and the note under the table says it |
| too little memory | nobody can say how many rows were found again, so: no two questions of the run, each with its answer behind it, have the same first 16 tokens, else `cached`. Then what is found again is the request's own. `again = rows - (read + written - answers)`, and `again / pushed` must be more than the longest question, as for llama.cpp. What was found again only lowers it |
| drafts | not said, taken on trust: the engine has none. A right guess would show only as more than one token of a request in a step |
| together | `written >= 2 * steps` and `steps >= length`. The steps are counted, so no largest step is needed. The table shows `written / steps`, "at least", because a step may only read |
| `contradiction` | in each answer the first other token stands at or after the first other fingerprint |
| the control | alone, again: 0 other tokens **and** 0 other fingerprints, else `control-changed` for all rows |

**The 16** is the size of a block. The file cannot say it, so a test pins it: the real engine is asked two questions with the same first 16 tokens, and two with the same first 15. 16 rows must be missing, then none.

**Why this is an addition.** The rule `cached` still refuses every token from a cache in the five situations, for every server. For our engine the sum decides it, and no counter has to be believed that says 0. Every file in
`results/` is judged as before. A file of another server cannot pass for one of `engine`: it lacks the counts, marks and fingerprints that are asked there. The one place to argue about is a request that finds its own blocks
again after a push-out. It stands in 5.md, and the review of J4a has to answer it.

**What the judge takes on trust:** the engine's own counts of steps and rows, which come from the same program. An engine that hides a shared row in both could pass. The stories of milestone 3 and `make together`, where every row of every step is written down, are the check of that. **The tool does not test shared blocks between questions.** Milestone 3 does, and the README says so.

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
- **256 blocks** are room for eight at once. **80** is a guess: with the tiny model 80 passed 3 of 3 tries, 72 passed 2, 56 none, 96 pushed nobody out (probe), and in the review it fit a slow engine that was played. The real one may need another. **It is chosen by push-outs and rows again, before anybody looks at the scores,** and then fixed in the gate.
- Exit codes as before: 0 every row or the price counts, whatever it says; 1 something is refused; 2 the tool could not run. So the fast table ends with 0 too. **It is the gate that asks for a difference.**
- The table for `engine` has two columns more, `scores changed` and `at`, a line that says which path, and below it: `Compared: a fingerprint of all scores for every new token.` For llama.cpp the text is, byte for byte, that of today. For vLLM it has one line more: `Only tokens are compared: scores can differ where tokens do not.`

## The price

| | |
|---|---|
| rounds | 16, S safe and F fast: `S F F S`, four times. Neighbours are a pair, so there are eight, and a slow drift hits both. **All with eight questions at once.** With four pairs two equal paths would look different in 1 of 8 runs (2 of 2^4), with eight in 1 of 128 |
| each round | a new engine, 8 warm-up questions, all 48 questions with 64 tokens. The warm-up asks the first 8, which are shorter than a block, so nothing is kept. The sum of the rows checks that |
| `too-busy` | the load before round 1 is 2 or more, or before a later round above threads + 2. **`threads` is the number behind `-threads` in `Head.Command`;** if it is not there exactly once, the price is refused with `no-settings`. The tool looks at the load before it starts anything, and ends with 2 then. The script waits up to 15 minutes for a load under 2 |
| `too-noisy` | highest / lowest above 1.2: of the eight ratios, **of the eight speeds of the safe path, or of the eight of the fast one.** A neighbour that starts in round 9 slows both paths alike: the ratios stay perfect, and the speeds that are printed would be of two different machines. One that costs less than that is not seen. Milestone 1 has 1.5, and our two paths may be only a tenth apart ([2.md](2.md)) |
| `wrong-path` | `Broken` is not "" in S or not "rule 1" in F; a fingerprint of an S round is not that of round 1; no fingerprint of an F round differs from it |
| together | `written >= 2 * steps`, as in the table |

Under the number stand these words, and a test holds them: *This is the price of one fixed order of the sums inside this engine, in plain Go. The fast path is wrong on purpose and not tuned. It does not say what the promise costs in a tuned engine. Reading the questions is in the time, and only written tokens are counted.*

**How often.** On GitHub one run, in the job that made the tables, and one more to compare. **That price is required.** On this Mac the same under the machine's lock, when it is quiet. If one counts, it is published; if not, the README says that the Mac's price is missing and why, and nothing else waits for it. The first that counts on a machine is its result. All
others, the refused ones with their reason, go to `docs/evidence/price/`.

**In the README,** a table with a column "what is compared": our two paths; llama.cpp normal against one token a step ([results/](../../results/README.md)); and what others published for GPUs, with links. No sum over the rows and no "x times cheaper than".

**The open choice of [2.md](2.md)** (vector instructions) stays with the owner. Nothing here needs it.

**Time, worked out.** Alone, 48 questions of 128 tokens are 7,736 rows. At about 30 rows a second, near what the [speed runs](../evidence/milestone-2-speed.txt) had after the first token on one thread, that is a bit over 4 minutes for a run. The safe table has the rows of about 14 such runs, the fast one of about 9: 60 and 37 minutes, and the starts. A round of the price has 4,664 rows, 16 of them take about 41 minutes, and the warm-ups 5 more.

## The gate

Folders `engine-mac` and `engine-runner`, each with `safe`, `fast` and `price` as `.json` and `.txt`. `gate milestone-5 DIR`:

1. The command, the questions, the lengths, the cuts, the memory and the model's sha256 are those above, and all files have one program and system. `safe` and `fast` have one processor too. The price names its own, which may be another.
2. **safe:** `Broken` is "", every row counts, `Changed` and `OtherScores` are 0 in every row.
3. **fast:** `Broken` is "rule 1", every row counts, `OtherScores` is above 0 in both "together" rows. What the others say is printed and not asked.
4. **price:** must be there and count in `engine-runner`. In `engine-mac` it may be missing, and the gate then prints that it is. If it is there it must count.
5. **From outside:** questions 1, 2, 3, 5, 6, 7 and 8 are also in the reference. Their first 64 tokens in the safe "alone" are those of `reference/tokens.json`, and on the Mac their fingerprints those of `reference/fingerprints.json`.

**vLLM.** `results/vllm-runner` is for a table in which **every** row counts: a table with a refused row is not a result, as in milestone 1. `gate evidence` asks that of it. A table with a refused row goes to `docs/evidence/vllm/`, and `gate shown docs/evidence/vllm` asks only whether it is shown as what it is:

- Each refused row stands in a list in the gate that was committed before the real run. **In that list only `not-said` is allowed as a reason.** Today it holds one row: too little memory.
- "Alone, again" counts. If it does not, that is a finding, written down in `docs/evidence/`, and this gate does not pass.
- Both tables, there and in `results/`, have the line that only tokens are compared.
- It ends with the words "not a result: N rows are refused". **It does not say that the milestone is reached. That is the owner's question in [5.md](5.md#one-more-server).**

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

**If it fails,** a small server of ours around OpenVINO GenAI is next, and gets a design of its own first.

## Planted mistakes

`fakeserver -speaks engine -lie NAME` speaks `/answer` and `/state`. All old lies that make sense there run too. New:

| Lie | Must give |
|---|---|
| none | 0 and 0 in every row, no refusal |
| `other-score` (one fingerprint, the token stays, when together) | 0 answers changed, 1 with other scores, at exactly that position |
| `same-scores` (another token with the old fingerprint) | `contradiction` |
| `no-scores`, `short-score` (15 digits) | `no-scores` |
| `other-mark` (one line with another mark) | the run is refused |
| `keeps-secretly` (one block shared in "alone") | `cached`, and with it every row |
| `works-twice` (one row more) | `uncounted` |
| `same-beginning` (the question of a kill begins as the request its engine answered before: two such questions) | killed refused: `cached` |
| `asked-too-often` | `other-traffic` |
| `says-safe` (the fast path under the name of the safe one) | the table counts and shows changed scores; the gate fails |

By plant: the judge takes a file without `Speaks` that has fingerprints; the new engine is not asked for; the 16 is 8; the gate does not ask for the difference; `OtherScores` is not in the control; a refused row prints a number; price with S and F exchanged, with load 2, with a ratio of 1.21, with all speeds from round 9 on 1.21 times lower, without `-threads`; each new field in a file of llama.cpp, in a table and in a speed file; a reason other than `not-said` in the list of the gate; the line about tokens gone from vLLM's table.

**The real engine, on every change:** `TestTinyEngine` in `cmd/sametokens` starts `cmd/engine` with the tiny model: 12 questions of at most 15 tokens, 240 tokens each, one cut after 8. Safe: 0 and 0. Fast: scores changed in both "together" rows. Without one of the two it proves nothing.
Why so early a cut: the tiny engine can have sent everything before the signal arrives. At 64 of 128 tokens that happened in 78 of 1,200 tries, at 8 of 240 in 1 of 1,200 (probe). **That is rare and not never,** and a test that sometimes fails is a bug. So for the killed row, and only there, the test takes two ends: it counts with the
right numbers, or it is refused with exactly `killed-too-late`. That a kill counts is held by the fake server, which waits before its last token.

## Tasks

The pull requests and their order are in [5.md](5.md#the-tasks). Each task is a commit of its own, so that it can be read alone. At most 4 GitHub jobs run at once: the workflow for our engine has one, the tables and then the price, because two jobs can get two processors and the gate wants one for `safe` and `fast`. If the tables count and the price is refused, a later job makes the price alone, on the processor it gets. The one for vLLM has one too. Both are started by hand.

| Task | Files | Proof |
|---|---|---|
| **J0** PRD | `docs/PRD.md`: the words [below](#proposal-for-the-prd) | Reading |
| **J1** Notebook | `docs/NOTEBOOK.md`: a heading, how it runs in two sentences, and empty tables: scores and answers changed in each row, safe and fast; how many times as fast; vLLM together. This design, `docs/evidence/` | Reading |
| **1** Client | `internal/client`, `internal/llama`, `internal/situations`, `cmd/sametokens`: llama.cpp behind the interface | Nothing else changes: every lie as before |
| **J2** Frozen verdicts | `internal/judge/frozen_test.go`, `testdata/frozen.txt`: the text of honest and spoiled tables and speed files from fixed seeds, 2,000 of them, the new fields among what is spoiled; for each the sha256 of its rows, or "no row counts". Made with the judge of today, **before** any other task touches `record` or `judge` | One limit moved by one: it fails. A judge that reads `Unsaid` in a file of llama.cpp: it fails. After this the file is never written again |
| **J3** Questions | `questions/48-apart.json`, `reference/reference.py` | One changed number; two questions with the same first 16 tokens |
| **2** Fields | `internal/record` | The committed files give the same bytes. Each new field is refused, for every server. Fuzz test |
| **3** Own | `internal/own` | Against `internal/serve` with the tiny model; the 16 is pinned here. Fuzz test |
| **J4a** Sums | `internal/judge/engine.go`, the table of kinds: rows, asked, new engine, kills, low memory, together, marks | Each rule just inside and just outside. Mutants. The frozen verdicts. `record` still refuses every such file |
| **J4b** Scores | `compare`, `Row`, `no-scores`, `contradiction`, the control; then the fields are let in, and refused where they do not belong | The same. Each new field in a file of llama.cpp |
| **J5** Fake | `internal/fake/engine.go`, `cmd/fakeserver` | The counts add up; each lie does what it says |
| **4** Table | `internal/table` | Saved rows give saved text; the old texts byte for byte |
| **5** Situations | `internal/situations`: `Kind.Fresh`: a new server for each "together" and each cut of "finished"; scores and marks copied. `-server`, `-also` | The honest fake gives the expected record |
| **J6** Price | `internal/judge/paths.go`, `record.Price` | Each limit, the order. Mutants |
| **6** Price, the run | `internal/situations/price.go`, `cmd/sametokens`, its words in `internal/table` | The order and the warm-up, seen from the fake's side. A busy machine: nothing starts |
| **J7** Lies | `cmd/sametokens`: the table above, `TestTinyEngine` | |
| **J8** Gate | `internal/gate`: a table of designs instead of constants for llama.cpp; `milestone-5`, `shown` | Each of the 5 points broken once. The gate of milestone 1 as before |
| **7** Scripts | `scripts/engine-tables.sh` with its test, `Makefile`, `engine-tables.yml` | With an engine played by the test: old files go first, exit codes stay |
| **8**, **9** Real runs | `results/engine-*`, `docs/evidence/price/` | The gate. One after the other, under the lock |
| **V1** vLLM | `internal/vllm`, saved replies of the real server | Fuzz test |
| **JV2** Its rules | the row `vllm` in the judge's table, its folders in the gate, the list of refusals | A refusal that is not in the list fails, and so does another reason in the list |
| **V3** Its run | `scripts/vllm-table.sh`, pinned with hashes, a workflow | The gate |
| **10**, **11** | `README.md`; `docs/milestones/5.md` after a fresh clone by an agent that knows only the README | The reviewer holds every number against the file or run it links to, and the fresh clone does it again. No script does |

- **J4a and J4b are the ones to read slowly.** The reviewer looks for a file of llama.cpp that is refused today and counts tomorrow, and for a run of our engine with a kept block that counts. J2 has to be merged before.
- **5.** For llama.cpp and vLLM the order and number of servers stay as they are.
- **8.** Results are not repeated to the owner before the notebook is filled in. A refused table is kept in `docs/evidence/` with its reason and made again. **A table that counts is never made again to get other numbers.**
- **V1 to V3** touch no file of ours but the list of kinds, the judge's table and the gate. Without them everything else can finish. If the trial is late, V1 and JV2 leave their pull requests and come later as two of their own.

## Proposal for the PRD

For J0, a pull request of its own. Nothing in it gets weaker. **Reason:** the words "together" and "pushed out" are written for llama.cpp's counters, and a server that counts its steps needs the same idea in its own numbers. **Not decided there:** whether a table of vLLM with a refused row is enough. The sentence of milestone 1, "A table with a refused row is not a result", stays as it is.

**1. Words, *Together*,** one sentence more at the end:
> A server that counts every step itself and never guesses ahead, as our engine does, needs no such estimate: requests per step are at least tokens written / steps, and the limit of two stays.

**2. Words, *Pushed out*,** at the end:
> Our engine does not count lost tokens. For it the tool counts the rows calculated more than once. A request may find some of its own blocks again, so that number can only be too low, and the same limit holds for it.

**3. Words, *Same scores*,** at the end:
> When a server gives a fingerprint of its scores for every token, `sametokens` compares them all and counts the answers with other scores in a column of its own. Where a server gives none, only tokens are compared. The table of vLLM has to say so. The tables of llama.cpp were made before and do not say it, so the README has to.

**4. How it will work, *The tool*,** a paragraph more:
> **Nothing from a cache.** No token may come from a cache. The tool refuses such a run, for every server. There is one exception, for our engine and with too little memory: a request that was pushed out may find blocks of its own again. That can only make the number of rows calculated again too low. Our engine keeps blocks on purpose, so it gets questions that share no block, and a new start for every run. Within the kills a new engine first finishes one answer and then begins the next: there the tool checks that the two share no block. That shared blocks change nothing is shown by milestone 3, not by the tool.

**5. Milestones, row 5, *You can see*:**
> The table of our engine on the safe path and on the fast one, the speed of both, and the tool's table for one more server

***Done when*,** the words of today and after them:
> The price is that of our own two paths, measured on an otherwise quiet machine with the load beside it, and the text says that the fast path is not a tuned engine.

**6. What exists already.** Each link was opened on 2026-12-25, and the numbers are from the pages themselves. For Detent and CoRun only the summary was read. We ran none of them.

New rows, before "**Engines that keep every bit**":

```
| **What the promise costs, on GPUs:** [LLM-42](https://arxiv.org/html/2601.17768v1) (Jan 2026) | SGLang's deterministic mode wrote 24 to 36% fewer tokens a second in its tests of whole answers, and 56% fewer when one request of 11 asked for it. LLM-42 checks and repairs instead | The price on a CPU, inside one small engine, with the runs beside it |
| [Detent](https://arxiv.org/abs/2611.10611) (Nov 2026) | Fixes only the few choices that depend on the group. 1.04 to 1.17 times the time per token of the standard settings, where the deterministic modes of vLLM and SGLang need 1.67 to 10.3 times | The same |
| [determinism-experiments](https://github.com/lokalniai/determinism-experiments) (Oct 2026) | vLLM and llama.cpp on GPUs with the same token numbers. With 2, 4 or 8 at once llama.cpp repeated its answer alone in 18 to 54% of the tries. vLLM's special mode always did with the one model it accepted, at [49, 86 and 173 tokens a second with 2, 4 and 8 at once instead of 156, 264 and 512](https://github.com/lokalniai/determinism-experiments/blob/HEAD/REPORT.md) | A CPU, low memory and a killed server. Its plan had restarts and the cache, and says those runs are not part of it |
| **vLLM on a CPU:** an [open request](https://github.com/vllm-project/vllm/issues/67696) (Nov 2026) | Its special mode does not start on a CPU. With a small model in 32-bit the scores of a request changed with its neighbours in 12 of 12 tries, on a Mac and on Linux. A prototype mends most of it | The tokens of our model, in the situations that its counters can show. Our table does not see its scores |
```

Added to rows that are there:

- **CoRun:** "Its summary says that kernels made for the promise cut the tokens a second by up to 74%."
- **The open pull request for Dynamo:** "One request alone took 2.1 times as long with vLLM's special setting and 1.5 times with SGLang's."
- **invariant:** its price, now only mentioned, in numbers: "2.2 times fewer tokens a second with 8 at once and 2.5 with 64."

"Does the stop rule apply?" one line more: "Milestone 5: no. Prices are published for GPUs and for one tiny model on a CPU. We found none for this model on a CPU, and no tool that does all five situations."

## Probes

2026-12-25, M1 Pro, load 15 to 50, throwaway code, tiny model. [Raw output](../evidence/milestone-5-probes.txt). Nothing about speed: the machine was busy.

- **The sum of the rows holds exactly,** in every run without a push-out, on both paths and for all 48 second halves of the kills: 0 over, 0 missing.
- **With `48.json` as it is** 32 rows are missing in every run without a push-out. So today's rule would refuse our engine there, and rightly.
- **Safe path:** 0 tokens and 0 fingerprints differ in all situations.
- **Fast path: no token differs, and in every situation but alone, again all 48 answers have other fingerprints.** The table of today would have shown 0 everywhere. That is why the scores need a column.
- **Together:** 6.9 to 7.8 tokens written per step over HTTP, although the tiny engine is far quicker than the real one.
- **The results files:** with the new fields, `gate` still passes for everything in `results/`.
- **The review** let the sum hold in 400 random runs with 2,138 push-outs, as its report says.
- **Not tried:** the real model, a price, the judge's new rules as code, anything of vLLM.
