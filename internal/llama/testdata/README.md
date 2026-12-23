Saved from llama.cpp b13647 (`llama-server`) with `q8_0.gguf` of SmolLM2-135M, on an Apple M1 Pro. The tests replay them.
That `q8_0.gguf` was an earlier file (sha256 `cb38bc0a...`), not the one `scripts/get-llama.sh` makes now (`d10e0fc0...`).

Common flags: `--device none -ngl 0 -t 2 -np 8 -c 4096 -lv 4 --metrics`.

| Files | Extra flags |
|---|---|
| `server-ub1.log` (cut after the start-up) and everything that is not a log | `-kvu -ub 1` |
| `server-ub512.log` | `-kvu -ub 512` |
| `server-sep.log` | `-ub 1`, without `-kvu` |

In the order they were taken from one server:

- `metrics-before.txt`, and `start-mark.txt`: its `Process-Start-Time-Unix` header.
- `answer.json` and `stream.txt`: `POST /completion` with the prompt `[504,3575,282,4649,314]`, `n_predict` 16,
  `temperature` 0, `ignore_eos`, `return_tokens`, `timings_per_token`, `cache_prompt` false, `stream` false then true.
- `metrics-after.txt`: after those two.
- `stream-emoji.txt`: the same as a stream, after a prompt ending in emoji, `n_predict` 12. 4 tokens arrive out of 12.

Removed: the folders in file paths, so only base names are left. From `server-ub1.log`: the lines about requests
and shutting down. From the two short logs: every line but those
about the build, the processor, the context and the memory. Nothing else was changed.
