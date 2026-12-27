# Measurements beside the results

Raw output behind the numbers in the [PRD](../PRD.md) and in the [milestones](../milestones/), on an M1 Pro where nothing else is said. The files
without a milestone in their name are early ones, from 2026-12-23 and from throwaway code. "changed 16/48" means 16 of 48
answers had at least one different token; the lists show the first few as `[question, position]`.

| File | What it is |
|---|---|
| `llama-cpp.txt` | llama.cpp b13647, release build, F16 and Q8_0: alone twice, together, low memory, killed |
| `llama-cpp-without-accelerate.txt` | The same with a build that does not use Apple's maths library |
| `llama-cpp-cause.txt` | Is it the kill? The same start of an answer sent as a new request without killing anything, and all of it again with `-ub 1` and `-ub 2` (at most one or two tokens per step) |
| `early-engine.txt` | The early test of rule 1 and the speed estimates for Go and Rust |
| `other-processor.txt` | `make reference` on a GitHub runner with an Intel processor |
| `torch.txt` | PyTorch with Transformers: memory thrown away and rebuilt, in four number formats |
| `milestone-1-probes.txt` | Throwaway tries on llama.cpp for the [design of milestone 1](../milestones/1.md): counters, a kill, tokens lost in a stream, the log, low memory. Other questions than the files above |
| `early-go-engine.txt` | A throwaway Go engine for the design of milestone 2: tokens, speed, joined instructions, Go's math functions, distance to the library, many requests in one step |
| `milestone-1-fresh-clone.txt` | Milestone 1 measured a second time, on a fresh clone: times, loads, the four tables, and which answers differ from `results/mac` |
| `milestone-1-lost-token.txt` | Which question loses a token in a stream of llama.cpp, on several kinds of processor, four openings to replace it, and what the replaced questions had done before |
| `milestone-2-speed.txt` | The speed of our own engine: the three runs that decided, three more on a fresh clone, and three that decide nothing. Those are in `milestone-2-runs/` |
| `engine-speed/`, `engine-speed-starts.txt` | The six runs for speed as the engine wrote them, and the list of starts. Only `make engine-speed` adds to them |
| `milestone-3-probes.txt` | Throwaway tries for the [design of milestone 3](../milestones/3.md): the map of the model, planted mistakes, the real model alone and together. **It gives the results away. Want to guess first? Do it before you open it** |
| `together/` | `make together`, the official runs of milestone 3: what the judge said on the M1 Pro and on three GitHub machines, with their chips. `same-bits.txt` compares the four machines run by run. **It gives the results away. Want to guess first? Do it before you open it** |
| `kills/` | `make kills`, the official runs of milestone 4: what the script and the judge printed on the M1 Pro and on two GitHub machines, and a count of our own. `same-bits.txt` compares the Mac with GitHub. **It gives the results away. Want to guess first? Do it before you open it** |
| `milestone-4-probes.txt` | Throwaway tries for the [design of milestone 4](../milestones/4.md): choosing by chance against the library, the model of the hand-over, kills with processes and with Pods, wrong versions. **It gives the results away. Want to guess first? Do it before you open it** |
| `milestone-5-probes.txt` | Throwaway tries for the [design of milestone 5](../milestones/5.md): our engine with the tiny model in the tool's situations over HTTP, both paths, what its counters add up to, how little memory is too little. **It gives the results away. Want to guess first? Do it before you open it** |
| `milestone-5-vllm.txt` | The trial of vLLM v0.36.0 on two GitHub machines: what its counters and its log say in 48 batches, how little memory is too little, three kills, what was installed. No answer of the 48 questions together was compared with alone. **It says what the tries gave. Want to guess first? Do it before you open it** |
| `price/` | `make engine-price` measured again, only to compare. `runner-2` is a second [run on GitHub](https://github.com/abd-ulbasit/same-tokens/actions/runs/52024315598), on another processor, and `fresh-clone.txt` what the fresh clone of milestone 5 measured on a third. The first that counts on a machine is its result, and that is in [results/](../../results/README.md) |
| `vllm/` | What the machine of each vLLM table said about itself (`*-asked.txt`), and the first `auto` table, which was refused: the server was not ready in time, so no question was asked. [Why, and what was mended](../milestones/5-interfaces.md#its-run-v3). The tables that count are in [results/](../../results/README.md) |

## Speed of our own engine

`make engine-speed` empties `.cache/engine/` first. It adds its runs to the ones in
[engine-speed/](engine-speed/), never replaces one, and judges the newest three:

- `fast enough`: every answer in them came at 10 tokens a second or more.
- `too slow: stop`: an answer was slower although the machine was quiet, with a load under 4 when the run began. One such run decides
  for good, also an old one.
- `too busy to say`: an answer was slower, but the machine was busy. Make three more.

If you stop it, the start stays in the list beside the folder: the next call ends with an error that says so, and one more call makes
the three that count. It asks you to commit the runs: that is for us. To take your own away again:
`git checkout docs/evidence && git clean -f docs/evidence/engine-speed`.
