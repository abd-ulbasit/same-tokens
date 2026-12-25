# Milestone 3, for the builders

Goes with [3.md](3.md). A throwaway version gave the numbers under [Probes](#probes). Changing a type after its
task is merged needs a pull request that says who else uses it.

## Shared types

What is not named here stays as in [2-interfaces.md](2-interfaces.md).

```go
package sums

// MultiplyFast breaks rule 1 on purpose. It takes four rows of in at a time, with two running totals for each:
// number i goes to total i mod 2, and at the end they are added. One to three rows left over go through Dot.
func MultiplyFast(weights []float32, in, out [][]float32, threads int)

package memory

type Pool struct { /* its own: all blocks, and the list of the free ones, the next to be taken first */
}

func NewPool(layers, width, positions, blocks int) *Pool // makes all blocks at once
func (p *Pool) Positions() int                           // per block
func (p *Pool) Blocks() int                              // how many there are, free or not

type Block struct { /* its own: label, users, filling, numbers */
}

// Holder is what one request holds. The zero value holds nothing.
type Holder struct {
	Blocks []*Block // in order of position
	// its own: is the last one still being filled?
}

func (p *Pool) Find(tokens []int) *Block                  // the block with exactly this label, finished or being filled, or nil
func (p *Pool) Next() *Block                              // the free block that is to be taken next, or nil
func (p *Pool) Free() int                                 // how many can be taken
func (b *Block) Filling() bool
func (p *Pool) Share(h *Holder, b *Block, tokens []int)   // a finished block, one user more
func (p *Pool) Take(h *Holder, b *Block, tokens []int)    // a free block, all NaN. tokens is its label; nil: never shared
func (p *Pool) Fill(h *Holder)                            // the last block of h is full
func (p *Pool) Stop(h *Holder)                            // finished or pushed out: all blocks go back
func (p *Pool) Check(holders []*Holder) error             // are the books right, if these are all who hold blocks?
// Block.Positions and Block.At stay. The old Take and Give go.

package engine

type Model struct {
	BreakRule1  bool // Step uses MultiplyFast. False unless somebody sets it
	Steps, Rows int  // what Step calculated since Load, counted by Step itself
	// its own fields
}

func (m *Model) Vocabulary() int // how many tokens the model knows, numbered from 0

package schedule

type Settings struct {
	Together int // most requests that run at once
	Rows     int // most rows in one step, 0 for no limit
	Threads  int
}

type Request struct {
	ID       int
	Question []int
	Length   int
	Watch    func(position int) func(part string, layer int, numbers []float32) // may be nil, and may give nil
}

// Token is one token of an answer, as soon as it is known. Milestone 4 sends it on.
type Token struct {
	ID, Token   int
	Fingerprint string
	Last        bool // the answer has its length: the request has left the line
}

// Part is what one step calculated for one request: Rows rows from Position on.
type Part struct{ ID, Position, Rows int }

type Line struct { /* its own fields */
}

func New(m *engine.Model, p *memory.Pool, s Settings) *Line
func (l *Line) Add(r Request) error              // to the end. Error if it can never be answered
func (l *Line) Len() int                         // requests that are not finished
func (l *Line) Step() ([]Token, []Part, error)   // error on an empty line. After any error the Line is not to be used again

package answer // Best and Fingerprint stay. Run, Settings and Result go

package report

type Ask struct { // new, after Watch
	Arrives []int `json:"arrives,omitempty"` // one per question: the step before which it joins the line, from 0
}

type Run struct { // new, after Values
	Broken   string     `json:"broken,omitempty"`   // "rule 1" when Model.BreakRule1 is set, read from the model after the run, else ""
	Together int        `json:"together,omitempty"` // most requests at once; 0: each question alone, with a pool of its own
	Blocks   int        `json:"blocks,omitempty"`   // Pool.Blocks(), when Together is not 0
	Counted  Counted    `json:"counted,omitzero"`   // by Step
	Steps    [][][3]int `json:"steps,omitempty"`    // per step, per request: question from 1, position from 0, rows
}

type Counted struct {
	Steps int `json:"steps"`
	Rows  int `json:"rows"`
}

package verdict

// Asked is what the log of steps is judged against. All lists have one entry per question.
type Asked struct {
	Questions        [][]int
	Lengths, Arrives []int
	Positions        int // per block: 16, and other sizes in the random orders
}

// Seen is worked out from Run.Steps, never taken from the engine's word.
type Seen struct {
	Steps, Rows    int     // empty steps not counted
	PerStep        float64 // requests per step, on average
	Shared         int     // blocks a question jumped over and had never calculated itself
	Found          int     // blocks it jumped over and had calculated before: its own, found again
	Pushed         int     // times a question lost its blocks, as far as the log shows it
	PushedInAnswer int     // of those, after its first token was known
	Again          int     // rows at positions the question had calculated before
	Crowded        int     // steps that read more blocks, counted for each question, than there are
}

type Differ struct {
	Answers, Of                  int // answers that are not those of the run compared with, and how many there are
	Fingerprints, OfFingerprints int
}

func AskTogether(want Reference) report.Ask
func Steps(asked Asked, run report.Run) (Seen, error)                             // error: the log cannot be true
func Together(want Reference, alone, again, run report.Run) (Seen, Differ, error) // error: refused
type Compared struct {
	Differ
	Token string // the first token or fingerprint that is not the same: "question 3, token 17: ...", "" without
	Lines int    // lines of layer values compared; 0 when one of the two runs has none
	Layer string // the first layer value with other bits, "" without
}

func Processors(kept, run report.Run) (Compared, error)
```

What the names leave open:

- **`omitempty` keeps the old files readable.** A file that lacks a new key is written back without it, so the strict reader still accepts the committed speed runs. A test reads them. `steps` gets one step per line: the `lines` of `internal/report/file.go` would break after every request.
- **All blocks are made at the start,** with no label, all free. So a block that was never used is taken before one that somebody could still share.
- **`Take` makes a new `Block`** around the old memory and puts it in `h.Blocks`. The old one is dead: `At` on it panics, as after `Give` today.
- **Refusing is a panic** whose text starts with `memory: `, as today. `Share` refuses: another label, a block that is being filled, a nil label. `Take` refuses: a block that is not free, a label that some block has already. Both refuse: a holder whose last block is not full, a label that is not one block longer than what the holder has, a label that does not begin with that of the holder's last block, a label after a block without one (no step needs it). `Fill` refuses when nothing is being filled, `Stop` when nothing is held.
- **`Stop`** goes through the blocks from the last to the first. One without users goes to the end of the free list if it has a label, to the front if not. A block that was being filled loses its label first. So the end of a beginning is taken before its start. `Next` gives the front of the list.
- **`Find`** goes through all blocks and compares with `slices.Equal`. No map: a second list of the same thing could go wrong by itself.
- **The clock** of `Arrives` is the loop in `cmd/engine`. It goes on when the line is empty, and that turn is written into `steps` as an empty step. It holds no time of day, so a run can be repeated exactly.
- **`Line.Step`** makes the parts and the rows in one place, calls `engine.Step` once with all rows, and only then calls `Fill`, chooses tokens and calls `Stop`. `Check` comes last. Only the row at the last known token asks for scores.

## How a step is planned

```
left = Rows, or no limit if Rows is 0
for i, r in the line, from the oldest, while i < Together and left > 0:
    if i == running:                                  # r does not run yet
        if ceil(known tokens of r / 16) > Free(): stop the loop
        running++
    while the blocks of r hold no place for its next position:
        end = next position + 16
        label = the known tokens before end, if end < number of known tokens, else none
        if a block has that label:
            being filled? r gets nothing in this step: go on with the next i
            Share it; next position = end; again
        while no block is free:
            running--; the request at that place starts again at position 0. Stop it, if it holds a block
            was it r itself? stop the loop            # not "go on": the next one does not run either
        Take the free block with the label
    r gets rows up to the end of its block, its last known token or left, whichever comes first
```

`16` is `Pool.Positions`. A known token is one of the question or of the answer so far. `Add` refuses a request with
`ceil((question + length - 1) / 16) > Blocks()`, one with no tokens or no length, and one that is longer than the model has positions. It also refuses an ID that is in the line already, a token the model does not know (below 0, or
`Vocabulary()` or more: the error names the token, its place in the question and that number), and `Settings` with which nothing
could run: `Together` or `Threads` below 1, `Rows` below 0. With two requests of one ID nobody could tell their tokens apart. Any
of the others would fail a step, or never get one, and the good requests in the line would be lost with it.

**A request can run and hold nothing:** its first block is being filled by another, so it waits. If it is pushed out then, `Stop` must not
be called, because `Stop` refuses a holder without blocks.

## The map of the model

`specs/blocks.map` is text, 1.6 MB (0.3 MB packed), made by `make specs-write` and never by hand. First line: `blocks.qnt` and its sha256. Second
line: the names of the columns. Then one line for each state, numbered from 0, the start:

```
699 | s sb - | s c - | 2 1 0 | 3 | 1 12 - | 2 | fill r2 200, stop r1 511, stop r2 1040, take r1 3 1243, take r3 3 1261
```

That is `label`, `data` and `users` of blocks 1 to 3; the free blocks; what r1, r2 and r3 hold; who is filling; then every
step the model allows and the state it leads to. Numbers are given by walking from the start, the steps of a state in the order of the alphabet:
the checker's own names for the states change from run to run, this file does not (probe, two runs).

How it is made: `quint compile --target tlaplus --main intact`, cut off what stands before the line with `MODULE`, then TLC from the
Apalache jar that `check.sh` already fetches: `java -cp apalache.jar tlc2.TLC -deadlock -workers 1 -dump dot,actionlabels map intact`, with a
configuration of `INIT q_init`, `NEXT q_step`, `INVARIANT q_inv`. 8 seconds, 26 MB, not kept. `internal/tools/storymap` turns it into the map. It
refuses a variable, a step or a line that it does not know. We also tried `quint run --mbt`: random stories as JSON, 6.3 MB for 200, and they
cannot say what is *not* allowed.

**The replay,** `TestStories` in `internal/memory`, blocks of 2 positions. One letter of the model is one block of two tokens.

| Model | Code |
|---|---|
| `take r b`, `share r b` | `Take` or `Share` with the holder of r, the block that has the name b, and the tokens of r up to there. After `Take` the name b passes to the new block |
| `fill r` | write numbers that name the beginning into the last block of r with `At`, then `Fill` |
| `stop r` | `Stop` |
| `label`, `users`, `free`, `held`, `filling` | compared after every story. `free` as a set |
| `data` | the numbers in the block, where it has a label and nobody fills it. A block being filled must hold NaN at the start |

In each state it tries all 24 steps (share and take with 3 blocks, fill, stop, for 3 requests), except share and take for a request that has its two blocks:
only the model knows that its question ends there. What the map does not list must panic and change nothing. The test
fails unless it has seen 13,908 states, 64,713 steps and 243,375 refusals, and unless the sha256 in the map is that of `blocks.qnt`.

## Files and commands

| File | Made by | Holds |
|---|---|---|
| `specs/blocks.map` | `make specs-write`, J2 | the map. `make specs` makes it again and compares |
| `reference/fingerprints.json` | J3, once, with the engine of milestone 2 | a `report.Run` of the 16 questions without layer values: 1,024 fingerprints. Where it is from: the note on J3 |
| `docs/evidence/milestone-3-probes.txt` | exists | the raw output of the probes |
| `.cache/together/*.json` | `make together` | the ask file and four runs. Not committed; GitHub keeps them with the run |
| `docs/evidence/together/` | task 7 | for this Mac and for each runner: `lscpu` or the chip's name, and what the judge printed |

```
engine ... [-together 0] [-blocks 0] [-break-rule-1]     -piece N now means: at most N rows in a step, 0 for no limit
verdict ask-together TOKENS VALUES                    > ask.json
verdict together TOKENS VALUES ALONE AGAIN RUN          prints Seen and Differ
verdict processors KEPT RUN
```

- `-together` and `-blocks` come together or not at all. Without them each question gets a pool of its own, of exactly the blocks it needs, and `arrives` is not used. `-piece` keeps its name so that `scripts/engine.sh` need not change with the code it judges.
- **Exit codes** of the two new judgements. 0: passed. 1: judged, and some bits differ. 2: refused, or could not run. So `make together` wants **exactly 0** for the safe run and **exactly 1** for the fast one. A fast run that is refused is no proof.
- **`make together`,** all in `scripts/together.sh`, with the lock of `engine.sh`: alone (`-piece 1 -threads 4`), alone again (`-piece 7 -threads 2`), together (`-together 8 -blocks 32 -piece 32 -threads 4`), the same with `-break-rule-1`. Then `verdict together` twice.
- **The questions.** Number `2i-1` is reference question `i`; number `2i` is the first 48 tokens of reference question 16, then reference question `i`. Length 64. Question `n` arrives at step `2(n-1)`. No layer values. Question 31 is reference question 16 itself, 80 tokens: exactly five blocks, of which it can share three.

## Rules of the judge

**The log,** `verdict.Steps`. It holds for every run, also in the random orders. `P` is positions per block.

| Rule | Limit |
|---|---|
| a step | each question at most once, at most `together` questions; each part inside one block, 1 row or more; `largest_step` is the most rows in one step, counted again |
| an empty step | only when every question that has arrived is finished |
| `counted` | the number of steps that are not empty, and the sum of all rows |
| when | a question not before its step in `arrives`, and never after its last row. In a run alone (`together` 0) `arrives` does not count, and each step has one question, in order, without jumps |
| the next part of a question | goes on where the last ended, **or** starts at a multiple of `P`. That is a jump. A jump forward from a multiple of `P` is sharing. Every other jump is a push-out: the question starts again at 0 and shares up to its new position. **After a push-out, a question starts again only if it had no part in the step just before** (found while building) |
| what is jumped over | after sharing, every block from the old position to the new one; **after a push-out, every block from 0 to the new position.** Each was calculated whole, in an *earlier* step, by a question with the same tokens from 0 to its end |
| **not more blocks than there are** | in each step, count the blocks its questions read. A block that a question calculated itself, and that question had a part in every step since, counts for itself. The block that a question's rows of this step lie in always counts for itself. Of the others, those with equal beginnings count once, and not at all if one with that beginning is counted already. At most `blocks` |
| the end | rows up to position question + length - 2, and `length` tokens and fingerprints |

The log cannot show every push-out: one that comes back exactly where it was, or that shares more than it lost, looks like waiting or sharing. So
`Pushed` can be too low, never too high. "In every step since" is there for the same reason: who missed a step may have been pushed out.

**The comparison,** `verdict.Together`.

| Rule | Limit |
|---|---|
| alone, both | largest step 1 and 7, and not the same number of threads |
| **alone, again** | every token and fingerprint equal to alone, or everything is refused |
| the outside | questions 1, 3, 5 ... of alone have the tokens of the reference, or everything is refused |
| something happened | `PerStep` 2 or more; `Shared`, `PushedInAnswer` and `Again` 1 or more, or refused |
| **a block with two users** | `Crowded` 1 or more, or refused. If the questions of a step read more blocks than there are, two of them read the same one |
| pass | `broken` is empty and no token and no fingerprint differs |
| **the witness,** only with `broken` = `rule 1` | question 1 has exactly one row in every one of its steps, and no jump. Its first step it has alone, and its first fingerprint that is not that of alone comes from a step that question 1 shared with another question, because a row that goes through a loop by itself is calculated as alone; there is such a fingerprint. Else refused. Then exit code 1 |
| `Runs`, `Speed`, `Processors` | refuse a run with `broken` or with `together` set |

## Planted mistakes

"Stories" is `TestStories`, "random" is `TestRandomLine`. **A plant that runs a random test gives it a fixed seed,** one that was seen to catch it. All but those marked * were tried in the probe, and what is named caught them.

| Mistake | What must fail | Task |
|---|---|---|
| `Share` leaves the block on the free list (`still_free`) | stories; random, by the books | J4 |
| `Share` of a block that is being filled (`too_early`) | stories, and **only by the refusals**: 6,066 of them | J4 |
| `Stop` keeps the label of a half-filled block (`keeps_label`) | stories. Random did not see it in 300 rounds | J4 |
| `Take` does not clear; `Take` gives a label a second time; `Stop` frees a block that has users | stories | J4 |
| Only the last block's tokens are compared, not all from 0 | stories, and random, if some questions differ in one early token only | J4, J6 |
| A step more in the model; one state cut out of the map; one letter changed in `blocks.qnt` * | the replay, or the sha256. Checked on copies in the test of `storymap` and in `TestStories` | J2, J4 |
| `end <= known` instead of `<`; a label for a block that is not full | random: another fingerprint | J6 |
| The scheduler does not wait for a block that is being filled | random: `Share` panics | J6 |
| The oldest is pushed out instead of the last; a pushed request does not go back to 0; nobody is pushed out | random | J6 |
| The one who pushed itself out: go on with the next in line | the first line by hand. Random only with some seeds: 27 of 30. **We made this mistake ourselves in the probe** | 5 |
| `Stop` for a request that holds nothing | the second line by hand. Random met it once in 3,000 rounds | 5 |
| A finished request keeps its blocks; `Fill` before `Step` | random, by the books | J6 |
| The rows of each request go to `engine.Step` in a call of their own | `counted`, in `TestCountsAreTrue` * | J6 |
| `MultiplyFast` is used without the flag | the random groups of milestone 2 * | 3 |
| The false runs of the probe, as hand-made run files: each request in a call of its own; the same, with another order for one row too; no block ever has two users, with the true and with too low a number of `blocks` | refused | J8 |
| `MultiplyFast` calls `Multiply` | its own test: other bits for four rows, the same for one to three * | 1 |
| Each rule of the judge, one step beyond | refused, one test each, and the mutation job * | J5, J8 |

## Tasks

One branch and one pull request each. **J** is the judge, never mixed with the code. Tasks of one wave touch different files and can run side by side.
**Before task 1 everything of milestone 2 is merged,** also `scripts/check-joined.sh`. The PRD wants another look at similar
projects before each milestone; the last was on 2026-12-24.

| Wave | Task | Files | Needs | Proof |
|---|---|---|---|---|
| 0 | **J1** Notebook | an empty entry in `docs/NOTEBOOK.md`, a line in `docs/evidence/README.md` | | Reading |
| 1 | **J2** Map | `specs/check.sh`, `specs/README.md`, `internal/tools/storymap`, `specs/blocks.map`, `Makefile`, Go in the `specs` job of `check.yml` | | `make specs` fails on a changed model and on a map changed by hand |
| 1 | **J3** Kept fingerprints | `reference/fingerprints.json`, `internal/verdict/processors.go`, `verdict processors`, its call in `scripts/engine.sh` and `scripts/engine-test.sh`, the file in the path list of `engine.yml` | | Two runs differ in one fingerprint, one token, one layer value: each is named. On `Darwin arm64` a difference fails `make engine`, elsewhere it is printed |
| 1 | **1** Fast sum | `internal/sums/fast.go` | | One to nine rows, 1 to 8 threads; near `Multiply`; other bits from four rows on |
| 1 | **2** Report | `internal/report` | | Old files still read; fuzz tests with the new keys |
| 2 | **3** Break rule 1, and the counters `Steps` and `Rows` | `internal/engine` | 1 | On the fast path the tiny model passes the library's layer values, and four requests with one row each differ from alone. Off when nobody sets it. `Steps` and `Rows` start at 0: several requests in one call are one step, the same rows in calls of their own are more steps and as many rows; an empty, refused or panicking call counts nothing |
| 2 | **J5** The log | `internal/verdict/steps.go` | 2 | The first table of rules |
| 3 | **4** Blocks | `internal/memory`; the four places in `internal/answer/request.go`; the pool in `cmd/engine/run.go`; the tests in `internal/engine` and `internal/answer` that make a pool | 3 | Order of the free list; a dead block; `Check` finds each kind of wrong book |
| 3 | **J8** The comparison | `internal/verdict/together.go`, `runs.go`, `speed.go`, `cmd/verdict` | J3, J5 | The second table of rules |
| 4 | **J4** Stories | `internal/memory/stories_test.go` | J2, 4 | Its plants |
| 4 | **5** Line | `internal/schedule` | 4 | Small lines by hand, see below |
| 5 | **J6** Random line | `internal/schedule/random_test.go`, `scripts/check-joined.sh` (its list of packages) | J5, 5 | Its plants |
| 6 | **6** Command | `cmd/engine`; `answer.Run` goes; `internal/schedule` in the path list of `engine.yml` | 2, J6, J8 | The tiny questions, alone and together, through the program. `make engine` as before |
| 7 | **J7** Real check | `scripts/together.sh` and its test, `Makefile`, `.github/workflows/together.yml`, `engine.yml` keeps its run files | J8, 6 | Each fails: the fast run is safe, the safe run is fast, one fingerprint changed, 200 blocks (nobody pushed out), `-together 1` |
| 8 | **7** Real runs | `docs/evidence/together/` | J7 | Here, and three runs on GitHub, all published |
| 9 | **8** README and fresh clone | `README.md`, `docs/milestones/3.md` | 7 | An agent that knows only the README repeats "Done when" |

Notes for single tasks:

- **J2.** Any change to `blocks.qnt`, also in a comment, needs `make specs-write`. `specs/README.md` must say so, because the owner's exercise changes the model: `make check` fails until it is put back.
- **Where `reference/fingerprints.json` is from.** It is `docs/evidence/engine-speed/speed-001.json` without its layer values. That run was
  made by the engine of commit 4ade963, program sha256 `002f57657b3e12a61080e970256a0e556757587cc7c4f1f6efa7a37e906cf801`, on an Apple M1 Pro. The command:

      awk '/^"values":\[/ {print "\"values\":[]}"; exit} {print}' docs/evidence/engine-speed/speed-001.json > reference/fingerprints.json

- **J3 comes before 4 and 6 on purpose.** These fingerprints are the last word of the old loop. Take them from a program whose commit is on `main`. **Replacing the file** later is allowed only when a sum is meant to change: in a pull request of its own that gives the reason, and only if the new engine passes the library's tokens and layer values.
- **5.** Lines by hand, blocks of 2 positions, 8 at once, no limit of rows, all there from the start. The test compares the parts of every step, not only the answers.

  | Blocks | Questions, and lengths | What happens |
  |---|---|---|
  | 2 | `[20]` 2, `[1 2]` 2, `[22]` 1 | In step 2 the second pushes itself out. The third must have no row in that step |
  | 5 | `[20 2 3]` 1, `[1 2 3]` 2, `[22 2]` 3, `[1 2 3]` 1 | The fourth runs, waits for the second and holds nothing. In step 2 the third pushes it out, and then itself too |

  Also: a question of exactly two blocks asked twice; a request that needs every block, and one that needs one more, which is refused; `Rows` 0.
- **4.** `cmd/engine` makes one pool for the longest possible question today, 512 blocks. Made at once that would be about 380 MB, so from here on each question gets a pool of `ceil((question + length - 1) / 16)` blocks. The old plants of `internal/memory` and of the loop in `answer` (11 today) change with the code they plant into, in 4 and in 6. The reviewer checks that every mistake is still there and still caught. The tests of `answer.Run` move to `schedule` the same way. **One test in `internal/engine` still gives `Step` a whole question of 40 tokens in one go:** the new line never sends more than a block of one request, so `make engine` no longer does it.
- **J6.** `TestRandomLine`: tiny model, 50 rounds, 2 to 8 requests of 1 to 64 tokens, answers of 1 to 20, arrivals at steps 0 to 29, blocks of 1, 3, 8 and 16, a limit of blocks between what the largest request needs and what all need, 1 to 8 together, 0 to 40 rows (0: no limit), 1 to 4 threads. The limit of blocks is drawn more often near its low end (`largest + IntN((all - largest) / (1 + IntN(4)) + 1)`): drawn evenly, a run can have a single push-out in an answer, and so some run none. A third of the questions leaves a common beginning at a random place, a third has one early token changed, a third is the common beginning, cut somewhere; one length in three is a multiple of the block. "Length" is here that of the question, and "early" is among its first 20 tokens. Then one question in four, from the second on, is replaced by an earlier one followed by the start of its answer, sometimes one token more, cut to 64: the next turn of a talk. "Alone" goes through `engine.Step`, one row at a time, not through the line. After every step: `Check`, which the line calls; the numbers of every finished block that is held are the same as when it was filled; every part lies in a block that only its request holds; the numbers of every position a request has read are those of alone, bit for bit; no more requests run than are in the line, one that does not run holds nothing, and no step has more rows than the limit. Every run also goes through `verdict.Steps`, which must not refuse it. It fails if there was no push-out in an answer, no shared block, no waiting, no part cut by the row limit, no request that shared a block after it was pushed out, or if a run takes more than 30 steps and 20 for each of its tokens, or more steps with a line than the sum of question + length - 1 over its requests (the oldest gets a row in each and is never pushed out). Waiting is a request that runs and gets no row in a step that had room. A seed can draw rounds in which one of those things never happens, so after 50 rounds the test goes on until it has seen each, at most 200 rounds; `TestCountsAreTrue` goes on after 5 until a step had two requests, at most 50. Every round is compared in full, so this hides no failure. 100 rounds took 40 seconds with the race detector on two threads (probe).
- **J7.** `make together` gets a workflow job of its own, with a time limit of 60 minutes. That is a guess: nobody has timed a runner. Task 7 writes down how long it took and sets the limit to three times that. `together.sh` must also find the line `path: the one that breaks rule 1 on purpose` in what the judge prints for the fast run: a fast run whose file does not say that it broke rule 1 gives exit code 1 without the witness being asked. Before that part it prints a heading which says that `differ` is what we want to see there.
- **7.** If the runner differs from the Mac: `make together` compares only runs of one machine, so it must still pass. Take the `whole.json` that GitHub kept and one from the Mac: `verdict processors` names the first layer value with other bits. Look at `math.Exp` first, which has a second path on chips with joined instructions. Publish, and change nothing in the PRD's promise.
- **For milestone 4.** `Part` cannot show every push-out, for the reason under the rules. A server that reports them needs a count in `Line`. In milestone 5 `sametokens` learns to compare fingerprints with our engine, and must catch the fast path (moved from milestone 4, see the [PRD](../PRD.md#milestones)). Choosing by temperature, seed and position comes in milestone 4 too, not in milestone 3 as [2.md](2.md) says.
- **6.** The clock is a loop: add everyone whose step has come, then `Line.Step` if the line is not empty. The code that collects layer values moves here from `answer`. When a watched position is read again after a push-out, the newer layer values replace the older part by part: the second reading may have no scores, because its token is no longer the last one known, and those of the first reading must not be lost. `engine` refuses a watched position before the question's last token: it never has scores, and no line at all if its block is shared. All places of the reference are from that token on. After the run, a watched position without a line of every part ends the run with no file. The clock is read for both ends of every time, and for a question alone it starts before its pool is made. An arrival above 1,000,000 is refused, because every step of an empty line is a line of the run file. `-blocks` above the blocks that all questions could use, each with its own, is refused, because all are made at the start (234 for the 32 questions, so the run with 200 is allowed). J8 comes before 6, because until then `verdict runs` and `verdict speed` pass a run that says it broke rule 1.

## Probes

**Owner: write your prediction for milestone 3 into the [notebook](../NOTEBOOK.md) before you read on.**

2026-12-24, M1 Pro, two threads, load 11 to 45, throwaway code. [Raw output](../evidence/milestone-3-probes.txt). SmolLM2-135M, the 32 questions above, 2,048 tokens.

| Run | Steps | Rows | Requests per step | Shared, found again | Push-outs | Crowded steps | Seconds | Answers changed | Fingerprints that differ |
|---|---|---|---|---|---|---|---|---|---|
| alone, one row a step | 3,492 | 3,492 | 1 | 0 | 0 | | 228 | | |
| together, 8 at once, 32 blocks, 32 rows | 346 | 3,315 | 6.2 | 66, 6 | 12, all in an answer | 198 | 119, 75 | 0 of 32 | **0 of 2,048** |
| the same on the fast path | 346 | 3,315 | 6.2 | 66, 6 | 12 | 198 | 129, 62 | **0 of 32** | **2,046 of 2,048** |

The 16 answers of the reference were right in "alone". The second number of seconds is a second run, with all blocks made at the start: the
same steps, row for row. The seconds do not say which path is faster: other programs were running.

- **Question 1 on the fast path:** equal to alone for the 2 tokens before it shares a step, different in all 62 after.
- **False runs against the rules** (tiny model, same lengths). Each request in a call of its own: 1,984 fingerprints still differ, but none of question 1, refused. The same with another order for single rows: question 1 differs in 64 of 64, also in the first 2, refused. No block ever has two users: 0 crowded steps, refused.
- **Why the rule about blocks is stricter than "equal beginnings count once":** an engine that never gives a block two users, has 36 blocks and says 32, passes that one, with 31 blocks counted. Counted as in the rule it has 36, and is refused. 40, 44, 48 and 56 blocks are refused either way.
- **Right runs are not refused:** 6,000 random lines, half of them with all blocks made at the start, 0 different, 0 refused by the log rules.
- **The stories** took 0.6 seconds, 5 with the race detector.
- **How many blocks?** 24 gave 24 push-outs, 32 gave 12, 40 gave 5, 48 gave 1, 56 gave none. If a request starts as soon as one block is free, 32 give 77.
- **The main sum,** best of 25, billion multiply-adds a second for four rows: safe 4.3; two rows with 8 totals each 4.4; two with 4 totals 4.6; four with 4 totals 4.4; **four with 2 totals 5.8**.
- **The fast path and the tests of milestone 2** (tiny model): the library's tokens and layer values pass. All five tests for equal bits fail.
