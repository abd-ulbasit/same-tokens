# Milestone 2, for the builders

Goes with [2.md](2.md). The types below compile. Changing one after its task is merged needs a pull request that says who
else uses it.

## Shared types

One job each: `weights` reads the model file. `sums` has every sum. `memory` hands out blocks. `engine` turns rows into scores.
`answer` turns scores into tokens. `report` is what goes into the engine and what comes out, as JSON. `verdict` judges: it
has no files, clock or model.

```go
package weights

type Tensor struct {
	Shape  []int
	Values []float32
}

func Parse(file []byte) (map[string]Tensor, error)

package sums

func Dot(a, b []float32) float32                                     // same length, a multiple of 8, else it panics
func Multiply(weights []float32, in, out [][]float32, threads int)   // out[r][i] = Dot(row i of weights, in[r])
func Normalize(row, weights []float32, small float32, out []float32) // row / sqrt(mean(row*row) + small) * weights
func Angles(positions, half int, base float64) (cos, sin []float32)  // half numbers per position
func Rotate(row, cos, sin []float32)                                 // the pairs row[i], row[i+half], in place
func Shares(x []float32)                                             // softmax, in place
func Gate(gate, up []float32)                                        // gate[i] = SiLU(gate[i]) * up[i]

package memory

// Pool owns the size of the blocks and how many there may be.
type Pool struct {
	Layers, Width, Positions int // Width: numbers per position, 3*64. Positions: per block, 16
	Limit                    int // most blocks out at once
	// its own fields
}

type Block struct { /* its own fields */
}

func (p *Pool) Take() *Block                                     // nil when Limit blocks are out. Every number is NaN, on reuse too
func (p *Pool) Give(b *Block)                                    // back on the free list
func (b *Block) Positions() int                                  // as in the pool it came from
func (b *Block) At(layer, position int) (keys, values []float32) // position counts from the start of the question

package engine

type Sizes struct {
	Width, Queries, Keys, HeadWidth, Layers, Wide, Vocabulary, Positions int
	AngleBase                                                            float64
	Small                                                                float32
}

var SmolLM2 = Sizes{576, 9, 3, 64, 30, 1536, 49152, 8192, 100000, 1e-5}
var Tiny = Sizes{64, 4, 2, 16, 2, 80, 64, 256, 100000, 1e-5}

type Row struct {
	Token, Position int             // positions count from 0
	Blocks          []*memory.Block // from position 0 on. Step writes at Position and reads all up to Position
	WantScores      bool
	Watch           func(part string, layer int, numbers []float32) // may be nil; numbers may be read only during the call
}

type Model struct { /* its own fields */
}

func Load(file []byte, s Sizes) (*Model, error)
func (m *Model) Step(rows []Row, threads int) (scores [][]float32, err error) // one per row, nil where not wanted

package answer

type Settings struct {
	Length, Threads int
	Piece           int   // most rows of the question in one Step, 0 for all
	Watch           []int // positions whose layer values are wanted
}

type Result struct {
	report.Answer
	Values      []report.Values // Question is left 0
	LargestStep int
}

func Best(scores []float32) int           // lowest token number on a tie
func Fingerprint(scores []float32) string // first 8 bytes of SHA-256 over the raw bits, lowest byte first
func Run(m *engine.Model, p *memory.Pool, question []int, s Settings) (Result, error)

package report

// Parts are the compared parts, in the order they are made. "embed", "normalize 3" and "scores" stand outside the layers.
var Parts = []string{
	"embed",
	"normalize 1", "query", "key", "value", "attention", "normalize 2", "think", "layer", // once per layer
	"normalize 3", "scores",
}

// Values is one row of numbers inside the model: the layer values of one part.
type Values struct {
	Question int       `json:"question"` // from 1
	Position int       `json:"position"` // from 0
	Part     string    `json:"part"`
	Layer    int       `json:"layer"`   // from 0, as in the tensor names; -1 outside the layers
	Every    int       `json:"every"`   // Numbers holds numbers 0, Every, 2*Every ... of the row
	Largest  float32   `json:"largest"` // largest absolute number of the whole row
	Numbers  []float32 `json:"numbers"`
}

type Answer struct {
	Tokens       []int    `json:"tokens"`
	Fingerprints []string `json:"fingerprints"` // one per token, 16 hex digits
	First        float64  `json:"first"`        // seconds from sending the question to the first token
	Last         float64  `json:"last"`         // seconds from sending the question to the last token
}

type Run struct {
	SHA256      string   `json:"sha256"`       // of the model file that was loaded
	Threads     int      `json:"threads"`      // the number of threads Step was given
	LargestStep int      `json:"largest_step"` // most rows in one Step, counted
	Load        float64  `json:"load"`         // 1-minute load average, read just before the first question
	Answers     []Answer `json:"answers"`
	Values      []Values `json:"values"` // of the watched positions; Every is 1
}

// Ask is what the engine is told: the questions without their answers.
type Ask struct {
	Length    int     `json:"length"` // tokens per answer
	Questions [][]int `json:"questions"`
	Watch     []Place `json:"watch"` // whose layer values are wanted
}

type Place struct {
	Question int `json:"question"` // from 1
	Position int `json:"position"` // from 0
}

func WriteRun(w io.Writer, r Run) error
func ReadRun(rd io.Reader) (Run, error)
func WriteAsk(w io.Writer, a Ask) error
func ReadAsk(rd io.Reader) (Ask, error)

package verdict

type Reference struct {
	SHA256    string
	Questions []struct{ Prompt, Answer []int }
	Tolerance float64
	Values    []report.Values
}

func Read(tokens, values io.Reader) (Reference, error) // error if the two files name another sha256
func Ask(want Reference) report.Ask
func Values(want, got []report.Values, tolerance float64) error // names the first question, position, layer and part that is off
func Runs(want Reference, first, second report.Run) error

type Decision string

const (
	FastEnough Decision = "fast enough"
	TooSlow    Decision = "too slow: stop"
	TooBusy    Decision = "too busy to say: take all three again"
)

// Speed judges all runs, oldest first. Error unless each is on 1 thread, with the reference's sha256 and its
// 16 answers of 64 tokens. Unless the answer is "too slow", also an error for a copied run or runs not in threes.
func Speed(want Reference, runs []report.Run) (Decision, error)
const SpeedFloor, BusyLoad = 10, 4
func Decided(d Decision, runs []report.Run) int             // the run that d rests on
func SpeedFile(i int) string                                // the name of runs[i]: speed-001.json for 0
func Slowest(run report.Run) (question int, speed float64) // question from 1, speed in tokens a second
```

What the names leave open:

- **Blocks.** The pool owns the size of a block. A block is told its size when it is made and answers `Positions()`. `Step` finds the block of a row as `Blocks[Position / Blocks[0].Positions()]`; all blocks of a row have the same size. `At` takes the position counted from the start of the question and finds the place inside the block itself. The keys and values of one position are next to each other, key 0 first. When `Take` gives nil, `answer.Run` returns an error that says how many blocks there are.
- **`Step` checks its input** and returns an error, never a wrong score: token and position in range, enough blocks, and no other row that writes the same position of the same block. Two rows of different requests may share earlier blocks and write to their own later ones.
- **`WantScores`.** `scores[r]` belongs to `rows[r]`, also when only some rows ask. A wanted score that is not finite is an error. A NaN in a row that did not ask stays in its block and reaches every later row of that request.
- **Threads** share out the output numbers of one `Multiply`, in pieces that whichever thread is free takes next. `sums` never starts a second thread for one sum. `Run.Threads` is the number `Step` was given.
- **`Load`** refuses a tensor that is missing, extra, of another shape, or holds a number that is not finite. Weights are bfloat16, the top half of a float32: `math.Float32frombits(uint32(b) << 16)` is exact.
- **`answer.Run`** takes no step for the last token: 64 tokens need 63 steps after the question. So the last position read for question 16 is 80 + 62 = 142.
- **Results from `math`** go through `float32( )` before anything else touches them. For the angles: `f := float32(math.Pow(base, -i/half))`, then `float32(math.Cos(float64(position) * float64(f)))`. The product is exact in 64 bits.

## Parts and tensors

The order of the steps is in [2.md](2.md). `N` is the layer, from 0. Every tensor name ends in `.weight`; a shape is outputs by
inputs, for SmolLM2.

| Part | Made in step | Tensor behind it | Shape | In the library |
|---|---|---|---|---|
| `embed` | the token's stored row | `model.embed_tokens` | 49,152 x 576 | `model.embed_tokens` |
| `normalize 1` | 1 | `model.layers.N.input_layernorm` | 576 | `input_layernorm` |
| `query`, `key`, `value` | 2, **before** step 3 turns them | `...N.self_attn.q_proj`, `k_proj`, `v_proj` | 576, 192, 192 x 576 | the same modules |
| `attention` | 5, after the last multiplication, before adding | `...N.self_attn.o_proj` | 576 x 576 | `self_attn` |
| `normalize 2` | 6 | `...N.post_attention_layernorm` | 576 | `post_attention_layernorm` |
| `think` | 6, 576 numbers, before adding | `...N.mlp.gate_proj`, `up_proj`, then `down_proj` | 1,536 x 576 twice, 576 x 1,536 | `mlp` |
| `layer` | 6, after adding | | | the whole layer |
| `normalize 3` | after the last layer | `model.norm` | 576 | `model.norm` |
| `scores` | `Dot` with the token table | `model.embed_tokens` again | | the scores |

The function `Gate` gives the 1,536 wide numbers. They are not a compared part.

## Files

All JSON is written with one entry of the longest list per line. Unknown keys are an error, and so is a key that is missing. Positions
count from 0, questions from 1.

| File | Made by | Holds | Size |
|---|---|---|---|
| `reference/tokens.json` | exists | as today | |
| `reference/values.json` | `reference.py`, J4 | question 16 at positions 79 and 142. Every 9th number, every 99th score. 486 lines | 417 KB (probe) |
| `reference/tiny/model.safetensors` | `reference.py tiny`, J2 | the tiny model | 121 KB (probe) |
| `reference/tiny/tokens.json` | `reference.py`, J2 | the keys of `tokens.json`, without `model`, `commit` and the text `question` | about 3 KB |
| `reference/tiny/values.json` | `reference.py`, J2 | 6 questions, each at the end of the question and at the last position read. Every number. 228 lines | 203 KB (probe) |
| `plants/NAME.txt` | every task | one planted mistake, see J3 | |
| `.cache/engine/*.json` | `make engine` | what the engine is asked, and two runs. Not committed | |
| `docs/evidence/engine-speed/speed-001.json` ... | `make engine-speed` | one run each, three per try, all committed | |

`values.json` looks like this. The keys of a line are those of `report.Values`. `largest` belongs to the whole row, also where only every 9th number is
kept. A number has 9 digits, which is enough to give back the same float32.

```
{
  "sha256": "...",         of the model file
  "tolerance": 5e-06,      0.000005 for the tiny model, 0.00002 for the real one
  "values": [
    {"question": 1, "position": 0, "part": "embed", "layer": -1, "every": 1, "largest": 0.0546875, "numbers": [-0.0115966797, ...]},
```

## Commands

```
engine -model FILE -sizes smollm2|tiny -ask FILE -out FILE [-threads 1] [-piece 0]
verdict ask   TOKENS VALUES            > ask.json    the questions without answers, the length, the positions to watch
verdict runs  TOKENS VALUES RUN1 RUN2                tokens, layer values and fingerprints
verdict speed TOKENS VALUES FOLDER                   the PRD's rule over all runs in the folder, in the order of their names
```

`speed` also gets the reference, because without it a run of the tiny model, or of a fast engine that answers wrongly, would be
"fast enough".

`ask.json` is a `report.Ask`: `{"length": 64, "questions": [[19556], ...], "watch": [{"question": 16, "position": 79}, ...]}`. `-sizes` picks `engine.SmolLM2` or
`engine.Tiny`. If the file has other shapes, `Load` refuses it. There is nothing to guess. Exit code 0: passed. 1: judged and not passed. 2: could not run.

## The file reader

A safetensors file is 8 bytes of header length, a JSON header, and the numbers. `Parse` reads the header token by token with
`json.Decoder` and `UseNumber`, not into a struct: a struct keeps the last of two equal names and accepts other upper and
lower case. It never asks for more memory than a small multiple of the file. Every case below is a seed of the fuzz test and
must give an error:

- header length past the end, near 2^63 and near 2^64; an empty and a cut-off file; anything but spaces after the header's last bracket
- the same tensor twice; the same key twice inside a tensor; an unknown key; `DTYPE` or `Shape`; a key missing
- `null` for a tensor, a shape or the offsets; a number written as `1.0`, `1e3`, `"1"` or with a minus sign
- a shape that is missing, empty, holds 0, or whose product overflows; a list of more than 8 numbers, as a shape or as offsets
- one or three offsets; begin after end; past the end; begin or end odd
- size and shape that disagree; overlapping tensors; a hole between two; bytes after the last one
- any number type but `BF16`; `__metadata__` that is not text to text

The real header must pass: 272 tensors in 30,528 bytes of header.

## Rules with a number in them

| Rule | Limit |
|---|---|
| tokens | every one equal: 16 questions, 64 each. Tiny model: 6 questions, 24 each |
| layer values | for each number kept: difference / `largest` at most the tolerance in the reference file. The tolerance is 0.000005 or 0.00002; the PRD fixes both, and a test reads both committed files and compares. A missing or an extra line is an error |
| two runs | `largest_step` and `threads` both differ. All 1,024 fingerprints are there and equal. Both name the sha256 in the reference. Their layer values are equal bit for bit. At each `scores` row, the fingerprint worked out again from the row, and the token with the highest score (lowest number on a tie), are those of the answer. Two runs in which every answer has the same `first` and the same `last` are one run, copied, and are refused |
| speed | 1 thread, 16 answers of 64 tokens. Every run in the folder names the reference's sha256 and gives all its tokens, or it is refused with its name. The folder holds `speed-001.json`, `speed-002.json` and so on, with no gap and nothing else. Speed of an answer = 64 / `last`. Any run in the folder with an answer under 10 and a load under 4: "too slow: stop", however many runs there are. Else two runs in the folder whose answers all have the same `first` and `last` are one run, copied, and are refused; and the runs must come in threes, at least one. Else, if every answer in the last three reaches 10: "fast enough". Else: "too busy to say" |

**The library may differ on an Intel runner.** `make reference` compares tokens exactly and layer values within the same limits.
On this Mac the library differs from itself by up to 6.6e-7 (tiny, first weights) and 4.7e-6 (real) when it does attention
another way. If a runner goes over a limit, that is a finding: stop and look for the cause, do not raise the limit.

## Planted mistakes

| Mistake | What must fail | Task |
|---|---|---|
| Shift by 15 bits instead of 16 | a known number | 2 |
| Position 0 turns; the pairs are neighbours; the wrong direction | small results by hand | 3 |
| A block is cleared only the first time | `Take`, `Give`, `Take` | 4 |
| The key at position 0 is turned (every position one too high) | the stored key at position 0 is bit for bit the `key` part, in every layer; at position 1 it is not. In `engine`, because the mistake is there | 6 |
| Wrong base; wrong divisor; wrong key for a query; square weights read transposed; looking ahead; adding to the normalized row; 0.000001 in each of the three normalizes, one plant each | layer values, tiny model, end of the question | 6 |
| Position one too high after the question | tiny tokens only: a position never written holds NaN, so the engine refuses before any layer value is compared | 7 |
| Fingerprint of the first half of the scores; highest byte first; the sign of zero lost | `Fingerprint([1, -0, 2.5, -3])` is `858aadf5f0978ed9`, made by Python | 7 |
| Each sum split between the threads, partial totals added at the end | random groups: 2,987 of 3,117 rows (probe) | J7 |
| The eight totals joined as `((0+1)+(2+3)) + ((4+5)+(6+7))` for two or more rows | random groups: 3,114 of 3,117 rows (probe) | J7 |
| Scores handed out in the order asked, not by row | random groups: 1,193 of 1,532 rows (probe) | J7 |
| A block given back goes on the free list twice, so it gets two owners | random groups. Instead of "a request starts again at position 1": the engine has no code that starts a request again yet, so that plant changed the test itself and showed only that reading a number never written fails | J7 |
| A row takes the keys of an earlier row with the same token, position and token before | random groups | J7 |
| The model remembers scores by token and position | random groups | J7 |
| Scores are made for 32 rows that ask at most | random groups | J7 |
| `Multiply` never starts the other threads | a count of the threads started. Every number would be the same | J7 |
| The last three additions of `Dot` in another order | the committed fingerprint | J8 |

## Tasks

One branch and one pull request each, under 300 changed lines without data; split it if it grows. **J** is the judge. Before all of them:
milestone 1's tasks 1 (Go checks) and 3 (questions, also in `reference.py`), and J1. Tasks in one wave touch different files. Each may use
everything merged in earlier waves and the types above, nothing else.

| Wave | Task | Files | Proof |
|---|---|---|---|
| 0 | **J1** PRD | `docs/PRD.md` | Reading |
| 1 | **J2** Tiny model | `reference/reference.py`, `reference/tiny/` | `make reference` answers again from the committed weights. One changed number fails |
| 1 | **J3** Plants | `scripts/plant.sh`, `scripts/plant-test.sh`, `Makefile` | On a sample module: a plant that is caught, one that no test catches, one that does not compile, one whose old text is not there |
| 1 | **1** Report | `internal/report` | Write, then read, gives the same. Fuzz tests |
| 2 | **2** Read the file | `internal/weights` | Every seed above |
| 2 | **3** Sums | `internal/sums` | Small results by hand; the same bits with 1 to 8 threads and with 1, 2, 3, 7, 8, 9 rows |
| 2 | **4** Blocks | `internal/memory` | All NaN after `Take`, also the second time. Nil at the limit |
| 2 | **J4** Real layer values | `reference/reference.py`, `reference/values.json` | As J2 |
| 2 | **J5** Verdict | `internal/verdict/values.go`, `runs.go`, `scripts/mutants.sh` | Each refused: one wrong token, one number just over the limit, a missing answer, a missing line, a second run with the same step or the same threads, another sha256. Mutants |
| 3 | **J6** Joined instructions | `scripts/check-joined.sh`, `Makefile` | The three plants below |
| 3 | **5** Load | `internal/engine/load.go`, `sizes.go` | Wrong shape, missing and extra tensor, NaN in a weight |
| 4 | **6** Step | `internal/engine/step.go` | Tiny layer values at the end of the question |
| 5 | **7** Answer | `internal/answer` | Tiny tokens; layer values at the last position read; the fingerprint above; too few blocks |
| 6 | **J7** Random groups | `internal/engine/random_test.go` and `random_requests_test.go`, package `engine_test` | Its plants |
| 6 | **J8** One fingerprint | `internal/answer/fingerprint_test.go` | Its plant, on this Mac and on `ubuntu-latest` |
| 6 | **J9** Verdict on speed | `internal/verdict/speed.go`, `cmd/verdict` | Every limit, just inside and just outside: 10 and load 4, two runs, a slow run in an earlier try. Mutants |
| 6 | **8** Command | `cmd/engine` | The tiny questions through the program; wrong `-sizes` |
| 7 | **J10** The real check | `Makefile` (`engine`, `engine-speed`), `scripts/engine.sh`, `.github/workflows/engine.yml` | Each fails: no model file, one token changed in a run, the engine run twice in the same way |
| 8 | **9** Real runs | `docs/evidence/engine-speed/`, `docs/evidence/` | `make engine` here and on a runner. `make engine-speed` here. **"Too slow": stop and tell the owner** |
| 9 | **10** README and fresh clone | `README.md`, `docs/milestones/2.md` | An agent that knows only the README repeats "Done when" |

Notes for single tasks:

- **J2.** `reference.py tiny` makes the weights, once. `write` and `compare` only answer, with the library as it is used now: its cache, one token at a time. The model: `LlamaConfig` with 64 tokens, width 64, 4 queries, 2 keys, head width 16, 2 layers, 80 wide numbers, base 100,000, constant 0.00001, shared token table, `initializer_range` 0.15, seed 1. Weights of the normalizes: 0.5 plus a random number from 0 to 1. Then the token table, `o_proj` and `down_proj` times 0.2, and all saved as bfloat16. Small rows make the constant matter: before, the mistake in the last normalize could not be seen. Six questions of 1, 2, 5, 12, 23 and 40 random tokens, 24 answer tokens each. Two keys are needed: with one, the wrong-key mistake passed.
- **J3.** A plant is a text file with these lines: `file:` (the one to change), `old:` and `new:` (the old text must occur exactly once) or `whole:` (a text file that replaces it), `run:` (the command that must fail) and `says:` (text that must be in its output, such as `--- FAIL: TestLayerValues`). The script copies the source to a temporary folder, changes it there, and runs `go vet`: a plant that does not compile is an error, not a catch. `make check` runs all plants. Every later task brings its own from the table above.
- **J5.** Adds `internal/verdict` to the list in `scripts/mutants.sh`.
- **J6.** `go build -gcflags=-S` on every package under `internal/` that `cmd/engine` will use, by name, for arm64 and for amd64 with `GOAMD64=v3`. Fail on any instruction that starts with `FMADD`, `FMSUB`, `FNMADD`, `FNMSUB`, `VFMADD`, `VFMSUB`, `VFNMADD` or `VFNMSUB`. To know that it looked at something: every package must have a listing, and that of `internal/sums` must have `FMULS` (arm64) or `MULSS` (amd64). Ask that of `sums` only: a package that only adds has none. Do not use `go tool objdump`: on amd64 it found 0 where the listing has 1.

  | Take `float32( )` away from | arm64 | amd64 v3 |
  |---|---|---|
  | `a*sin` in `b*cos + a*sin`, in `Rotate` | `FMADDS` | `VFMADD231SS`: **the plant for amd64** |
  | `b*sin` in `a*cos - b*sin`, in `Rotate` | `FMSUBS`: the plant for subtraction | none. Go has no joined subtraction for amd64 |
  | the first line of `Dot` | `FMADDS`: the plant for addition | none |

- **J7.** Tiny model. 2 to 6 requests of 5 to 44 random tokens. Each step takes 0 to 8 tokens of each, requests in random order, with 1 to 8 threads. Each row asks for scores with a chance of one half, and in a quarter of the steps, and in half of the first steps of a round, every row asks. The first step of a round takes 8 tokens of each request. Every second request is instead an earlier one with one of its first five tokens changed, because random tokens seldom give two rows of a step the same token, position and token before, and a mistake that copies between such rows passed most seeds. A request alone uses a freshly loaded model, so that nothing kept from the group reaches it. One time in eight a request gives its blocks back and starts again. Blocks of 1, 3 and 16. Every fingerprint must equal that of the same request alone, token by token. It prints its seed and takes one. It fails if nothing was thrown away, no block came to a new owner, no step had two requests, no step had more than 32 rows, no step mixed rows that ask with rows that do not, or fewer than 30 rows a round were compared in steps with two requests or more and two threads or more. It imports `answer`, which imports `engine`: that only works from the outside package `engine_test`.
- **J8.** The pull request's own run on `ubuntu-latest` is the first real Intel or AMD chip. If the fingerprint differs there: stop and look for the cause, as for the library. Whether to keep one per type of processor is a decision for afterwards, and it goes into the PRD. The test never accepts two.
- **J10.** `make engine` finds the model that `make reference` put into `.cache/hf`, writes the ask file, runs the engine whole on 1 thread and in pieces of 7 on 4 threads, and calls `verdict runs`. `make engine-speed` makes three runs, one after the other, or those a cut-short three still lacks, adds them to `docs/evidence/engine-speed/`, and calls `verdict speed`. It never deletes or overwrites a run. The runs are not under `results/` because `make gate` of milestone 1 lets no other folder in there than its own three. `engine-speed` runs only on an Apple M1 Pro outside Low Power Mode, and before each run adds a line to `docs/evidence/engine-speed-starts.txt` (time, number, load, processor, sha256 of the engine program), committed with the runs; starts that left no run are printed, and "fast enough" passes only if each of the last three runs was started once. A list of starts with a line that is not whole, or without a start for a run, is refused before anything runs. It fills up a three that was cut short, only with the same program; a three begun with another engine, like a folder that `verdict speed` refuses, stays, and a new folder needs a pull request that says why.
- **9.** Reports the speed of every answer and what else was running. Also the average, the speed after the first token and the speed with 4 threads. Those decide nothing.
