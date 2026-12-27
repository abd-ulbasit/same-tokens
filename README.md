# Same tokens

Ask a language model the same question twice with randomness turned off. On a shared server, do you get the same
answer? This project asks when a model server's answer changes although the question did not, and builds a small engine
made so that it does not. The plan is in [docs/PRD.md](docs/PRD.md).

**Status: all five milestones are done.** The [tool](#sametokens-for-three-servers) measures llama.cpp, our engine and vLLM.
The [engine](#the-engine) answers several questions at once, also over HTTP, and when it is killed, [another one finishes
the answer](#a-killed-answer-is-carried-on). What keeping every bit costs in speed is [measured
too](#the-price-of-the-safe-path).

**In short.** The numbers are answers out of 48 that changed when others asked at the same time. A format says how the numbers
of the model are stored: `f16` and `bfloat16` both take 16 bits, in different ways.

- **llama.cpp** changed 20 to 27 with an 8-bit file of a small model, on an [Apple](results/mac/q8_0-normal.txt) and an
  [Intel](results/runner/q8_0-normal.txt) processor. With a 16-bit file (`f16`) it changed none [in these
  tables](#what-the-tool-found), and 1 now and then in [early runs](docs/evidence/llama-cpp-cause.txt) with other questions.
- **vLLM** changed 22 to 26 [in `bfloat16`](#what-was-found), the format it picks by itself for this model, and none in 32-bit.
- **Our engine** calculates in 32-bit and changed none. For it we can compare the scores too: a score is the number that the
  model gives to each possible next token. On its [safe path](#several-at-once) every score stayed the same. On its fast path,
  wrong on purpose, scores changed in [all 48 answers](#what-was-found). So the comparison can see it when something changes.

**Only numbers in the same format may be set side by side:** those of our engine and of vLLM in 32-bit. llama.cpp has no table
in 32-bit, so nothing here says that one server is better than another. "0 of 48" does not mean "never".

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

The tool refuses a row when the server's own counters do not show that the situation really happened: a server that says it
works on eight requests but takes them one by one gets no result for "together". It is tested against a [fake server that
lies](#see-it-catch-a-lie). What it cannot see is [written down](docs/milestones/1.md#how-this-could-pass-while-being-wrong)
too. One such thing: the results file names only the libraries beside the server's program. In our tables llama.cpp has its
own libraries beside it, and our engine has none. For vLLM the file names three packages, and
[scripts/vllm.lock](scripts/vllm.lock) fixes the others.

## The engine

A program in plain Go that reads the file of a small model, [SmolLM2-135M](https://huggingface.co/HuggingFaceTB/SmolLM2-135M),
and answers with it: token numbers in, token numbers out. It takes this file, known by its sha256, or the tiny made-up one of
the tests, and no other. No library does the sums. It runs on the processor alone, in 32-bit.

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

**What was found.** Want to guess first? Do it before you open this or the [files](docs/evidence/together/).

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

**What was found** is in [docs/evidence/kills/](docs/evidence/kills/). Want to guess first? Do it before you open it.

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
answer whose engine hangs: the router waits. No signal but 9 was measured, and the kills say nothing about speed. Nothing
is shown about thousands of positions, other models, or what the promise costs in a tuned engine.
More ways to pass while being wrong are listed for
[one question at a time](docs/milestones/2.md#how-this-could-pass-while-being-wrong),
[many at once](docs/milestones/3.md#how-this-could-pass-while-being-wrong),
[kills](docs/milestones/4.md#how-this-could-pass-while-being-wrong) and
[the tables and the price](docs/milestones/5.md#how-this-could-pass-while-being-wrong).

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
`make mutants` in parts that run side by side. After a merge, `main` does not run them again when exactly those files passed in the
pull request. Every night at 21:23 UTC all of them run on `main`. `make check` took 36 and 45 minutes on a busy M1 Pro. With
the planted mistakes one after the other and Go held to two processors it took over two hours there. A command that finds something wrong
ends with an error of `make`. Without one it passed. On a Mac with Homebrew Java, run
`export PATH=/opt/homebrew/opt/openjdk/bin:$PATH` before `make specs`, which also downloads its checker into `~/.quint`.

`ok      verdict runs` means that all 1,024 tokens are those of the library and all 1,024 fingerprints are
the same both ways. What went in and what came out is then in `.cache/engine/`: `ask.json` holds the questions,
`whole.json` and `pieces.json` the two runs. The engine takes token numbers only, and only in exactly this form.

A second line, `verdict processors`, compares the first run with [fingerprints kept](reference/fingerprints.json) from the
milestone 2 engine on an M1 Pro. On an Apple silicon Mac a difference fails. On other machines `differ` is only printed: we
promise the same bits for one type of processor.

`make together` leaves the same in `.cache/together/`: `ask.json`, and `alone.json`, `again.json`, `together.json` and
`fast.json` for its four runs. They look like `whole.json`. The list `steps` at their end has a line for each step: `[2,0,16]`
in it says that question 2 calculated 16 rows from position 0 on. The package [internal/report](internal/report/report.go) says
what each field means.

The memory of the engine is also held against the [written model](specs/README.md) of who may use which block: `make check` takes
every step in the map of that model, plays it with the real code and compares ([how](docs/milestones/3.md#how-we-know)). To see
only that: `go test -run TestStories -v ./internal/memory`. The hand-over has a written model too, and every step of it is
played through the real router.

The program is `.cache/engine/bin/engine`. `-piece N` allows at most N rows in one step (0, the default: no limit).
`-together N -blocks B`, both or neither, answers up to N questions at once in B shared blocks. `-serve ADDRESS` takes
questions over HTTP, in place of `-ask` and `-out`, and needs `-together` and `-blocks`. `-break-rule-1` takes the fast path
that is wrong on purpose, and `-break-rule-4`, only with `-serve`, counts positions from the first new token of each request.

How to read and repeat the speed runs: [beside the measurements](docs/evidence/README.md#speed-of-our-own-engine).

## sametokens for three servers

The tool puts a server through the situations of [the first table](#what-the-tool-found) and writes a table. It knows three
servers: our engine, llama.cpp and vLLM. A table that says something is `REFUSED` gives the reason below that row, and such
a table is not a result. The command ends with 0 when every row counts, **whatever the numbers say**, with 1 when something
is refused, and with 2 when it could not run.

| Server | Command | What must be there first | How long |
|---|---|---|---|
| Our engine, both paths | `make engine-tables` | `make reference`, 4 processors | 35 minutes on an M1 Pro, 70 to 80 on a GitHub machine |
| Our engine, the price | `make engine-price` | the same, and a quiet machine | 12 minutes on an M1 Pro, 24 to 33 on a GitHub machine, and up to 15 more until the machine is quiet |
| llama.cpp | `make models`, then `make tables` and `make speed` | see below | about 25 and 6 minutes on an M1 Pro |
| vLLM | `make second-server` | Linux on amd64 with `/dev/shm`, `uv`, `curl`, `go`, `g++` and `libnuma1` | a bit over two hours for `float32` on a GitHub machine, an hour and a half for `auto`. On an AMD EPYC 7763 `auto` takes up to five and a quarter hours, worked out and not run |

Who is calculated together with whom depends on timing. So for llama.cpp and vLLM your counts can differ from ours. On the safe
path of our engine they should not: every count is 0.

### Our engine

`make engine-tables` asks the engine on its safe path and then on the [fast path](#several-at-once) that is wrong on purpose.
It writes `safe` and `fast`, each as `.json` and `.txt`, to `results/engine-mac` on a Mac and `results/engine-runner` on Linux.
It removes the two tables that are there before it starts, and copies both new ones or neither: they count only as a pair.
`make engine-price` waits up to 15 minutes for a quiet machine and writes `price`. What is refused stays in
`.cache/engine-tables/`. `git checkout results` brings our files back.

One table of your own, of the safe path:

```bash
mkdir -p .cache/bin && go build -o .cache/bin/ ./cmd/sametokens ./cmd/engine
.cache/bin/sametokens run -server engine -questions questions/48-apart.json -memory 256 -low-memory 80 -o mine.json -- \
  .cache/bin/engine -serve '127.0.0.1:{port}' -model "$(find -L .cache/hf -name model.safetensors)" \
  -sizes smollm2 -together 8 -blocks '{memory}' -threads 4
```

`-memory` and `-low-memory` are blocks of 16 tokens here. The questions are those of llama.cpp with three shorter openings,
so that no two begin with the same 16 tokens: the tool refuses a run in which one question finds another's memory. So the
tool does not test shared blocks. [`make together`](#several-at-once) does.

### llama.cpp

You need what [Run it](#run-it) names, and `curl`. Run these from this folder, in this order:

```bash
make check     # lint and tests, no model
make models    # llama.cpp and the small model in two formats, into .cache/: about 2 GB with Python
make tables    # the four tables, about 25 minutes on the M1 Pro
make speed     # the price of one token at a time, 6 minutes there: run nothing else meanwhile
make gate      # are the results complete, and the ones milestones 1 and 5 ask for?
```

Your numbers replace those in `results/mac` or `results/runner`. `git diff 'results/*.txt'` shows what changed, and
`git checkout results` brings ours back. `make tables` takes the speed out of a table until `make speed` has run.

Who is calculated together with whom depends on timing. So expect the counts of "together" and "too little memory" to move a
little, and the speed too. Which answers change moves more: when we [measured a second
time](docs/evidence/milestone-1-fresh-clone.txt) on the same Mac, 10 and 15 of the 48 answers asked together, and 22 of those
with too little memory, had other tokens than before. Every answer of the other rows was the same. A row that says `REFUSED` has
its reason below it, and the command ends with an error. Leave the lid of a laptop open. `make larger` makes the table of the
larger model: a download of 3.4 GB, and half an hour in all on GitHub's machine.

For another llama.cpp server, the command itself (`.cache/bin/sametokens`, built by `make tables`) takes the server's
command after `--`:

```bash
.cache/bin/sametokens run -o mine.json -limit 512 -memory 4096 -low-memory 768 -- \
  llama-server -lv 4 -m model.gguf -np 8 -kvu --metrics --port '{port}' -c '{memory}' -ub '{limit}'
```

It fills in the words in braces. `-limit` is the most tokens calculated at once. `-memory` and `-low-memory` are in tokens; the
low one must be too small for eight answers. llama.cpp must be from 2026-12-18 or later: older ones lack a counter, and rows are
refused. This uses the graphics chip if there is one; add `--device none -ngl 0` for the processor alone. The questions are
token numbers of SmolLM2. For another model, give a file in the form of `questions/48.json` with `-questions`.

**A server installed from system packages** often loads its libraries from other folders than its own. The results file does not
name those, and the tool does not warn. On Linux `ldd` and the path of the program show where most of them are.

### vLLM

[vLLM](https://github.com/vllm-project/vllm) v0.36.0, on the processor alone. `make second-server` installs the pinned
packages and the model, and makes two tables: one in 32-bit (`float32`) and one in the format vLLM takes by itself
(`auto`, for this model `bfloat16`). On a Mac it only says that it cannot. A table in `results/vllm` is **never made again**,
so to make your own, move ours away first. A table with a refused row goes to `docs/evidence/vllm/`, and `make second-server`
ends with 1.

### How to read a table

Each row is one situation. `changed` is how many answers have a token that differs from the same question asked alone.
`changed at` is the earliest and the latest place where an answer first differed. `pushed out` is how often a request lost
its memory. `requests per step`, or `tokens per step` for our engine, shows that requests really were together.

The table of our engine has two columns more, `scores changed` and `at`: in how many answers a fingerprint of all scores
differs. **llama.cpp and vLLM give no such fingerprint, so for them only tokens are compared.** A score can have changed
where no token did.

To print a table again from its file: `.cache/bin/sametokens show FILE`. The tables of llama.cpp with one token at a time have
two lines about speed, which come from another file: `show` leaves them out. What most fields of a file mean is said beside them
in [internal/record](internal/record/record.go), and where the counters come from in the designs, for
[llama.cpp](docs/milestones/1-interfaces.md) and for [the other two](docs/milestones/5-interfaces.md). To check all the files:
`make gate`. For one part alone: `go run ./cmd/gate milestone-5 results` for our engine, `go run ./cmd/gate vllm results/vllm`
for vLLM.

### What was found

The short version is at the top of this page. Want to guess the details first? Do it before you open a result.

<details>
<summary>Our engine, safe and fast path</summary>

Answers out of 48 that differ from alone. An Apple M1 Pro and an AMD EPYC 7763 gave the same number in every cell.

| Situation | Safe path: tokens | Safe path: scores | Fast path: tokens | Fast path: scores |
|---|---|---|---|---|
| Asked again, nobody else asking | 0 of 48 | 0 of 48 | 0 of 48 | 0 of 48 |
| Asked together with seven others | 0 and 0 of 48 | 0 and 0 of 48 | 0 and 0 of 48 | **48 and 48 of 48** |
| Together, with too little memory for all | 0 of 48 | 0 of 48 | 0 of 48 | **48 of 48** |
| Cut off, the rest asked as a new request | 0, 0 and 0 of 48 | 0, 0 and 0 of 48 | 0 of 48 | **48 of 48** |
| The server killed, the rest asked of a new server | 0, 0 and 0 of 48 | 0, 0 and 0 of 48 | 0 of 48 | **48 of 48** |

The fast table cuts at 64 only, the safe one at 32, 64 and 96. The tables: M1 Pro [safe](results/engine-mac/safe.txt) and
[fast](results/engine-mac/fast.txt), EPYC [safe](results/engine-runner/safe.txt) and [fast](results/engine-runner/fast.txt),
from [this run](https://github.com/abd-ulbasit/same-tokens/actions/runs/52011159795).
The counts of steps that these tables rest on come from the engine itself
([what the judge takes on trust](docs/milestones/5-interfaces.md)).

</details>

<details>
<summary>vLLM, both formats</summary>

Answers out of 48 with a token that differs from alone.

| Situation | `float32` | `auto` (`bfloat16`) |
|---|---|---|
| Asked again, nobody else asking | 0 of 48 | 0 of 48 |
| Asked together with seven others | 0 and 0 of 48 | **22 and 22 of 48** |
| Together, with too little memory for all | 0 of 48 | **26 of 48** |
| Cut off, the rest asked as a new request | 0, 0 and 0 of 48 | **7, 5 and 2 of 48** |
| The server killed, the rest asked of a new server | 0, 0 and 0 of 48 | **7, 5 and 2 of 48** |

The tables: [`float32`](results/vllm/float32.txt) from [this
run](https://github.com/abd-ulbasit/same-tokens/actions/runs/52017959120), which GitHub shows as failed because its `auto` table
was refused, and [`auto`](results/vllm/auto.txt) from [this
one](https://github.com/abd-ulbasit/same-tokens/actions/runs/52052643716). Both on an Intel Xeon Platinum 8573C and cut at 32,
64 and 96.

- Asked together twice in `bfloat16`, the same 22 answers changed both times, to the same tokens.
- **The kill is not to blame here either.** At each cut, the answers that changed after a kill are those that changed as a new
  request without one, token for token.

Our engine also calculates in 32-bit, so the tokens of its safe path and those of the `float32` table may be set side by side:
on both sides none changed. The processors differ, and so do three of the 48 questions. vLLM's scores are not compared at all.

**What these tables do not show,** or rest on less than the others:

- Only tokens are compared.
- There is no row "sent together, calculated apart": with one token a step vLLM takes one request at a time. So the tables
  can show that answers change, not that sharing a step is why.
- How many tokens a push-out lost comes from vLLM's log alone, because vLLM does not count them. No counter checks that
  number. A log that is wrong in it could make the row "too little memory" count although no request had begun its answer. It
  cannot change how many answers differ ([decision 6](docs/PRD.md#decisions)).
- The two tables name the same processor, but the machine of `auto` offered instructions for `bfloat16` and AMX, and that of
  `float32` did [not](docs/evidence/vllm/float32-asked.txt). So the format is not the only difference between them.
- llama.cpp has no table in 32-bit here, so these do not compare the two servers in the same format.

</details>

**Refused tables.** A table is made again only after a named fault was mended, and the refused one stays.
If one of our engine's two tables is refused, both stay, and we give the numbers of the other one too.

Refused so far: none of our engine, **one of vLLM**. The first [`auto` table](docs/evidence/vllm/auto-refused-1.txt) was made on an AMD
EPYC 7763. The server was not ready within 5 minutes, five times, so no question was asked. On that processor
vLLM compiles one small program for about half an hour at its first start in `bfloat16`, and our tool stopped it each time before
it was done. Now a start gets an hour ([how we know](docs/milestones/5-interfaces.md#its-run-v3)).

Every official run on GitHub is in the list of [our engine's
runs](https://github.com/abd-ulbasit/same-tokens/actions/workflows/engine-tables.yml) and of [vLLM's
runs](https://github.com/abd-ulbasit/same-tokens/actions/workflows/vllm-table.yml). For the tables made on the Mac there are
only the files. No check can show that we hid a run.

### The price of the safe path

How much slower is an engine that keeps every bit? The rows below compare different things, so do not add them up or set one
number against another.

<details>
<summary>Show the prices</summary>

| Where | What is compared | How much faster the other way is |
|---|---|---|
| Our engine, [AMD EPYC 7763](results/engine-runner/price.txt) ([run](https://github.com/abd-ulbasit/same-tokens/actions/runs/52011159795)) | the fast path that is wrong on purpose, against the safe path, both with 8 at once | 1.37 times (1.36 to 1.39) |
| Our engine, [Apple M1 Pro](results/engine-mac/price.txt) | the same | 1.16 times (1.15 to 1.19) |
| llama.cpp, M1 Pro, [8-bit](results/mac/q8_0-one.txt) | up to 512 tokens a step, against one token a step, which cannot combine | 3.79 times (3.61 to 4.28) |
| llama.cpp, M1 Pro, [16-bit](results/mac/f16-one.txt) | the same | 2.78 times (2.74 to 3.17) |
| llama.cpp, Intel Xeon 6973P-C, [8-bit](results/runner/q8_0-one.txt) | the same | 4.15 times (3.85 to 4.28) |
| llama.cpp, Intel Xeon Platinum 8573C, [16-bit](results/runner/f16-one.txt) | the same | 3.47 times (3.38 to 3.59) |

**The price depends on the processor.** Each machine in the table was measured once for it, and the first measurement that
counts is the result. Two more on GitHub, only to compare, got other processors: [1.35 times (1.34 to
1.36)](docs/evidence/price/runner-2.txt) on an AMD EPYC 9V74, and [1.10 times (1.10 to
1.11)](docs/evidence/price/fresh-clone.txt) on an Intel Xeon 6975P-C. The last one was measured by the fresh clone. The code of
the engine was the same each time, but not the version of Go: 1.26.2 on the M1 Pro, 1.26.11 in the fresh clone, and 1.26.12 in
the other two on GitHub. We did not look into why the numbers lie so far apart.

`make engine-price` begins only when the load is under 2: it was 1.92 on the M1 Pro and 1.36 on the EPYC 7763. Later it is
higher, with the engine's own four threads in it.

This is the price of one fixed order of the sums inside this engine, in plain Go. The fast path is wrong on purpose and not
tuned. It does not say what the promise costs in a tuned engine. Reading the questions is in the time, and only written tokens
are counted.

What others measured on GPUs, each in its own way:

- [LLM-42](https://arxiv.org/html/2601.17768v1): SGLang's deterministic mode wrote 24 to 36% fewer tokens a second in its
  tests of whole answers, and 56% fewer when one request of 11 asked for it.
- [Detent](https://arxiv.org/abs/2611.10611): 1.04 to 1.17 times the time per token of the standard settings for its own way,
  where the deterministic modes of vLLM and SGLang need 1.67 to 10.3 times.
- [determinism-experiments](https://github.com/lokalniai/determinism-experiments/blob/HEAD/REPORT.md): vLLM's special mode
  wrote 49, 86 and 173 tokens a second with 2, 4 and 8 at once, instead of 156, 264 and 512.

</details>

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

All code in this repository is written and reviewed by Claude, an AI model. The owner decides what is built and keeps a
[notebook](docs/NOTEBOOK.md). On 2026-12-26 the owner decided to make no predictions and to be told the results.

## Licence

[Apache-2.0](LICENSE).
