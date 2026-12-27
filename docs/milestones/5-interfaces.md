# Milestone 5, for the builders

**This whole file gives results away. To guess first, use the [notebook](../NOTEBOOK.md) before you read on.** The owner decided on 2026-12-26 to make no predictions.

Goes with [5.md](5.md). What is not named here stays as in [1-interfaces.md](1-interfaces.md) and [4-interfaces.md](4-interfaces.md). Numbers marked (probe) are from
[milestone-5-probes.txt](../evidence/milestone-5-probes.txt): the real engine program with the tiny model, asked over HTTP. Those marked (trial) are from [milestone-5-vllm.txt](../evidence/milestone-5-vllm.txt): vLLM on two machines of GitHub. The engine has 2,997 of its 3,000 lines, so **no task changes a file that `scripts/check-size.sh` counts.**

## Shared types

```go
package client // what the tool asks of any server on this machine, and the one way to send it (from llama: no proxy, a connection for each request)

type Client interface {
	Ready(ctx context.Context) error // nil when it is ready; an error tells a starting server from a machine without a free port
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
	Block  int                  // V1: how many tokens one unit of {memory} holds: 0 for llama.cpp, which counts tokens, 16 for our engine, 32 for vLLM
	Kept   int                  // V1: blocks the server keeps back for itself: 1 for vLLM, else 0
	Limit  bool                 // V1: it takes {limit}: llama.cpp alone
	Steps  func(log io.Reader) (*record.Steps, error) // V1: adds up a log with a line for each step. nil for llama.cpp and our engine
}

package record // every new field is left out of the file when empty, so the committed files keep their bytes (probe)

type Head     struct { /* as before */ Speaks string; Unsaid []string } // Kind.Name, Kind.Unsaid
type Server   struct { /* as before */ Broken string }                  // State.Broken
type Counters struct { /* as before */ Counted *Counted }
type Counted  struct { Asked, Rows int64 }                              // State.Questions and State.Rows
type Answer   struct { /* as before */ Scores []string; Start string }
type Kill     struct { /* as before */ Scores []string; Marked string } // of Received

// With V1, for vLLM alone:
type Head     struct { /* and */ Features string }  // of the processor, from /proc/cpuinfo: which of avx2, avx512f, avx512_bf16, amx_tile and amx_bf16 it has
type Counters struct { /* and */ Steps *Steps }     // the log so far, read right after the counters
type Kill     struct { /* and */ First *FirstHalf } // of the server that is killed
type FirstHalf struct { Before, After Steps }       // its log before the question, and after its death
type Steps struct { // sums over all step lines since the start
	Lines, Odd           int64 // Odd: lines of another shape, "(dummy)", or not numbered 0, 1, 2 and so on
	Reads, Context, Next int64 // "context requests", "context tokens", "generation tokens"
}

type Price struct { // the third kind of file: WritePrice, ReadPrice
	Head
	Switch string       // the one argument that the fast rounds have more: exactly "-break-rule-1"
	Rounds []PriceRound // 16
}
type PriceRound struct {
	Fast bool
	Run  Run // of "together". Load is read before this round's engine starts
}

package judge

const (
	NotSaid       Code = "not-said"       // the rule needs a number that this server does not give
	NoScores      Code = "no-scores"      // a fingerprint is missing or malformed, or one is there where none can be
	Contradiction Code = "contradiction"  // another token chosen from the same scores
	OtherEngine   Code = "other-engine"   // a token with the mark of another start
	Uncounted     Code = "uncounted"      // more rows, or more tokens calculated, than the questions explain
	LogDiffers    Code = "log-differs"    // JV2: the lines of the steps do not add up to the counters
	TooBusy       Code = "too-busy"       // the price
	WrongPath     Code = "wrong-path"     // the price: safe rounds differ, fast ones do not, or Broken says something else
)
type Row struct { /* as before */ Compared, OtherScores, ScoresFirst, ScoresLast int } // Compared: fingerprints. 0 when there are none
type Ratio struct{ Middle, Low, High float64 }
func (r Ratio) Tells() bool // 1 is not between Low and High
type Paths struct {
	Safe, Fast float64 // tokens a second, middle of eight rounds: the mean of the two middle ones
	Ratio      Ratio   // fast / safe, of eight pairs
	SafePerStep, FastPerStep float64 // tokens written per step, middle of eight rounds
	Code       Code
	Refused    string
}
func PathPrice(p record.Price) Paths
```

- `Changed` keeps its meaning: answers with another **token**. `OtherScores` counts answers with another **fingerprint**, and `ScoresFirst` and `ScoresLast` say where, as `First` and `Last` do.
- **`Unsaid`** may name `Cached` (in the counters, in every answer **and in every kill**), with JV2 also `CachedEach` (in every answer and every kill, but not in the counters), `Lost`, `Drafts`, `LargestStep`, `SharedMemory` and `Streams`. The file then holds 0 or false there, and this list says that it means nothing. The writer refuses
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
| A missing or short fingerprint | `own` refuses the line, so through the tool the row is `stopped`. The judge's `no-scores` is reached by a file that somebody made or changed |
| `Settings` | `Build`: the `program=` and `system=` words of `conditions`. `Info`: all of `conditions`. `Broken`. `complete` at once, no log is read |

## Rules for our engine

`judge` has one small table: for each `Speaks`, which rules hold and what `Unsaid` must be, word for word. A name it does not know refuses every row (`not-said`). **For `""` no rule, limit or word changes.**

**No file borrows half of the rules.** These are the new fields: `Head.Speaks`, `Head.Unsaid`, `Server.Broken`, `Counters.Counted`, `Answer.Scores`, `Answer.Start`, `Kill.Scores`, `Kill.Marked`, and with V1 `Head.Features`, `Counters.Steps`, `Kill.First`. A file whose `Speaks` is empty and that has **any** of the others is refused as a whole, table and speed file
alike. A speed file with `Speaks` is refused too, and a price file with any other than `engine`. For `vllm`, all are refused but `Speaks`, `Unsaid` and the three of V1, and those three are refused for `engine`. A number in a field that `Unsaid` names refuses the run with `not-said`, and a kill that says it took tokens from a cache with `cached`. Until the rules are there nobody may use the fields at all: from task 2 on `record` neither writes nor reads a file with one of them, whatever the server. The last
commit of J4b takes that away and puts these rules in its place, and `vllm` stays unknown until JV2.

**The frozen verdicts must see this.** They work on the text of a file, not on Go values. So today's judge can already be shown a file with `"Unsaid":["Cached","Drafts"]` or `"Speaks":"vllm"` in it: `record` does not read it, and the frozen verdict is "no row counts". Each new field is put, alone and in pairs, into honest
files and into spoiled ones, `Unsaid` also beside a cache that was used. Whatever J4a and J4b do, no row of those may count. A second test fills every field of a record and fails when its text has a key that is neither an old one nor in that list, so a field added later cannot be forgotten.
One pair is left out: `"Speaks":"vllm"` with a list that has `Lost` and not `Cached`, because from JV2 on that can be an honest file of vLLM. JV2 refuses every `Unsaid` in a file of vLLM but the exact one, also a missing one, and has its own tests for it. The frozen file is not written again for V1's three fields: V1 adds them to the
list of the second test, and puts each, alone and in pairs, into files of llama.cpp and of our engine. None of those may count a row.

| Rule | For `engine` |
|---|---|
| stopped, missing, wrong-length, other-traffic, restarted, ownRun, noServer, newServer, not-alone, pushed-out, not-pushed-out, all rules of a kill | as for llama.cpp. `differing` also compares `Broken` |
| `no-scores` | every new token has one fingerprint of 16 small hex digits, the first half of a kill too |
| `other-engine` | `Answer.Start` = `Before.Start`, `Kill.Marked` = `Kill.Start` |
| the counts | both readings have them, or `not-said`. None is below 0 and none fell, or `restarted`. This comes before any sum, so a number far below 0 cannot wrap around to a good one |
| asked | `Asked` grew by the number of answers, else `other-traffic` |
| **cached: decided by the sum, not by a counter** | All six counters are 0 before the run (asked, rows, steps, read, written, pushed): the engine is new, or it is `cached`. After `pushed-out`: `Rows` grew by exactly `read + written - answers`. Fewer: `cached`. More: `uncounted`. The second half of a kill is a run of one answer |
| **the first half of a kill** | the engine dies before it can say its rows, so no sum covers it. Instead, **the mark of the killed engine may stand in its own first half and, whole, in one second half that came before, and nowhere else in the file:** not in a run, an answer, another first half, or a part of a second half. That earlier engine was new, was asked once, and its request is in the file whole. The first 16 tokens of that request with its answer are not those of this question with what arrived. Then there was no block to find. Anything else is `cached`. Traffic that is not in the file is not seen here, as for llama.cpp, and the note under the table says it |
| too little memory | nobody can say how many rows were found again, so: no two questions of the run, each with its answer behind it, have the same first 16 tokens, else `cached`. Then what is found again is the request's own. `again = rows - (read + written - answers)`, and `again / pushed` must be more than the longest question, as for llama.cpp. What was found again only lowers it. Without this exception our engine could not do this row at all, because it always looks for blocks it kept |
| drafts | not said, taken on trust: the engine has none. A right guess would show only as more than one token of a request in a step |
| together | `written >= 2 * steps` and `steps >= length`. The steps are counted, so no largest step is needed. The table shows `written / steps`, "at least", because a step may only read |
| `contradiction` | at temperature 0 the scores alone decide the token. So wherever a token is another, the fingerprint of that same place must be another too. For a kill the fingerprints that arrived before the cut count too; the places before the cut of "finished" have none. **It holds for the rounds of the price as well, the fast ones too** |
| the path | `Broken` of a server and the word `broken=` at the end of its conditions say the same, and both are words that our engine knows. `Build` and `Info` are not empty, and every word of `Build` stands in `Info`. Only a file from which both were taken reads as safe, and there the gate asks |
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

- `-server llama.cpp|engine|vllm`, llama.cpp when it is missing. With `engine` and `vllm` the flag `-limit` and the word `{limit}` are refused. `{memory}` is blocks: of 16 tokens for our engine, of 32 for vLLM as we start it. `-also FILE`, as often as needed: more files whose sha256 goes into the head, for a server whose files the command does not name.
- **256 blocks** are room for eight at once. **80** is a guess: with the tiny model 80 passed 3 of 3 tries, 72 passed 2, 56 none, 96 pushed nobody out (probe), and in the review it fit a slow engine that was played. The real one may need another. **80 is tried. Only a refusal with `not-pushed-out` or `pushed-too-early` changes it,** in a pull request of the judge, because the gate asks for the number. No score is needed for that: the code of the refusal says enough.
- Exit codes as before: 0 every row or the price counts, whatever it says; 1 something is refused; 2 the tool could not run. So the fast table ends with 0 too. **It is the gate that asks for a difference.**
- The table for `engine` has two columns more, `scores changed` and `at`, a line that says which path, and below it: `Compared: a fingerprint of all scores for every new token.` For llama.cpp the text is, byte for byte, that of today. For vLLM it has three lines more, [below](#what-the-table-says).

## The price

Two speeds of the same program with the same threads and questions, tokens written by all together divided by the time. The README puts it side by side with the others, and says of each what it compares.

| | |
|---|---|
| rounds | 16, S safe and F fast: `S F F S`, four times. Neighbours are a pair, so there are eight, and a slow drift hits both. **All with eight questions at once.** With four pairs two equal paths would look different in 1 of 8 runs (2 of 2^4), with eight in 1 of 128 |
| the servers | 16, and round i is on server i. Else rounds could change places |
| `Switch` | exactly `-break-rule-1`, and the command that both share does not hold it in any spelling. Else `wrong-path` |
| each round | a new engine, 8 warm-up questions, all 48 questions with 64 tokens. The warm-up asks the first 8, which are shorter than a block, so nothing is kept. The sum of the rows checks that. Every round had the same number of rows before it |
| `too-busy` | the load before round 1 is 2 or more, or before a later round above threads + 2. **It is read before the round's engine starts,** so our own warm-up is not in it. **`threads` is the number behind `-threads` in `Head.Command`;** if it is not there exactly once and in this spelling, the price is refused with `no-settings`. The tool looks at the load before it starts anything, and ends with 2 then. The script waits up to 15 minutes for a load under 2 |
| `too-noisy` | highest / lowest above 1.2: of the eight ratios, **of the eight speeds of the safe path, or of the eight of the fast one.** A neighbour that starts in round 9 slows both paths alike: the ratios stay perfect, and the speeds that are printed would be of two different machines. One that costs less than that is not seen. Milestone 1 has 1.5, and our two paths may be only a tenth apart ([2.md](2.md)) |
| `wrong-path` | `Broken` is not "" in S or not "rule 1" in F; a fingerprint of an S round is not that of round 1; no fingerprint of an F round differs from it |
| together | `written >= 2 * steps`, as in the table. **And the same company in all rounds:** tokens written per step, highest / lowest of the 16 at most 1.2, else `too-noisy`. With fewer requests in a step a token is dearer on either path, and the ratio would be the price of that. The table shows the middle of both paths. In a reviewer's model it is 7.55 to 7.78, however late requests join, so 1.2 leaves room ([probes](../evidence/milestone-5-probes.txt), 7, as he reported) |

**"No difference can be told"** stands there when 1 is not outside the eight ratios. It is a weak test, and how weak depends on the noise. In a reviewer's simulation of two equal paths, among the runs that count, the table wrongly told a difference in 1 of 128 at 2% noise and in 1 of 49 at 5%. One of our own gave 1 of 126 and 1 of 48, and at 5% only 34.9% of the runs counted at all ([probes](../evidence/milestone-5-probes.txt), 7). The limits let through the runs that look calm, and those tell a difference too easily.

Under the number stand these words, and a test holds them: *This is the price of one fixed order of the sums inside this engine, in plain Go. The fast path is wrong on purpose and not tuned. It does not say what the promise costs in a tuned engine. Reading the questions is in the time, and only written tokens are counted.*

**How often.** On GitHub one run, in the job that made the tables, and one more to compare. **That price is required.** On this Mac the same under the machine's lock, when it is quiet. If one counts, it is published; if not, the README says that the Mac's price is missing and why, and nothing else waits for it. The first that counts on a machine is its result. All
others, the refused ones with their reason, go to `docs/evidence/price/`.

**In the README,** a table with a column "what is compared": our two paths; llama.cpp normal against one token a step ([results/](../../results/README.md)); and what others published for GPUs, with links. No sum over the rows and no "x times cheaper than".

**The open choice of [2.md](2.md)** (vector instructions) stays with the owner. Nothing here needs it.

**Time, worked out.** Alone, 48 questions of 128 tokens are 7,736 rows. At about 30 rows a second, near what the [speed runs](../evidence/milestone-2-speed.txt) had after the first token on one thread, that is a bit over 4 minutes for a run. The safe table has the rows of about 14 such runs, the fast one of about 9: 60 and 37 minutes, and the starts. A round of the price has 4,664 rows, 16 of them take about 41 minutes, and the warm-ups 5 more.

## The gate

Folders `engine-mac` and `engine-runner`, each with `safe`, `fast` and `price` as `.json` and `.txt`. `gate milestone-5 DIR`:

1. The command, the questions, the lengths, the cuts, the memory and the model's sha256 are those above, and all files of a folder have one program and system, the two folders not: a Mac and a Linux machine run two builds. `safe` and `fast` have one processor too. The price names its own, which may be another.
2. **safe:** `Broken` is "", every row counts, `Changed` and `OtherScores` are 0 in every row.
3. **fast:** `Broken` is "rule 1", every row counts, `OtherScores` is above 0 in both "together" rows. What the others say is printed and not asked.
4. **price:** must be there and count in `engine-runner`. In `engine-mac` it may be missing, and the gate then prints that it is. If it is there it must count.
5. **From outside:** questions 1, 2, 3, 5, 6, 7 and 8 are also in the reference. Their first 64 tokens in the safe "alone" are those of `reference/tokens.json`, and on the Mac their fingerprints those of `reference/fingerprints.json`.

**vLLM** has a folder and a command of its own: `gate vllm results/vllm`, [below](#what-is-published-and-what-the-gate-asks).

## The second server

vLLM v0.36.0 on a CPU, Linux on amd64. It was tried on two machines of GitHub, and what it logged and counted there is in [milestone-5-vllm.txt](../evidence/milestone-5-vllm.txt). Settled after the trial and **before any answer of the 48 questions together was compared with alone.** What was known by then is in [Probes](#probes).

**Two tables, both with all 144 kills:** `--dtype float32`, and `--dtype auto`, which is what vLLM takes when nobody says anything. For our model that is bfloat16. Whatever the numbers in them are, both are published.

- float32 is the one to hold beside our engine. Not number against number: our engine gets three shorter questions, and other memory. For llama.cpp [results/](../../results/README.md) has F16 and Q8_0 and **no table in F32,** so the README may not say that the two were compared in the same format.
- The two tables can come from two kinds of processor. bfloat16 then even takes [other code](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/attention/backends/cpu_attn.py#L552): with AMX on one of the machines of the trial, without on the other. So a difference between the two tables is not one of the format alone, and the text may not say it is.

### Starting it

```
sametokens run -server vllm -questions questions/48.json -cuts 32,64,96 -memory 128 -low-memory 29 -start-limit 1h -also WHEELS -also model.safetensors -o results/vllm/float32.json -- \
  python -m vllm.entrypoints.cli.main serve MODEL --host 127.0.0.1 --port {port} --served-model-name m --dtype float32 --seed 0 \
  --no-enable-prefix-caching --enable-logging-iteration-details --max-num-batched-tokens 2048 --no-async-scheduling \
  --block-size 32 --max-model-len 256 --num-gpu-blocks-override {memory}
```

- **Little memory: 29 blocks of 32 tokens.** Chosen by push-outs and lost tokens alone: 27 push-outs in all six runs, 104.2 to 108.3 tokens lost in each, and the longest question has 74. 25 blocks pass too, 21 and fewer do not (trial).
- **Enough memory: 128 blocks,** 4,096 tokens, as many as llama.cpp gets. Eight requests of at most 202 tokens need 56, and vLLM keeps one back. **128 blocks of 32 were not tried:** the trial used its own size, 128 tokens. If somebody is pushed out there, the rows are refused.
- **A step may take 2,048 tokens.** Eight requests can never need more than 8 x 202, so every read is done in one piece. The sums below need that. The flag is given although 2,048 is the default, because only then is it in the log.
- **One step is finished before the next is planned.** The sums need that too: a step planned ahead would be in the log before its token is known, and a push-out could throw it away. On a CPU vLLM [turns planning ahead off](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/platforms/cpu.py#L363) by itself and says nothing. With `--no-async-scheduling` the log says `'async_scheduling': False` in the line `non-default args`, and the judge can ask for it. The trial did not give this flag; the rehearsal does.
- **Nothing leaves the machine:** `VLLM_NO_USAGE_STATS=1 DO_NOT_TRACK=1 HF_HUB_OFFLINE=1 HF_HUB_DISABLE_TELEMETRY=1 VLLM_HOST_IP=127.0.0.1`, and `--host 127.0.0.1`. Also `VLLM_CPU_KVCACHE_SPACE=1`, without which it can ask for more memory than there is, and `ulimit -c 0`, because a crash can leave gigabytes. The script sets them. The results file does not hold them, so the gate cannot ask for them.

### What it says (V1)

| Ours | vLLM |
|---|---|
| `Ready` | `/health` |
| `Ask`, `Stream` | `/v1/completions`: `prompt` as numbers, `max_tokens`, `temperature` 0, `ignore_eos`, `return_token_ids`, and for a stream `"stream_options":{"include_usage":true,"continuous_usage_stats":true}`. `Count` is `completion_tokens` of the event, the server's own. Another `prompt_tokens` than we sent is an error. An answer ends with `[DONE]` |
| `Calls` | `iteration_tokens_total_count`: [one entry](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/metrics/loggers.py#L1287) for each step that gave a token |
| `Read`, `Written`, `Pushed` | `prompt_tokens_total`, `generation_tokens_total`, [`num_preemptions_total`](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/metrics/loggers.py#L753) |
| `Cached`, in the counters only | [`prompt_tokens_cached_total`](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/metrics/loggers.py#L787) + `prefix_cache_queries_total`. The second must be 0 too: a cache that is off is never asked |
| `Start` | `process_start_time_seconds`, of the process that answers |
| `Steps` | the sums over the [lines](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/metrics/loggers.py#L193) `Iteration(N): ...` |
| `Unsaid` | `CachedEach`, `Lost`, `Drafts`, `LargestStep`, `SharedMemory`, `Streams`, in this order |
| `Settings` | from the line `Initializing a V1 LLM engine (v0.36.0) with config:`. `Build`: `vLLM v0.36.0`. `Info`: `dtype`, `max_seq_len`, `seed`, `enable_prefix_caching` and `speculative_config` as they stand there, and `max_num_batched_tokens` and `async_scheduling` from the line `non-default args`. One of them missing when the server is ready: it is left out, and the judge says `no-settings`, so nothing waits for a line that never comes. The tool asks for every flag of the command above before it starts anything |

**When the log is read.** After the counters, by the same call in `situations`. The trial found both complete 4 to 8 ms after the last answer. If the log has fewer lines than `Calls`, it is read again until it has them or `AnswerLimit` is over. What is there then goes into the file, and the run or the kill gets a `Problem` that says so. After one wait to that limit every later reading waits 2 s at most, so that a log without lines cannot cost a day, and says so in the same way. Whether the lines that are there add up is for the judge to decide, not for the reader. A last line without its end is not a line yet.

**What `checkStart` in `cmd/sametokens` asks,** before anything starts. Today it knows llama.cpp and our engine by name. V1 lets it ask the kind:

| | llama.cpp | our engine | vLLM |
|---|---|---|---|
| places in the command | `{port}`, `{memory}`, `{limit}` | `{port}`, `{memory}`; `{limit}` and `-limit` are refused | as our engine |
| `-memory` holds the longest question with its answer | in tokens | in blocks of 16 | in blocks of 32, after one is kept back |
| `-low-memory` | not below `-limit` | no check today | holds one such request too, or the server could never finish it |
| `-also` | may be missing | may be missing | at least one: the command names no file, only a folder |

Two or more questions, and `-at-once` of 2 or more, are asked of all three. For llama.cpp every sentence stays as it is.

**No processor feature is in the log.** `Head.Features` comes from Linux. It says what the processor has, not what vLLM took. The script writes down beside the table what torch and vLLM answer when asked.

### The tokens lost, and a log that cannot be believed (JV2)

No counter has them: when a request is read again, vLLM [leaves it out](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/core/sched/scheduler.py#L1418) of its counts. The lines of the log have them. So the judge works them out, and no client may write them into `Lost`. A log is only a text. So each sum is held against counters that are made elsewhere: a line says [what the scheduler planned](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/engine/core.py#L619), the counters add up what came out. **They are still two pages of one program,** not two witnesses.

All are growth between the two readings of a run, but the first. `answers` is how many we asked for.

| Check | Rule | What it finds | Code |
|---|---|---|---|
| **every step has its line** | since the start, at both readings: `Lines == Calls`, `Odd == 0`. No sums at all in the file is the same refusal | a line that is missing, doubled, cut off, or of another server | `log-differs` |
| **nobody else asked** | `Read` = tokens sent, `Written` = tokens received, as for llama.cpp | other traffic | `other-traffic` |
| **every read is explained** | `Reads == answers + pushed` | a push-out without its second read, or a read of somebody else | `log-differs` |
| **every token has its place** | `Written == Reads + Next`: a read gives one token, and every later step of a request one | lines of other work, a step not logged | `log-differs` |
| **nobody pushed out: exact** | `Context == Read`. Less is a token nobody calculated, more is one nobody can explain | a cache; a changed line | `cached`, `uncounted` |
| **pushed out** | `lost = Context - Read - pushed`, and `lost / pushed` is more than the longest question. A request that is read again calculates one token it had not calculated before: the last one, which had only been chosen | nobody had begun an answer | `pushed-too-early`. `Context` below `Read` is `cached` here too |
| **not more than there was** | `lost <= pushed * (longest question + length)` | context tokens that cannot be these requests' | `uncounted` |

Tried as a throwaway script on the 48 batches of the trial, from both processors, with 1,939 push-outs: the first four hold in all, the fifth in the 10 without a push-out, and the last two in all with 25, 29 and 33 blocks. With fewer blocks the sixth refuses, as it should. With one of the numbers wrong by 1, all were refused but those with wrong context tokens and too little memory (trial, 2). `lost` is the same number as `Context + Next - (Read + Written - answers)`.

**After a push-out no counter checks the context tokens.** The other numbers of a line are tied to counters, this one only to a limit. So this row rests on the log. The PRD asked for counters, and [the owner said yes](#the-owners-yes) to the log for this one number.

**Taken on trust:** with too little memory, every number of lost tokens between the two limits passes, and what the program hides in its lines and its counters alike. **That is not little:** in the six batches of the trial with 29 blocks and 27 push-outs, 814 to 926 context tokens fewer, or 2,529 to 2,641 more, would still count. So a wrong log can make that row count although nobody had begun an answer. It cannot change how many answers differ.

**The other rules** are those of llama.cpp, with these in place of what `Unsaid` takes away:

- **Cache.** The log must say `enable_prefix_caching=False`, else `cached`. This is needed: after a push-out both cache counters are silent, because vLLM books such a request [apart](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/metrics/stats.py#L148) and shows it nowhere. With `False` the cache [is not looked into](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/core/kv_cache_manager.py#L344). `Cached` is 0 in the counters too. There is no exception as for our engine.
- **Drafts.** The log must say `speculative_config=None`, else `drafts`.
- **Together.** Every step is counted and nobody guesses ahead, so the PRD's words for a server that counts its steps hold: `written >= 2 * Calls` and `Calls >= length`.
- **`no-settings`:** no `Build`, no `Features`, a word missing in `Info`, another `max_num_batched_tokens` than 2048, or another `async_scheduling` than `False`.
- **The first half of a kill.** The log outlives the server. `First.Before` is read before the question is sent, `First.After` after the death. **`First.Before` must be known from the file:** it equals `After.Steps` of the second half that this server answered before, or is all zeros when the file has none with its start mark. Else something was asked in between, or the reading is made up: `log-differs`. That second half must count itself: a kill that was refused vouches for nothing. In no other place of the file may the mark stand. Between `Before` and `After`: one read, `Context` exactly the length of the question (less: `cached`, more: `uncounted`), `Next == Lines - 1`, and at least as many lines as tokens arrived. That is safe to ask: vLLM puts a token into the queue of its request and [writes the line](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/engine/async_llm.py#L975) before any other task of that process can run, so no token leaves without its line. In the trial all three first halves fit, with a line for each of the 64 tokens.

### The owner's yes

The PRD said that the server's **counters** must show the tokens lost. vLLM's do not, its log does. To count such a row is to accept more than before, and by [CLAUDE.md](../../CLAUDE.md) that is the owner's to decide. **The owner said yes on 2026-12-26,** before the rules for vLLM were built: [decision 6](../PRD.md#decisions). So they are built with it, and no table is published twice.

It holds for one number of one server. In the judge's table of kinds the entry `low` of `vllm` alone names the rules for `lost`. A kind that does not give `Lost` and has no such entry is refused with `not-said`: a test holds that with a made-up kind.

### What the table says

**"Sent together, calculated apart" cannot be made here.** One token a step starts only [with one request at a time](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/config/scheduler.py#L476). Eight clients then wait in a line outside, with 1.0 request in a step (trial). The PRD wants evidence that the requests were there at the same time. There is none, because they were not. So **no such run is made, no such row is printed,** and a file made that way is refused as `no-settings`, because its log says 1 and not 2048. It is not one of the five situations, so no row of the table is missing. But without it the table shows **that** answers change, not that sharing a step is why. Three lines stand under every table of vLLM, and a test holds them:

> Only tokens are compared: scores can differ where tokens do not.
> "Sent together, calculated apart" is not here: with one token a step this server takes one request at a time.
> How many tokens a push-out lost comes from this server's log alone: no counter checks that number.

Two lines of llama.cpp's text would be untrue here. The note under the killed rows says that the first half rests on the log alone, and in place of "Largest step" the head has `Settings:` with the words of `Info`: with `--dtype auto` only the log says what was taken.

### What is published, and what the gate asks

The PRD: "A table with a refused row is not a result." That stays, for both tables. **There is no list of refusals that are allowed, and no `gate shown`.**

- **A table in which every row counts** goes to `results/vllm/`, `float32` or `auto`, as `.json` and `.txt`, whatever it says. The first that counts is the result. It is not made again: not for other numbers, and not for another processor.
- **A table with a refused row** goes to `docs/evidence/vllm/` with its reason and **stays there,** also when a later one counts.
- **It is made again only after a named fault was found and mended:** one of ours, or of the machine. The commit that adds the new table names the fault and the change that mended it. **That it was refused is no reason.** `control-changed` above all: to try until alone happens to repeat itself would be to choose the nicer half. If no fault is found, the refusal is the finding.
- **A run that ends without a table** (a time limit, a stop, exit code 2) is treated as a refused one: its reason is written down, it is counted, and it is repeated only after the fault was mended. A stop by us is never a reason for a second run, and a time limit needs its cause mended. The one fault that nobody can mend is a machine that GitHub lost: GitHub's own message says so, and it is quoted.
- **The README says how many tables were refused and why,** beside the ones that count.
- vLLM's two tables come from two machines anyway, so only the one that was refused is made again. The workflow can make one alone.

`gate vllm results/vllm`:

1. **Both** tables are there. One without the other fails, and the gate says which is missing. Else the one that looks better could stand alone.
2. The command, the questions, the lengths, the three cuts, 128 and 29 blocks, and the sha256 of the model and the three wheels are those that the script pins.
3. `Info` says `dtype=torch.float32` in one and `dtype=torch.bfloat16` in the other. `Features` is there. The two processors may differ. The gate prints both.
4. Every row counts. **It asks for no number,** also not for a 0 in float32, and prints "N of 48" for each row beside the processor.
5. Each `.txt` is what `sametokens show` makes of its `.json`, with the three lines.

If one of the two can never count, for example because `auto` does not repeat itself alone on that machine, **`gate vllm` stays red.** That is a finding for `docs/evidence/` and the owner, and the milestone stays open. What it then asks for is a change of this page, not something the gate gets round by itself.

**When the gates get into `make gate`,** and with it into every pull request: each right after its results are on `main`, in a pull request of the judge with nothing else in it. Before that they would stop all other work for results that are not made yet. The pull request with the results shows what its gate said, run by hand. If a table of vLLM never counts, `gate vllm` is not put there, and other work goes on.

**Not seen by any check:** a run that was made and not told about, and whether a named fault was the real one. So the README links the list of all runs of the workflow, not only the two.

### Its run (V3)

- **Two jobs in one workflow, one after the other,** by hand, on `ubuntu-24.04`. The second starts whatever the first says. Each takes the processor it gets. Worked out from the trial's times: about 111 minutes for float32 with 144 kills, less for `auto`, so 240 minutes is the limit of each. `auto` has 350 since the fault below. Worked out for the slow processor named there, from [a rehearsal of `auto` on one](https://github.com/abd-ulbasit/same-tokens/actions/runs/52040331445) with the mended script: 39 minutes until the first server was ready, 97 seconds for each kill with its start, so 233 minutes for 144, 6 minutes for the four other starts, and at most 38 for the other rows, which is six times what eight questions took. That is 316 minutes at most. Should a run reach the limit all the same, it left no table and is treated as refused, and this page changes before the next one.
- **The first `auto` table was refused, and this is the fault** ([run 52017959120](https://github.com/abd-ulbasit/same-tokens/actions/runs/52017959120), AMD EPYC 7763). The server was not ready within the tool's 5 minutes, five times, so no question was asked. At its first start vLLM compiles small programs for the processor and [keeps them](https://github.com/triton-lang/triton-cpu/blob/v3.8.0/python/triton/runtime/cache.py) for the later ones. On this processor, which has no AVX-512, one of them takes about half an hour in bfloat16: [the one that finds the rank of a token](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/v1/worker/gpu/sample/logprob.py#L184). Left alone, the server was ready after 2,188 and 2,182 seconds on two such machines ([one](https://github.com/abd-ulbasit/same-tokens/actions/runs/52035529655), [two](https://github.com/abd-ulbasit/same-tokens/actions/runs/52035563255)), and after 95 on [one with AVX-512 and no instructions for bfloat16](https://github.com/abd-ulbasit/same-tokens/actions/runs/52035552976). Stopped after 5 minutes, it had kept nothing of that program, and each start began it again. **So the script gives a start one hour.** That is patience and no rule: how long a start took decides nothing in a table. Every processor stays allowed. It costs something when a server hangs at every start. The tool stops trying after five such starts: about five hours now, and 25 minutes before. That fits into the 350 minutes of `auto`, which then still ends with a refused table. It does not fit into the 240 of `float32` and of the rehearsal: those would end without one, and the rehearsal without a word of why.
- **Pinned:** the wheels of vLLM, triton and torch and the model by sha256 (trial, 7), all other packages by version and sha256 in a lock file, installed with `--require-hashes`. The trial had the versions, 150 of them, and not the hashes. **An install that way was not tried,** and no processor without instructions for bfloat16. `g++` and `libnuma1` come with the machine, and their versions are written down.
- **A rehearsal first, in a job of its own.** Everything that was not tried is tried there, in both formats: all situations, the three cuts, 128 and 29 blocks of 32, `--no-async-scheduling`, kills with bfloat16, and the install with a sha256 for every package. It takes the last eight questions of `48.json`, which are long enough to push each other out: 24 kills for each format, about 15 minutes of kills at the 37 seconds that one took in the trial. **It keeps no answers and no number of changed answers:** for each row `counts` or the code of its refusal, the times, the bytes and entries of `/dev/shm` before and after, and the distinct words of what stopped a run or a kill. Those words are there because a rehearsal of 34 minutes left the one word `stopped` (run 51921548274). They hold no count of changed answers. They can quote a piece of a server's reply. Such a piece is shown only when it is plainly a refusal: it holds `"error"` and no field of an answer. The script deletes the results file and never prints the table. A test of the script gives it a table with planted numbers and looks for them in what is left. What the rehearsal finds may mend a fault, and change nothing else. With eight questions other rows can be refused than with 48. The 29 blocks stay.
- **`/dev/shm` gets 3 entries with each kill** that nobody removes, about 430 in a table. The size is not known. vLLM [looks for room](https://github.com/vllm-project/vllm/blob/v0.36.0/vllm/distributed/device_communicators/shm_broadcast.py#L245) before it makes one, and does not start without it. So a full `/dev/shm` ends as `stopped` and not as a wrong number, but after an hour of work. If by the rehearsal 144 kills would take more than half of what is free, this page is changed first. While a server runs, nothing is deleted there: its own entries look the same.
- **On a Mac** `make second-server` says that it needs Linux on amd64, and ends with 2. The wheel for a Mac starts, but bfloat16 crashes on the M1 Pro (trial, 8).

**Processes, not a container.** In a container without a first process that collects them, killed children stay as zombies, and the group never looks gone.

## Planted mistakes

`fakeserver -speaks engine -lie NAME` speaks `/answer` and `/state`. The old lies run too, but for those that make no sense there and are refused: `same-text`, `other-text`, `traffic-in-first-half`, `late-log`, `splits-after-count`, `no-shared-memory`, `claims-busy`, `uses-cache`, `drafts`. **"By file"** means that `own` stops it before the judge can: the tool's row is `stopped`, and the code comes only from a file. New:

| Lie | Must give |
|---|---|
| none | 0 and 0 in every row, no refusal |
| `other-score` (one fingerprint, the token stays, when together) | 0 answers changed, 1 with other scores, at exactly that position |
| `same-scores` (another token with the old fingerprint) | `contradiction` |
| `no-scores`, `short-score` (15 digits) | through the tool `stopped`. By file `no-scores` |
| `other-mark` (one line with another mark), `short`, `long`, `loses-stream-token` | through the tool `stopped`. By file: a mark `other-engine`, a length `wrong-length` |
| `wrong-in-stream` (only the first half of a kill is spoiled: another token and another fingerprint from position 8 on) | the killed row counts and shows both, at 8. All other rows 0. The fake spoils every second kill, 1 of 3 for one question: it knows a kill by what the engine was asked before, and the first one was asked nothing, while after a spoiled kill it is asked to go on from a wrong token and does not take that for a continuation |
| `keeps-secretly` (one block shared in "alone") | `cached`, and with it every row |
| `works-twice` (one row more) | `uncounted` |
| `same-beginning` (no lie of the server: a question file in which the question of a kill begins as the request its engine answered before) | killed refused: `cached`. "Too little memory" is refused with `cached` too: a request that was pushed out may find blocks again there, so no two may begin alike |
| `asked-too-often` | `other-traffic` |
| `no-settings` (a word missing in what the engine says of itself), `dies-early` | through the tool `stopped`, `dies-early` in "alone" already |
| `says-safe` (the fast path under the name of the safe one) | the table counts and shows changed scores; the gate fails |

By plant: the judge takes a file without `Speaks` that has fingerprints; the new engine is not asked for; the 16 is 8; the gate does not ask for the difference; `OtherScores` is not in the control; a refused row prints a number; the mark of a killed engine in one place more; one of the six counters above 0 before a run; rows below 0; price with S and F exchanged, with two servers exchanged, with another `Switch`, with the switch in the command, with 1.21 times the tokens per step in one round, with a fast round that contradicts itself, with load 2, with a ratio of 1.21, with all speeds from round 9 on 1.21 times lower, without `-threads`; each new field in a file of llama.cpp, in a table and in a speed file; one of the lines gone from under vLLM's table.

**For vLLM,** by `fakeserver -speaks vllm -lie NAME`, which writes a log too, or by file:

| Lie | Must give |
|---|---|
| none, with the rules for `lost` in the table | every row counts, 0 changed |
| `log-lacks-a-line` | through the tool `stopped`: the reader waits and says so. By file `log-differs` |
| `log-has-a-line-twice`, `log-line-of-another-server` | `log-differs` |
| `hides-a-read` (a push-out is counted, its second read is not in the log), `pushes-in-secret` (the other way round) | `log-differs` |
| `reads-more` (a line with 50 more context tokens), nobody pushed out | `uncounted` |
| the same with too little memory, 5,000 more in all | `uncounted`. **50 more there pass:** see "taken on trust" |
| `asked-before-the-kill` (one question that nobody sent, asked when the server starts: the fake cannot see when a second half is over), or `First.Before` changed by 1 | `log-differs`. Through the command the lie shows only the half of the rule where `First.Before` must be all zeros. The other half, that it equals `After.Steps` of the earlier second half, is shown by a changed file |
| `plans-ahead` (the log does not say `'async_scheduling': False`) | `no-settings` |
| a made-up kind that does not give `Lost` and has no rules for it (by file) | "too little memory" refused with `not-said`, all other rows count |
| `uses-cache` (the first tokens of a question are not read) | `cached`; in the first half of a kill too |
| `cache-on` (the log says `enable_prefix_caching=True`, and all numbers are 0) | `cached` |
| `drafts` (`speculative_config` is not `None`) | `drafts` |
| `one-token` (its log is that of `--max-num-batched-tokens 1 --max-num-seqs 1`) | `no-settings`. By file, with 2048 in the log: `not-together`. Never the row "sent together, calculated apart" |
| `other-format` (`auto` gives float32) | the table counts, the gate fails |

**The real engine, on every change:** `TestTinyEngine` in `cmd/sametokens` starts `cmd/engine` with the tiny model: 12 questions of at most 15 tokens, 240 tokens each, one cut after 8. Safe: 0 and 0. Fast: scores changed in both "together" rows. Without one of the two it proves nothing.
Why so early a cut: the tiny engine can have sent everything before the signal arrives. At 64 of 128 tokens that happened in 78 of 1,200 tries, at 8 of 240 in 1 of 1,200 (probe). **That is rare and not never,** and a test that sometimes fails is a bug. So for the killed row, and only there, the test takes two ends: it counts with the
right numbers, or it is refused with exactly `killed-too-late`. That a kill counts is held by the fake server, which waits before its last token.

## More ways to pass while being wrong

The main ones are in [5.md](5.md#how-this-could-pass-while-being-wrong). These belong to the same list:

| Way | What catches it |
|---|---|
| A fingerprint is missing or malformed, and nobody notices | An engine's file needs one for every token. One missing refuses the row |
| The engine always sends the same fingerprint | The fast path must differ. Another token with the same scores refuses the row |
| The "safe" table was made on the fast path, or the other way round | `/state` says which path the sums take. The file and the table say it too, and the gate asks |
| The fast path is "caught" because something else broke | Alone twice must be the same there too, and every row must count |
| The fake server and the judge have the same mistake | The tool also runs against the real engine with the tiny model, on every change |
| One path is slower because fewer requests shared its steps | Tokens per step may differ by a fifth at most, and are shown |
| Two equal paths look different by chance | In 1 of 126 runs that count at 2% noise, in 1 of 48 at 5%. Said here, not caught |
| Readers take it for the price of a tuned engine | The words under the number |
| A number in the README is old or wrong | The reviewer and the fresh clone hold each one against its run. **No program does** |

## Tasks

The pull requests and their order are in [5.md](5.md#the-tasks). They are few because the owner asked for it: each costs the shared machines about half an hour. Each task is a commit of its own, so that it can be read alone. At most 4 GitHub jobs run at once: the workflow for our engine has one, the tables and then the price, because two jobs can get two processors and the gate wants one for `safe` and `fast`. If the tables count and the price is refused, a later job makes the price alone, on the processor it gets. The one for vLLM has two, one after the other. Both are started by hand.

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
| **J8** Gate | `internal/gate`: a table of designs instead of constants for llama.cpp; `milestone-5` | Each of the 5 points broken once. The gate of milestone 1 as before |
| **7** Scripts | `scripts/engine-tables.sh` with its test, `Makefile`, `engine-tables.yml` | With an engine played by the test: old files go first, exit codes stay |
| **8**, **9** Real runs | `results/engine-*`, `docs/evidence/price/` | The gate. One after the other, under the lock |
| **V1** vLLM | `internal/vllm`; the three new fields in `internal/record`, still refused for everybody; `Kind.Block`, `Kept`, `Limit` and `Steps`; when the log is read, in `internal/situations`; `Features`; **`cmd/sametokens`:** `-server vllm`, and `checkStart` asks the kind, see [above](#what-it-says-v1). Saved replies, `/metrics` and logs of the real server, from the trial and one short run for the replies that it did not keep | Fuzz tests for the replies and for the log. A log cut at every byte: never a wrong sum, only fewer lines. The new fields in files of others: no row counts. `checkStart` for each kind just inside and just outside, and for llama.cpp the old tests unchanged |
| **JV2** Its rules | `fakeserver -speaks vllm`; the row `vllm` in the judge's table, with the rules for `lost`; its three lines in `internal/table`; `gate vllm` | Each check of the table above just inside and just outside. Mutants. The lies. The numbers of the trial's 48 batches give what the script gave, and with any one of them changed by 1 they are refused, but for `Context` with too little memory. Each of the 5 points of the gate broken once. The frozen verdicts |
| **V3** Its run | `scripts/vllm-table.sh` with its test, the lock file, a workflow; the rehearsal; then the two tables | `gate vllm` green on both tables. A wheel with one changed byte: the script stops |
| **10**, **11** | `README.md`; `docs/milestones/5.md` after a fresh clone by an agent that knows only the README | The reviewer holds every number against the file or run it links to, and the fresh clone does it again. No script does |

- **J4a and J4b are the ones to read slowly.** The reviewer looks for a file of llama.cpp that is refused today and counts tomorrow, and for a run of our engine with a kept block that counts. J2 has to be merged before.
- **5.** For llama.cpp and vLLM the order and number of servers stay as they are.
- **8.** Our engine's tables follow [the rules for vLLM's](#what-is-published-and-what-the-gate-asks): no second try without a named fault. A safe table refused with `control-changed` or `contradiction` is the finding of this milestone, not a reason to try again. **`safe` and `fast` count only as a pair, made by one call on one machine:** the script copies both or none, so a pair in which one is refused is made again as a pair, and stays in `docs/evidence/` whole. The README gives the numbers of the half that would have counted, so that no number leaves with its refused partner.
- **V1 to V3** change no rule for another server. In JV2 the one to read slowly is `lost`: the reviewer looks for a log that is wrong and passes with too little memory.

## Proposal for the PRD

**1 to 6 are merged** ([pull request 172](https://github.com/abd-ulbasit/same-tokens/pull/172)). **7 is merged too** ([pull request 177](https://github.com/abd-ulbasit/same-tokens/pull/177)): the owner said yes on 2026-12-26. The words that hold are those in the PRD, below is what was proposed.

For J0: 1 to 6 make nothing weaker. **7 widens what is accepted.** **Reason for 1 to 6:** the words "together" and "pushed out" are written for llama.cpp's counters, and a server that counts its steps needs the same idea in its own numbers. The sentence of milestone 1, "A table with a refused row is not a result", stays as it is, and holds for vLLM.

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

**7. Words, *Pushed out*,** once more at the end. **This widens what the tool accepts.** Before it, the server's *counters* had to show the tokens lost per push, and vLLM has no such counter:
> vLLM does not count lost tokens either. It logs for each step how many tokens it read and wrote. The tool adds these lines up, refuses the run when they do not fit the server's counters, and the same limit holds. After a push-out no counter checks the tokens that were read again, and a table that uses this says so.

**What speaks against it:** after a push-out no counter checks the context tokens of a line, and lost tokens are made of just those. The number of push-outs, the reads and the tokens written are checked. So a log that is wrong in this one number could make the row count although nobody had begun an answer. **What speaks for it:** in the trial the checks held in every batch, and a reviewer who worked the sums out again from vLLM's code found that honest lines cannot give too high a number (from the review, not kept in this repository).

No other sentence is touched. *Together* holds as it is for a server that counts its steps and does not guess ahead. *Sent together, calculated apart* asks for evidence or a refusal, and we do not make that row. *Nothing from a cache* holds for vLLM without an exception.

## Probes

2026-12-25, M1 Pro, load 15 to 50, throwaway code, tiny model. [Raw output](../evidence/milestone-5-probes.txt). Nothing about speed: the machine was busy.

- **The sum of the rows holds exactly,** in every run without a push-out, on both paths and for all 48 second halves of the kills: 0 over, 0 missing.
- **With `48.json` as it is** 32 rows are missing in every run without a push-out. So today's rule would refuse our engine there, and rightly.
- **Safe path:** 0 tokens and 0 fingerprints differ in all situations.
- **Fast path: no token differs, and in every situation but alone, again all 48 answers have other fingerprints.** The table of today would have shown 0 everywhere. That is why the scores need a column.
- **Together:** 6.9 to 7.8 tokens written per step over HTTP, although the tiny engine is far quicker than the real one.
- **The results files:** with the new fields, `gate` still passes for everything in `results/`.
- **The review** let the sum hold in 400 random runs with 2,138 push-outs, as its report says.
- **Not tried:** the real model, a price.

**The trial of vLLM,** 2026-12-25, [raw facts](../evidence/milestone-5-vllm.txt). What was known about its answers when the two formats and the 29 blocks were chosen:

- Alone against alone again, the 48 questions on the Intel machine: 0 of 48 differ, in float32 and in `auto`.
- With the 16 questions of the reference, on arm64, in 32-bit, tokens only: 0 of 16 changed when asked together, and 0 in the other situations tried.
- **The 48 questions together against alone: not looked at,** in no format. The trial's scripts kept no answers of them.
