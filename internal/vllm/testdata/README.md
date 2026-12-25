# What the server said

vLLM 0.36.0+cpu, the macOS arm64 wheel, on an Apple M1 Pro, recorded on 2026-12-25 for this package. Flags: `--served-model-name m --dtype float32 --seed 0 --no-enable-prefix-caching --enable-logging-iteration-details --max-num-batched-tokens 2048 --block-size 32 --max-model-len 256 --num-gpu-blocks-override 128` (or `29`) `--no-async-scheduling`.

- `*.reply`: whole HTTP replies, byte for byte, from the server with 128 blocks. `*.request.json`: the body that was sent. In `error-too-long-with-answer.reply`, 252 tokens and 8 more do not fit a length of 256, and the reply is 200 with 4 tokens.
- `server.log`: the lines of the settings, the line that ends the start, and every line of a step of that server. **Folders are replaced by `MODEL` and the host by `HOST`** in the first two lines.
- `steps29.log`: every line of a step of the server with 29 blocks, after eight questions at once.
- `metrics-mac.txt`: some of the page `/metrics` of the same server. It has no `process_start_time_seconds`: a Mac gives none.
- `metrics.txt` is older and of Linux: arm64 in Docker on the same Mac, vLLM 0.36.0, 2026-12-25, `--dtype float32 --no-enable-prefix-caching --seed 0` and little memory.
