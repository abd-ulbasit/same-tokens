# Milestone 2, for the builders

Goes with [2.md](2.md). The types below compile, with empty bodies. Changing one after its task is merged needs a pull
request that says who else uses it.

## Shared types

One job each: `weights` reads the file. `sums` has every sum. `memory` hands out blocks. `engine` turns rows into scores.
`answer` turns scores into tokens. `report` is what the engine writes and the judge reads. `verdict` judges and runs nothing.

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

type Pool struct{ Layers, Width, Positions int } // Width: numbers per position, 3*64. Positions: per block, 16

type Block struct { /* its own fields */
}

func (p *Pool) Take() *Block                                     // every number is NaN, on reuse too
func (p *Pool) Give(b *Block)                                    // back on the free list
func (b *Block) At(layer, position int) (keys, values []float32) // position counts from the start of the question

package engine

type Sizes struct {
	Width, Queries, Keys, HeadWidth, Layers, Wide, Vocabulary, Positions int
	AngleBase                                                            float64
	Small                                                                float32
}

var SmolLM2 = Sizes{576, 9, 3, 64, 30, 1536, 49152, 8192, 100000, 1e-5}

type Row struct {
	Token, Position int             // positions count from 0
	Blocks          []*memory.Block // from position 0 on. Step writes at Position and reads all up to Position
	WantScores      bool
	Watch           func(part string, layer int, values []float32) // may be nil; values may be read only during the call
}

type Model struct { /* its own fields */
}

func Load(file []byte, s Sizes) (*Model, error)
func (m *Model) Step(rows []Row, threads int) (scores [][]float32, err error) // one per row, nil where not wanted

package answer

type Settings struct {
	Length, Threads int
	Piece           int                     // most rows of the question in one Step, 0 for all
	Watch           func(position int) bool // rows whose step values are wanted, may be nil
}

func Best(scores []float32) int           // lowest token number on a tie
func Fingerprint(scores []float32) string // first 8 bytes of SHA-256 over the raw bits, lowest byte first
func Run(m *engine.Model, p *memory.Pool, question []int, s Settings) (a report.Answer, steps []report.Step, largest int, err error)

package report

type Step struct {
	Question, Position int     // question from 1, position from 0
	Part               string  // embed, normalize, value, attention, gate, layer, scores
	Layer              int     // from 0
	Every              int     // Values holds every n-th number of the row; the engine writes all, so 1
	Largest            float32 // largest absolute number of the whole row
	Values             []float32
}

type Answer struct {
	Tokens       []int
	Fingerprints []string // one per token, 16 hex digits
	First, Last  float64  // seconds from sending the question to the first and to the last token
}

type Run struct {
	SHA256               string // of the model file that was loaded
	Threads, LargestStep int    // LargestStep: most rows in one Step, counted, not configured
	Load                 float64
	Answers              []Answer
	Steps                []Step
}

func Write(w io.Writer, r Run) error
func Read(rd io.Reader) (Run, error)

package verdict

type Reference struct {
	SHA256    string
	Questions []struct{ Prompt, Answer []int }
	Tolerance float64
	Steps     []report.Step
}

func Read(tokens, steps io.Reader) (Reference, error)
func Steps(want, got []report.Step, tolerance float64) error // names the first question, layer and part that is off
func Runs(want Reference, first, second report.Run) error
```

What the names leave open:

- `Step` checks its input: token and position in range, enough blocks, a `Position` no other row of the same blocks has. It returns an error, never a wrong score.
- `Step` may use threads for whole rows of `Multiply` only. `sums` never starts a second thread for one sum.
- `Watch` is part of the engine, not of the sums. The parts, in order: `embed`, then per layer `normalize`, `value`, `attention`, `gate`, `layer` (the row after step 6), then `scores`. In the library: the token table, `input_layernorm`, `v_proj`, `self_attn`, `mlp`, the whole layer, the scores.
- `Load` refuses a tensor that is missing, extra, of another shape, or holds a number that is not finite. Weights are bfloat16, the top half of a float32: `math.Float32frombits(uint32(b) << 16)` is exact.
- `Run` stores the last answer token nowhere: 64 tokens need 63 steps after the question. The last position of question 16's answer is 80 + 62 = 142.
- Every result from `math` goes through `float32( )` before anything else touches it.

## The file reader

A safetensors file is 8 bytes of header length, a JSON header, and the numbers. `Parse` reads the header token by token with
`json.Decoder` and `UseNumber`, not into a struct: a struct keeps the last of two equal names and accepts other upper and
lower case. It never asks for more memory than a small multiple of the file. Every case below is a seed of the fuzz test and
must give an error:

- header length past the end, near 2^63 and near 2^64; an empty and a cut-off file; anything but spaces after the header's last bracket
- the same tensor twice; the same key twice inside a tensor; an unknown key; `DTYPE` or `Shape`; a key missing
- `null` for a tensor, a shape or the offsets; a number written as `1.0`, `1e3`, `"1"` or with a minus sign
- a shape that is missing, empty, holds 0, or whose product overflows
- one or three offsets; begin after end; past the end; begin or end odd
- size and shape that disagree; overlapping tensors; a hole between two; bytes after the last one
- any number type but `BF16`; `__metadata__` that is not text to text

The real header must pass: 272 tensors in 30,528 bytes of header.

## The judge's rules

| Rule | Limit |
|---|---|
| tokens | every one equal, 16 questions, 64 each. Tiny model: 6 questions, 24 each |
| step values | for each part: largest difference / `Largest`, the largest number of the whole row in the reference. Tiny 5e-6, real 2e-5. The limit is written in the reference file. A missing or an extra part is an error |
| second run | `LargestStep` and `Threads` both differ from the first run. Then every fingerprint is equal, and each run has 1,024 |
| model file | both runs report the sha256 in `reference/tokens.json` |

**The library may differ on an Intel runner.** `make reference` compares tokens exactly and step values within the same limits.
On this Mac the library differs from itself by up to 6.6e-7 (tiny, first weights) and 4.7e-6 (real) when it does attention
another way. If a runner goes over a limit, that is a finding: stop and look, do not raise the limit.

## Tasks

One branch and one pull request each, under 300 changed lines without data. **J** is the judge. Before all of them:
milestone 1's tasks 1 (Go checks) and 3 (questions, also in `reference.py`), and J1. Tasks in one wave touch different files.

| Wave | Task | Files | Proof |
|---|---|---|---|
| 0 | **J1** PRD | `docs/PRD.md` | Reading |
| 1 | **J2** Tiny model | `reference/reference.py`, `reference/tiny/` | `make reference` answers again from the committed weights: tokens exact, step values within the limit. One changed number fails |
| 1 | **1** Read the file | `internal/weights` | Every seed above. Mistake: shift by 15 bits |
| 1 | **2** Sums | `internal/sums` | Small results worked out by hand; 1 to 8 threads; 1, 2, 3, 7, 8, 9 rows. Mistake: position 0 rotates |
| 1 | **3** Blocks | `internal/memory` | A block is all NaN after `Take`, also the second time. Mistake: only the first time |
| 1 | **4** Report | `internal/report` | Write, then read, gives the same. Fuzz test |
| 2 | **J3** Real step values | `reference/reference.py`, `reference/steps.json` | As J2, for question 16, positions 79 and 142. About 220 KB |
| 2 | **J4** Verdict, with the limits | `internal/verdict`, `cmd/verdict` | Each refused: one wrong token, one value just over the limit, a missing answer, a missing part, a second run with the same step or threads, another sha256. Mutants |
| 2 | **J5** Joined instructions | `scripts/check-joined.sh` | The plants below |
| 2 | **J6** Plants | `scripts/plant.sh`, `plants/`, `Makefile` | A plant that no test catches, and one that does not compile: both make the script fail |
| 2 | **5** Load | `internal/engine/load.go` | Wrong shape, missing and extra tensor, NaN in a weight |
| 3 | **6** Step | `internal/engine/step.go` | Tiny step values, at the end of the question |
| 4 | **7** Answer | `internal/answer` | Tiny tokens, and step values at the end of the answer |
| 4 | **J7** Random groups | `internal/engine/random_test.go` | The two wrong sums, and a rebuild that forgets position 0 |
| 5 | **J8** One fingerprint | `internal/answer/fingerprint_test.go` | The order of the last three additions changed: it fails |
| 5 | **8** Command | `cmd/engine` | The tiny questions through the program |
| 6 | **9** Real run | `Makefile`, `.github/workflows/engine.yml`, `docs/evidence/` | `make engine` on this Mac and on a runner. The speed rule, measured as the PRD says. **Under 10: stop** |
| 7 | **10** README and fresh clone | `README.md`, `docs/milestones/2.md` | An agent that knows only the README repeats "Done when" |

Notes for single tasks:

- **J2.** `LlamaConfig` with 64 tokens, width 64, 4 queries, 2 keys, head width 16, 2 layers, widened to 80, base 100,000, 0.00001, shared token table, `initializer_range` 0.15, seed 1. Normalize weights: 0.5 plus a random number from 0 to 1. Then the token table, `o_proj` and `down_proj` times 0.2, and all saved as bfloat16. Six questions of 1, 2, 5, 12, 23 and 40 random tokens, 24 answer tokens each. Two keys are needed: with one key the wrong-key mistake passed. Commit the weights; do not make them again on another machine, only the answers.
- **J2, J3.** The library must go as `reference.py` does it now, with its cache, one token at a time.
- **J5.** `go build -gcflags=-S` on every engine package by name, for arm64 and for amd64 with `GOAMD64=v3`. Fail on any instruction that starts with `FMADD`, `FMSUB`, `FNMADD`, `FNMSUB`, `VFMADD`, `VFMSUB`, `VFNMADD` or `VFNMSUB`. Fail also if the listing has no `FMULS` (arm64) or `MULSS` (amd64): then it looked at nothing. Do not use `go tool objdump`: on amd64 it found 0 where the listing has 1.

  | Take `float32( )` away from | arm64 | amd64 v3 |
  |---|---|---|
  | `a*sin` in `b*cos + a*sin`, in `Rotate` | `FMADDS` | `VFMADD231SS`: **the plant for amd64** |
  | `b*sin` in `a*cos - b*sin`, in `Rotate` | `FMSUBS`: the plant for subtraction | none. Go has no joined subtraction for amd64 |
  | the first line of `Dot` | `FMADDS`: the plant for addition | none |

- **J6.** One text file per plant, `plants/NAME.txt`, so that two tasks never touch the same one: the file to change, the old text and the new text (or a whole new file), and the test that must fail. The old text must occur exactly once. The script copies the source to a temporary folder, changes it there and runs `go vet`: a plant that does not compile is an error, not a catch. Then the test must fail. `make check` runs all plants and `check-joined.sh`. Tasks 6, 7, J7 and J8 each bring the plants from the table in [2.md](2.md) that belong to them; J6 brings those for the tasks of wave 1.
- **J7.** Tiny model. 2 to 6 requests of 5 to 44 random tokens. Each step takes 0 to 8 tokens of each, requests in random order, with 1 to 8 threads. One time in eight a request loses its blocks and starts again. Blocks of 1, 3 and 16. Every fingerprint must equal that of the same request alone, token by token. It prints its seed and takes one. It fails if nothing was thrown away or no step had two requests. Two of its plants replace the file with `Multiply`: one splits each sum between the threads, one joins the eight totals as `((0+1)+(2+3)) + ((4+5)+(6+7))` for two or more rows. The third plant is in the test's own bookkeeping, where a request starts again at position 1.
- **J8.** This Mac and emulated amd64 gave the same value. If a real chip does not, keep one per type of processor and write it down.
- **9.** Reports for one and for four threads: the speed of every answer as the PRD measures it, the slowest of them (with one thread it decides), the average, the speed after the first token, the load, and what else was running. `make engine` finds the model in `.cache/hf` and fails if it is not there.
