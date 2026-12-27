# Results

Does a model server's answer change although the question did not? These are the tables of `sametokens`. What each row means,
and when it is refused, is in the designs of [milestone 1](../docs/milestones/1.md) (llama.cpp) and
[milestone 5](../docs/milestones/5.md) (our engine and vLLM).

| Folder | Machine | Model |
|---|---|---|
| `mac` | Apple M1 Pro | SmolLM2-135M, 8-bit (`q8_0`) and 16-bit (`f16`) |
| `runner` | GitHub's free Linux machine: Intel Xeon 6973P-C for the 8-bit file, Intel Xeon Platinum 8573C for the 16-bit file. Which one a job gets is chance | the same two |
| `larger` | the same kind of machine: Intel Xeon 6975P-C | SmolLM2-1.7B, 8-bit, one cut |
| `engine-mac` | Apple M1 Pro | our engine, SmolLM2-135M, 32-bit |
| `engine-runner` | GitHub's free Linux machine: AMD EPYC 7763 | the same |
| `vllm` | GitHub's free Linux machines: Intel Xeon Platinum 8573C for both tables | vLLM v0.36.0, SmolLM2-135M, 32-bit (`float32`) and `bfloat16` (`auto`) |

| File | What it is |
|---|---|
| `...-normal.txt` | the table with llama.cpp's own step size, up to 512 tokens calculated at once |
| `...-one.txt` | the table with one token per step, so nothing is calculated together, and what that costs in speed |
| `...-normal.json`, `...-one.json` | every token of every answer, and the server's counters before and after. The tables are made from these |
| `...-speed.json` | the eight timed rounds behind the speed, with the load before each |

In `engine-mac` and `engine-runner`, `safe` and `fast` are the tables of the safe path and of the fast path that is wrong on
purpose, and `price` is what the safe path costs. In `vllm`, `float32` and `auto` are its two tables. Each is a `.json` with
everything that was seen and a `.txt` made from it. `make engine-tables`, `make engine-price` and `make second-server` make
them. From the top of the repository,
`go run ./cmd/gate milestone-5 results` and `go run ./cmd/gate vllm results/vllm` check them.
The runs on GitHub that made them: [`engine-runner`](https://github.com/abd-ulbasit/same-tokens/actions/runs/52011159795),
[`vllm/float32`](https://github.com/abd-ulbasit/same-tokens/actions/runs/52017959120), [`vllm/auto`](https://github.com/abd-ulbasit/same-tokens/actions/runs/52052643716).

`make gate` makes every table here again from its file and compares. `make tables` and `make speed` measure anew, and replace
the folder of the machine they run on. `runner` and `larger` were made by
[this run](https://github.com/abd-ulbasit/same-tokens/actions/runs/51483802118) on GitHub.

**The speed on the Mac.** The Mac was not idle: the load before the rounds was 4.1 to 6.0, with the server's own 4 threads
in it. The one-token rounds varied more than the normal ones, so on a quiet Mac the price may be somewhat lower.
A second measurement the same day, no quieter, gave [nearly the same](../docs/evidence/milestone-1-fresh-clone.txt): 3.80 for
the 8-bit file and 2.82 for the 16-bit file.
