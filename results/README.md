# Results of milestone 1

Does a model server's answer change although the question did not? Here is what llama.cpp b13647 did in five situations.
What each row means, and when it is refused, is in [the design](../docs/milestones/1.md).

| Folder | Machine | Model |
|---|---|---|
| `mac` | Apple M1 Pro | SmolLM2-135M, 8-bit (`q8_0`) and 16-bit (`f16`) |
| `runner` | GitHub's free Linux machine. Which processor it has is chance: every file names its own | the same two |
| `larger` | the same kind of machine | SmolLM2-1.7B, 8-bit, one cut |

| File | What it is |
|---|---|
| `...-normal.txt` | the table with llama.cpp's own step size, up to 512 tokens calculated at once |
| `...-one.txt` | the table with one token per step, so nothing is calculated together, and what that costs in speed |
| `...-normal.json`, `...-one.json` | every token of every answer, and the server's counters before and after. The tables are made from these |
| `...-speed.json` | the eight timed rounds behind the speed, with the load before each |

`make gate` makes every table again from its file and compares. `make tables` and `make speed` measure anew, and replace
the folder of the machine they run on.

**The speed on the Mac.** The Mac was not idle: the load before the rounds was 4.1 to 6.0, with the server's own 4 threads
in it. The one-token rounds varied more than the normal ones, so on a quiet Mac the price may be somewhat lower.
