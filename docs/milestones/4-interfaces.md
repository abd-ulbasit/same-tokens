# Milestone 4, for the builders

**Owner: this whole file gives results away. Write your prediction for milestone 4 into the [notebook](../NOTEBOOK.md) before you read on.** The rules below say
what each wrong version must show, and [Probes](#probes) what our tries gave.

Goes with [4.md](4.md). A throwaway version of all of this gave the numbers under [Probes](#probes). What is not named here stays as in
[3-interfaces.md](3-interfaces.md). Changing a type after its task is merged needs a pull request that says who else uses it.

## The size of the engine

**What counts:** every line, comments too, tests not, of every package of ours that `go list -deps ./cmd/engine` names. That is how it was
counted until now: 2,013 lines at commit 4ade963, 2,959 before this milestone. The program that writes run files for the judge stays in
the count. Leaving it out would give room without making anything smaller.

| | Lines | |
|---|---|---|
| Before | 2,959 | `sums` 303, `weights` 355, `memory` 393, `engine` 479, `schedule` 329, `answer` 38, `report` 332, `cmd/engine` 730 |
| **Cut 1: reading model files we do not know** | -325 | `weights` goes (355 lines), `engine` grows by 38 and `cmd/engine` loses 8. It takes the one file whose sha256 `Sizes` names and refuses any other before it reads it. Then no byte of it can be damaged or hostile, and the lines that looked for that have no work left |
| **Cut 2: a run file with a temporary name** | -16 | The file is made under its own name before the run, and only if it is not there (`O_EXCL`). It is removed when the run fails. An engine that is killed leaves an empty or half file. See below. 41 was expected: the cut saved 19, because the engine looks whether the file is still its own, and 3 lines came back so that a failed write names the file |
| **Cut 3: the line number in a file that is not JSON** | -19 | `report.atLine`. The same files are refused. The error still says what is wrong and in which file. Where a well-formed file differs is still said to the byte |
| **Cut 4: the second check of a question** | -2 | `schedule.Fits` is the one place |
| **Cut 5: the progress lines** | -12 | `cmd/engine` no longer says on the error output which question is done. A run of minutes shows nothing. `TestProgressTogether` and the plant `command-progress-without-count` go with it. The test that the load is read before the first question looks at the clock of the first question |
| **Cut 6: checks with no work left** | -30 | Found by the review of cuts 2 to 5. `report` no longer looks for numbers that are not finite: JSON cannot hold them. `engine.Load` leaves a missing tensor to the check of its shape. `sums.Shares` leaves an empty row to Go's own panic. `addShare` is written out where it was used |
| **After wave 1,** made and counted | **2,555** | `sums` 300, `memory` 393, `engine` 510, `schedule` 340, `answer` 38, `report` 293, `cmd/engine` 681 |
| New | +375 | see the budgets |
| **All of it, with the new lines as counted in the throwaway version** | **2,930** | **70 lines of room** |

**Budgets.** What the throwaway version needed, and a tenth more. The reviewer counts. A task that needs more says so in its pull request before it is merged.

| Task | 2 Choosing | 3 Wire | 4 Line | 6 Serve | 7 Command | Sum |
|---|---|---|---|---|---|---|
| Counted | 48 | 88 | 12 | 148 | 79 | 375 |
| **Budget** | **53** | **97** | **13** | **163** | **87** | **413** |

2,555 and 413 are 2,968. **Wave 1 had to end at 2,587 or less, or we would have stopped there.** If the sum of what is merged and the budgets that are left passes 3,000 later, we stop at that task and decide with real numbers.

**As built: `internal/answer` has 58 lines more, 5 over its budget, and `internal/wire` has 103, 6 over.** The rows above are what the throwaway version counted, with one `wire` that also read token lines and states.
That reading is now `internal/listen`, 59 lines, which is not counted. The rule is the one from before, `go list -deps ./cmd/engine` with `wire` and `serve` always: **the engine's program never reads a token or a state**, it only writes them.

**The number that decides,** with 263 lines of budget left for tasks 4, 6 and 7:

| The engine after tasks 1, 1b and 2 | With `wire` as built | With the readers back in `wire` (147 lines) |
|---|---|---|
| 2,613 | **2,979** | 3,023 |

Above 3,000 this design says to stop and decide. So it is the readers that stand outside, and the sixth cut, that keep the sum below it.

**With everything in it was 3,054, then 2,987, and after the review of `serve` it is 2,997.** The line took 16 lines (budget 13), `serve` 202 (163) and the command 120 (87). So we stopped at the command and looked for what is said in more words than it needs. No feature went, no check, and nothing moved to another package:

| Simpler | Lines | How |
|---|---|---|
| The load | -20 | `uptime` prints it on macOS and on Linux, so one way to read it is enough. It takes only numbers with a point, where the old one also took `1e3`. On a system without `uptime` there is no run, as before without `sysctl` or `/proc` |
| The flags | -22 | One list of what is refused, in place of three functions and a table. The same is refused. A missing `-sizes` is now called a wrong one |
| The run file | -19 | Its keys are a list and a loop. Two checks of one loop each, and one write, stand where they are used |
| Arrivals | -6 | An ask file without arrivals gets zeros once, in place of a function that is asked each time |

The review of `serve` then cost 10 lines: an answer is cut, not ended, when its reader closes the sending side, and the program reads its own file before the model. **There are 3 lines of room,** and the tasks that are left change nothing in the engine. **Not taken:** the reading of the load out of the engine. The scripts would have to hand it over, and they belong to the judge.

The router is no part of the engine and is not counted: 257 lines with `cmd/router`, and it uses `wire` and `listen`.

The six cuts came in wave 1, before anything was added, and the four simpler ones with the command. Nothing moved to another package, no comment went, no two statements share a line. **`make check` counts from task J2 on and fails
above 3,000.** It counts `internal/wire` and `internal/serve` as soon as they are there, also before `cmd/engine` uses them. The limit does not move.

**Cut 2 is as strict as before.** `engine-speed.sh` looks for `.tmp-` files, which an engine leaves when it is stopped while it saves. That look stays, and a second one comes (**J2b**, before the cut): at the same place and before anything runs, any file that does not end with `}` and a new line is named. A run file
that was cut off after any byte ends otherwise and is refused by `report` (tried at every byte of one), so the same case is seen under the new name. New: an engine that is stopped while it calculates leaves an empty file too, and somebody has to take it away.

**If that is not enough,** one small product feature is left that no check and no later milestone needs: the 30 seconds after which a stuck reader is cut off, about 5 lines. The limit of 64 requests and the counters in `/state` stay: milestone 5 needs them, and the numbers of the requests come from one of them.
Then we stop and tell the owner. **Not taken: layer values out of the run files** (150 lines). A separate program would no longer judge them, so it would need the owner's yes.

## Shared types

```go
package answer // Best and Fingerprint stay

// Choose picks the token for position, which counts from the first token of the question. Temperature 0 is Best.
func Choose(scores []float32, temperature float64, seed uint64, position int) int
func Random(seed uint64, position int) float64 // from 0 up to, not including, 1

package engine // Sizes gets one field

type Sizes struct { /* as before */ File string } // the sha256 of the one file with these sizes

package schedule

type Settings struct { /* as before */ BreakRule4 bool }           // positions for Random count from the request's first new token
type Request struct { /* as before */ Temperature float64; Seed uint64 }
type Line struct { /* its own */ Pushed int }                      // times a request that held blocks lost them
func Fits(question []int, length, positions, vocabulary int) error // could a model of this size ever answer it?

package wire // what goes over HTTP. No function here opens a connection

type Question struct {
	Tokens      []int    `json:"tokens"`
	Length      int      `json:"length"`      // new tokens wanted
	Temperature float64  `json:"temperature"` // 0 or more
	Seed        uint64   `json:"seed"`
}
type Token struct {
	Position    int    `json:"position"` // from 0, the first token of the question
	Token       int    `json:"token"`
	Fingerprint string `json:"fingerprint"`
	Engine      string `json:"engine"` // the start mark of the engine that calculated it
}
type State struct {
	Engine     string `json:"engine"`     // start mark: random, another one after every start
	Conditions string `json:"conditions"` // equal on two engines that must give the same bits
	Broken     string `json:"broken"`     // "", "rule 1" or "rule 4"
	Waiting    int    `json:"waiting"`    // requests that are not finished. The kills read it right before a kill
	Questions  int    `json:"questions"`  // taken since the start
	Read       int    `json:"read"`       // tokens in them
	Written    int    `json:"written"`    // tokens chosen
	Steps, Rows, Pushed int               // lower case in JSON
}
const Conditions = "Engine-Conditions" // the header with State.Conditions in it
const Limit = 128 * 1024               // the most that is read of a question or a state
func ReadQuestion(body io.Reader) (Question, error)
func Strict(data []byte, value any) error // takes data only when value, written again, gives the same bytes

package listen // reads what an engine says, for the router and the kills. No part of the engine's program

func ReadToken(line []byte) (wire.Token, error) // error without a new line at its end.
func ReadState(body io.Reader) (wire.State, error)

package serve

func New(m *engine.Model, l *schedule.Line, start wire.State) *Server // start: Engine, Conditions, Broken. No counter in it
func (s *Server) Handler() http.Handler
func (s *Server) Run() error // the one goroutine of the Line. Ends only when a step failed

package rescue

type Router struct {
	Engines  []string      // host:port
	Patience time.Duration // how long to look for an engine that takes the question
	Log      *log.Logger
}
func (r *Router) ServeHTTP(w http.ResponseWriter, request *http.Request)

package kills // the record of a run of kills: types, and a strict reader and writer as in report

type Run struct {
	Where   string      // "processes" or "pods". The judge is told too, and refuses the other
	Length  int
	Alone   [2][]Answer // the same questions, asked of each of the two engines of the first kill, one at a time
	Kills   []Kill
}
type Answer struct {
	Question    int // from 1
	Temperature float64
	Seed        uint64
	Lines       []wire.Token // as they came
	Problem     string       // why it stopped early, "" when it did not
	Wait        int          // milliseconds between the last line of one engine and the first of the next
}
type Kill struct {
	Victim, Survivor string     // start marks
	Conditions       [2]string  // of the two
	Broken           string     // of both, or "rule 4, one of two" and so on
	Last             wire.State // of the victim: asked right before the kill, with nothing in between
	Signal           int        // processes: from the wait status
	Pod              string     // Pods: "uid phase exitCode reason restarts", the kubelet's words
	Before, After    wire.State // of the survivor
	Next             string     // start mark of the engine that took the victim's place
	Answers          [4]Answer
}
```

## The engine over HTTP

Two endpoints. `engine -serve ADDRESS -model FILE -sizes NAME -together N -blocks N [-piece 0] [-threads 1] [-break-rule-1] [-break-rule-4]`.
`-serve` goes without `-ask` and `-out`. The port opens when the model is loaded, so whoever can connect gets an answer.
`-break-rule-4` is refused without `-serve` (an ask file has no temperature) and together with `-break-rule-1`, so that a broken version breaks one rule only, and `State.Broken` needs no fourth value.

**`POST /answer`** takes one `Question` and gives one line of JSON for each token, as soon as it is chosen.

```
{"tokens":[19556,28,339],"length":3,"temperature":0.8,"seed":7}
{"position":3,"token":5248,"fingerprint":"0123456789abcdef","engine":"CCB6LUOXNLE2BYAB"}      (made-up numbers)
```

- **A continued request is an ordinary one.** `tokens` is the question and the answer so far, `length` is what is missing. There is no field for
  "where the question ended". The position of a token is the number of tokens before it, and that is the same in both cases. A field
  that does not exist cannot be wrong.
- **A question, a token line and a state must stand exactly as `json.Marshal` writes them**, without spaces, so that one comparison refuses a missing, doubled or misspelled field. No pointers are needed: a missing number is written again as 0 and differs.
- **All four fields are needed**, also a seed at temperature 0. An unknown field, something behind the JSON or a body above 128 KiB is refused.
- **There is no line that says "end".** An answer is complete when it has its length. A connection that ends before is a broken answer, whatever the reason.
- **The status and the header come at once,** when the question is in the line, not with the first token. So the router knows that it was taken, and does not count a long wait as "nobody there".
- **Status.** 400: the question is wrong (`Fits`, blocks, a negative temperature). 503: 64 requests are in the line already. Both in words, nothing calculated.
- **The fingerprint** is over the scores before temperature. It is always there: it costs one SHA-256 a token.

**`GET /state`** gives `State`. It is also the sign that the engine is ready. `Conditions` is `model=SHA program=SHA system=OS/ARCH`, 16 digits of each sha256, and
`broken=1` or `broken=4` behind it. The program's sha256 is taken from its own file. It does not name the type of processor: on Linux arm64 the
system does not say it. Who mixes types behind one router is not covered by the promise.

**Between the goroutines.** The `Line`, the pool and the counters belong to the goroutine of `Run`. An HTTP goroutine never touches them. It passes a
note, a function, over one channel, and `Run` runs all waiting notes between two steps: join, or read the state. With nobody in the line `Run` waits
for a note. Each request has a channel with room for its whole answer, so `Run` never waits for a reader. A reader that takes nothing for 30 seconds is cut off.
Notes go before steps, so very many who ask for `/state` slow the line down. 128 at once were tried: it never stopped.

**The reader goes away.** A reader that closes its sending side counts as gone, and its answer is cut. The HTTP goroutine ends, and **the request is finished all the same.** Its tokens go into its channel, which nobody reads. That costs work and changes no answer. Nothing in the line can be taken out, so what milestone 3's model says about `stop` stays as it is.
An abandoned request keeps its place among the 64 until its answer has its length. 64 of them with 64 tokens each, at about 20 tokens a second, are 3 to 4 minutes in which a new question gets 503. The router then asks the other engine, and gives up after `Patience` when that one is full too. Longer answers block it longer.
An engine that the router left while it was alive has such a request as well. We do not mend it.

**A failed step ends the program,** with exit code 2. The line cannot be trusted after it. There is no polite end for signal 15 either: one way to
stop means one way to test.

## Choosing at a temperature

```
random  = the first 8 bytes of SHA-256(seed, position), read as a whole number, its 53 highest bits, divided by 2^53
weight  = float32(e^((score - highest score) / temperature)), for each token, in 64 bits up to the rounding
total   = all weights added in 64 bits, token 0 first
the token is the first at which the running sum, added again in the same order, is above random * total
```

Seed and position are 8 bytes each, lowest byte first. Of the result, the first 8 bytes are read highest byte first: the first byte counts most. [SHA-256](https://csrc.nist.gov/pubs/fips/180-4/upd1/final) is a published function with known answers, it is in Go's and in
Python's standard library, and anybody can repeat a single choice by hand. A generator with a state would have to be wound forward.

- **The end of the sum.** `random` is at most 1 - 2^-53. So `random * total` stays below `total` also when it is rounded, and the second pass adds the same numbers
  in the same order, so it reaches `total` exactly. There is always a token. If not, a score was not a number, and that is a panic. No "take the last one".
- **Rounded once to 32 bits,** as every other result of Go's `math`: `Exp` gives other 64-bit results on arm64 than on amd64. After rounding we saw no difference: every seventh number from -104 to 0, 160,132,535 of them, gave the same 32 bits on both (amd64 through Rosetta).
  Information only. Nothing is promised across types of processor.
  The rounding moves a token's share by at most about 1.2e-7 of that share, more only for weights below 2^-126.
- **One loop, one goroutine.** A small temperature gives weights of 0 and never infinity, because the highest score has weight 1.
- **Pushed out or carried on:** a token is chosen once, at its position, from scores that rules 1 to 3 keep the same. A request that comes back reads the tokens it has and does
  not choose them again. The random number depends on nothing else.
- **`-break-rule-4`** gives `Random` the number of new tokens in this request instead. Without a hand-over such an engine always gives the same answer, only not the library's.

**The outside check, and what it cannot see.** `reference.py` writes **our own formula a second time**, so it finds a slip in the Go code and not a mistake in the formula. Independent of us are two things only: SHA-256 as published, from Python's `hashlib`, and the library's scores.
That the formula gives each token its right share is a test of its own: the known shares of a few scores, and chi squared. It does this at 0.8 for the 16 questions and for the 6 of
the tiny model. It writes `reference/sampled.json` and `reference/tiny/sampled.json`: seed, tokens, the random numbers, and how near each one came to the border of another token: `distance`, as a share of the total weight.
The library's scores are off by a little, so a number near a border could give another token on another processor. When the file is written, each question takes the lowest seed, from 1,
with which every token stays 0.00002 or more away. It was 0.00001: one token then had 0.00000022 to spare, and the same scores worked out without the library's cache moved it to 0.00001008. So `make reference`
takes the seed from the file and compares tokens and random numbers. It does not look for the lowest seed again, and a seed that is not the lowest is no longer noticed. No verdict needs the lowest one.

## The router

`router -listen ADDRESS -engines HOST:PORT,HOST:PORT [-patience 60s]`. The same `POST /answer`, the same lines, passed on byte for byte. So it does pass on
fingerprints and start marks, and whoever asks cannot tell it from an engine.

**It remembers,** for each answer and only until its end: the question with every token that it passed on, the length that is left, temperature, seed, and the conditions of the
engine that wrote the first token. Nothing on disk. If the router dies, its answers are lost.

```
engine = the next in the list, one further for each answer
again:
    ask engine for the rest: the tokens it remembers, and the length that is left
    for the rest of an answer, read its /state first:   other conditions there: not taken, and it is not asked
    not taken (no connection, 503, other conditions):   next engine after 0.1 s. Give up when nobody took it for PATIENCE
    taken: for each whole line: is its position the next one? pass it on, then remember it
    the length is reached:                              done
    connected, but no status for a minute:              close this connection, next engine.
    cut off, half a line, or a wrong line:              close this connection, next engine.
                                                        Give up after three in a row that broke off like this and gave no new token
```

**Why the state is read before a rest:** an engine calculates every question it takes to its end, so one under other conditions, asked again and again, is flooded with work nobody reads.
`/state` breaks off and stays silent like the question. The header is still looked at: the engine can be another one a moment later. Whoever plays an engine in a test has to answer `/state` for a rest.

| Question | Answer |
|---|---|
| Slow, or waiting in a long line? | It waits. There is no timer for silence |
| Dead, or only cut off? | It cannot know, and it need not. Under the same conditions every engine writes the same answer, so going on elsewhere costs work, never a token. It reads from one connection at a time and closes the old one first |
| **A whole machine is gone** | Nobody closes the connection. See keep-alive below |
| The engine takes the connection and never says that it took the question | Left after a minute (`ResponseHeaderTimeout`), and the next one is asked. Counts as one of the three |
| **The engine hangs after it took the question, its machine lives** | **Not covered.** The router waits until the reader leaves |
| Half a token | No new line at its end, so it is thrown away. The next engine writes it again |
| Sent by the engine, never arrived | The same. The engine's own count is never asked |
| The reader goes away | The connection to the engine is closed. The engine finishes the request |
| A second kill | The same loop. The model has three tries |
| A question that breaks every engine that reads it | It takes three engines with it, then the reader gets an error |
| No engine left | Before anything was sent: 502 with the reason. After that: the connection is cut, never ended in order, and the log says why |
| A wrong question | The engine's 400 is passed on, with the first 1,000 bytes of its text, read within the limit for the status. Not asked twice. For the rest of an answer it is "not taken": another engine under the same conditions may have more blocks |
| Other build, other model | The header differs, so this engine does not carry on. It may start new answers |

The status goes to the reader as soon as an engine has taken the question. The test of the kills needs that: it sends the next question only then, so it knows the order.
Every answer gets a connection of its own: Go can send a request a second time on a kept one.

**Why a minute cannot hit a healthy engine that waits or reads.** The status comes between two steps, when the question is in the line, and not when it is its turn. A long question is read in many steps: a request gets at most one block of 16 rows in each.
So the longest wait is one step, and that has at most 8 x 16 = 128 rows with `-together 8`. With the real model such a step took 12.1 s on one thread and 7.2 s on two, on a busy Mac (load 26 to 29). An engine that is five times slower than that would be left. That costs work and no token, but after three it costs the answer.

**Keep-alive.** The dialer has `net.KeepAliveConfig{Enable: true, Idle: 15s, Interval: 5s, Count: 3}` and a `Timeout` of 5 s for connecting. After 15 s without a byte the kernel asks the other kernel, and after three questions without an answer it ends the connection: 30 s. A living machine
answers by itself while its engine is silent, so a question that waits is never given up.

- **On every change:** a test opens a connection the way the router does and reads the four options back from the socket. It fails when keep-alive is off, and when the client does not use the dialer.
- **Tried once, with containers:** an engine that wrote one token and was then frozen was still waited for after 75 s. When its network was cut, the router left it after about 30 s. This is not a test on every change: it needs Docker.
- **Not covered:** a machine that is gone before it has confirmed the question itself. Then the kernel sends the question again, for its own time, which can be many minutes. And keep-alive asks **the next end of the connection**: with a proxy between router and engine, that is the proxy.

**Taken from others.** That a server which was given up must be told to stop before another carries on, and a list of what is *not* promised: [parity](https://github.com/JMBugarin/parity/blob/6b10916/docs/guarantees.md).
[undead](https://github.com/Pessimist228/undead) also covers a frozen server, and lets a reader come back with `from=N`. We do neither. [Mesh-LLM](https://github.com/Mesh-LLM/mesh-llm/pull/3395) took its timer for silent servers out again, and we have none either.

## The model of the hand-over

`specs/rescue.qnt`, about 130 lines, runs with the versions pinned in `specs/`. An answer has 3 tokens and the router has 3 tries. A token is written as the position it was made for, so the full answer is `1, 2, 3`.

| Variables | |
|---|---|
| `got`, `known` | what the reader received; what the router remembers |
| `tries`, `hears` | how often it asked; the try it reads from, 0 for none |
| `asked`, `wrote`, `way`, `alive` | for each try: tokens known when it began; tokens its engine wrote; those on the way; is the engine still at work? |

| Step | |
|---|---|
| `ask` | a new try, with what is known |
| `write(t)` | the engine of try `t` chooses one more. One that was given up does so too, with at most one token on the way |
| `kill(t, n, half)` | it dies. Of what is on the way the first `n` tokens arrive, and perhaps half of the next |
| `hear(t)` | the router passes one token on and remembers it |
| `leave` | the connection has ended and nothing whole is left. Or the engine is alive, and the connection broke or a line was wrong. What is on the way is thrown away |

**The promise,** `alwaysABeginning`: what the reader received is the beginning of `1, 2, 3`. The interesting case that must be reached: a complete answer from three tries, a token lost with a dead engine, and an old engine still at work.

| Planted | What it does |
|---|---|
| `counts_again` | the engine counts from the start of its own piece |
| `forgets_last` | the router asks before it remembers the last token it passed on |
| `trusts_engine` | it counts as passed on what the engine says it wrote |
| `hears_old` | it still takes tokens from an engine it has given up |
| `takes_half` | it takes a token that arrived half |

**The map.** `specs/rescue.map`, made like `blocks.map`: 15,418 states, 27,937 steps, about 1.2 MB. `check.sh` and `storymap` learn a second model. Each file is made and checked by itself.

**The replay,** `TestStories` in `internal/rescue`: the shortest way to each state, and then each step from there, through the **real router** over HTTP. The test plays the engine and the reader.

| Model | Test |
|---|---|
| `ask` | a request must arrive. Its tokens are the question and `got`, its length is the rest |
| `write` of the try that is heard | noted only. Its bytes go out with `hear` or `kill`, or the router would hear them too early |
| `write` of an old try | goes out at once |
| `hear` | the test's reader lets one line in, and compares it |
| `kill` | `n` whole lines, perhaps a part of one, then the connection is closed |
| `leave` | of a live engine, in turns: the connection ends after a piece of a line, or a whole line comes with a wrong position. Then the test **waits until the router has left**; without that an old engine's token can still come in time |
| the end | the reader has exactly `got` |

Three things to know: a unix socket, not TCP, or the machine runs out of ports; each story has a number of its own as the first token of the question, or a late request of the story before is taken for this one's; and
the test fails unless it has played 27,937 stories and the sha256 of the model is right.

## The kills

`cmd/kills` runs and writes `kills.Run`. It judges nothing. **One round is one kill:**

1. Four questions go to the router one after the other: two at temperature 0, two at 0.8. The engines take turns, so each has one of both.
2. When both answers of the one engine have reached the cut, that engine is killed. Rounds take turns with the engine. The cut is `1 + (37 * round) mod 40` with Pods.
3. All four answers are read to their end. The other engine gets the two half ones while it works on two of its own.
4. The victim's `/state` is asked right before the kill, with nothing in between (`Last`). The survivor's is read before the round and after it. Then a new engine takes the dead one's place, and the next round waits until it answers.

Before the first round each engine answers every question alone, one at a time, at 0 and at 0.8 with the seed of `sampled.json`: 32 answers, 12 with the tiny model. **Nothing else is asked of an engine but what is said here:** the judge holds its counts against that.

**A question that is asked twice refuses the run.** The router asks again when an engine gives no status within a minute, or when a connection breaks. The record is then kept, the judge ends with 2 and says which count grew, and `cmd/kills` and its script **never try a round again**.

**What the plan must do, or the judge refuses the run.** The new engine takes the dead one's place, so the two engines of a round are the survivor of the round before and the new one. The victim's two questions change from round to round so that every question is handed over at temperature 0 and at 0.8. With processes every number of lines from 1 to length-1 is a cut at both temperatures.

| | On every change: `make check-kills` | Rarely, by hand: `make kills` |
|---|---|---|
| Engines | processes on this machine, killed with signal 9 | Pods in kind |
| Model | tiny, 6 questions, 180 tokens | the real one, 16 questions, 64 tokens |
| Aim | a **gate** between router and engine lets N tokens of each answer through, and N mod 40 bytes of the next. Then the engine is killed | nothing in between |
| What is tested | the hand-over, at every place of **what the router passed on**. Not an engine in the middle of its work | that too: both answers are unfinished in the engine that dies |
| Kills | 179, N from 1 to 179 | 100 |
| Also | the two wrong versions, 20 kills each | the two wrong versions, 10 each |
| Takes | about a minute on this Mac: 43 s, and twice 5 s, on a load of about 100 | 36 minutes on this busy Mac: 25 for the 100 kills with the questions alone, 5 for each wrong version, the rest for the build and the cluster ([the official run](../evidence/kills/m1-pro.txt)) |

The gate is needed: the tiny engine writes over 11,000 tokens a second, and without it 5 and 26 answers, in two runs of 200 kills, had ended before the kill. It makes the network slow, **not the engine**: `Run` never waits for a reader, so
the engine goes on while the gate holds its tokens back. Right before 179 gated kills the victim had no unfinished answer 49 times, one 79 times, both 51 times. So this run says nothing about an engine that dies while it calculates. We say so and do not
slow the engine down for the test: then we would test another engine. The verdict prints these three numbers.

**How a Pod is killed.** Not with `kubectl delete --force --grace-period=0`: the program then gets signal 15 at once, and signal 9 two seconds later (probe). Instead: `crictl inspect` gives the process number on the node, before the round.
A shell in the node (`docker exec -i`) is kept open, and at the cut it gets the line `kill -9 NUMBER`. `restartPolicy` is `Never`, so the Pod stays, dead, with the kubelet's words about it: phase `Failed`, exit code 137, reason `Error`. Then the Pod is deleted and made again.
Two bare Pods and no Deployment: one that restarts by itself waits longer after each crash, and 50 crashes would take hours.

**The model file** is not in the image. Its real folder under `.cache` is mounted into the node, read only, and from there into the Pods. The image holds two programs and nothing else. An engine needs about 1.16 GB: the most memory it held (`VmHWM` in
`/proc/PID/status` on the node, read every 5 s) was 1,136,444 kB of 1,024 bytes, in kind with the real model on an M1 Pro (arm64 Linux, `-together 8 -blocks 64 -threads 2`).
The Pod asks for no memory and has no limit.
Each engine has a Service with a fixed address. The router and the three ports are reached through kind's port mappings on `127.0.0.1`. The node image is pinned by its sha256. The script takes the same lock as `engine.sh` and `together.sh`, and deletes the cluster and the image at the end, also after a failure or a signal.

**Where it runs.** `make check` on a Mac runs everything, the kills of processes too, and needs no model and no Docker for them. It is `make check-code`, `make check-plants` and then `make check-kills`. On GitHub these are jobs of `check.yml`. `code` and `plants` run side by side. `kills` comes with J8, gets 10 minutes, needs only Go, and waits for `code`. So never more than two jobs run here, and one each in `engine.yml` and `reference.yml`: four may run at once.

The rules of `main` ask for one name, `check`. That job always runs and is green only when each of the others is: a job that is passed over would count as green otherwise. J8 has to add `kills` to it.

**On GitHub, the Pods:** `kills.yml`, by hand only: one job with the 100 kills (`kills.sh pods right`, 120 minutes), then one with the wrong versions (`kills.sh pods wrong`, 60 minutes). Time there, [2026-12-25](https://github.com/abd-ulbasit/same-tokens/actions/runs/51793101643): 31 minutes for the first job, 15 for the second. kind and kubectl come with the runner ([its list](https://github.com/actions/runner-images/blob/main/images/ubuntu/Ubuntu2604-Readme.md)).

**Built otherwise than said above** (J9). The job with the 100 kills has 120 minutes, not 60: in a trial on a busy Mac (load 22 to 73) the runs of 4, 10 and 10 kills took 222, 413 and 331 s, each with the questions alone before it, and the whole call with cluster and image 1,026 s. Every run has a new router, and engine Pods that a failed run left are removed with it. So the logs of a run that is not as wanted are fetched right after that run, not only at the end; after a run that ended well its engines' Pods are gone, and only the router has a log. A part of a run (`right` or `wrong`) keeps its records in a folder of its own and does not say that everything passed. A whole run that passed goes to `.cache/kills/passed-pods`, apart from that of the processes, which `make check` replaces. The lock is one for each clone: two clones at once are kept apart by the name of the cluster only, which the second refuses.

## Rules of the judge

`verdict kills processes|pods [rule-1|rule-4] TOKENS SAMPLED RUN`. Without the third word the right version is asked for, with it that broken one. The package is `internal/handover`: it stands alone so that its mutation job ends in time.
Exit code 0: passed. 1: judged, and an answer is not that of alone. 2: refused. The script wants **exactly 0** for the right version and **exactly 1** for each wrong one.
**In a run that says it is broken, 1 means that it failed for its own reason, and for no other.** A lost answer or no difference at all gives 2 there. The words on the command line are what the script asked for, not what the file says.
**For the right version 1 and 2 both fail. A refusal comes first, and a refused run is kept and explained, never just repeated.** So a lost answer that the engine itself finished gives 2: its count and the lines disagree.

| Refused when | Why |
|---|---|
| `Where` in the file is not the word on the command line | kills of processes must not pass for kills of Pods, whose rules are stricter |
| there are fewer than 100 kills (10 for a run that says it is broken) | the PRD's number. A kill that does not count is never left out: it refuses the whole run |
| the answers are not 64 tokens with 16 questions of 64, or 180 with 6 questions of 24 | two sets of questions are known. Shorter answers are another run |
| an answer is not of a question of the reference, at 0 or at 0.8 with its seed, or a list of `Alone` does not hold each question once at each temperature, whole and without a `Problem` | there is nothing to compare anything else with |
| a line has no mark, or its fingerprint is not 16 small hex digits | two empty ones would count as equal, and a line without a mark could stand beside any other |
| an answer has all its lines and a `Problem` | the record says two things |
| `Wait` is negative, or is not 0 in an answer that was not handed over | it is printed as the pause of a hand-over |
| the lines of each list of `Alone` do not all have one start mark, the two lists have the same one, or they are not the two engines of the first kill | one engine asked twice agrees with itself |
| alone, the two engines differ in one token or fingerprint | the control. Then no difference means anything |
| alone, a token is not the library's (`tokens.json`, `sampled.json`) | two engines can be wrong together. As many tokens as the reference has: 64, and 24 for the tiny model. Also for the wrong versions, with one exception: with `rule 4` broken the answers at 0.8 are other ones from the start, so there the two engines are held against each other alone |
| a kill's end is not signal 9 (processes), or not `Failed`, 137, `Error`, no restart (Pods) | 143 or 2 is a polite end, `OOMKilled` is another cause |
| the victim did not write for exactly two answers, one at 0 and one at 0.8, or one of them was not written by both engines | "after the first token and before the last". Counted from the marks in the lines, not from what the plan was |
| **Pods:** the `waiting` of `Last` is not 2 | both answers were unfinished **in the engine**, by its own word. What the reader had received cannot say that. For processes `waiting` is printed and not judged |
| a line has the mark of an engine that is neither the victim nor the survivor of this kill | somebody else wrote |
| the marks of an answer are not first the victim's and then the survivor's, or the survivor's alone | a dead engine cannot carry on |
| a mark comes back after its kill, or two engines have the same mark | it was not dead |
| the survivor's `read` or `written` grew by another number than the marks say | then the marks, or the router, tell a story. `read` must be, for each answer it wrote for, all tokens before its first line |
| **`Conditions` is not one text for the whole run:** the two of every round and those of `Last`, `Before` and `After`. Or it is empty | compared within a round only, each round could be of another build or model |
| `broken` does not say the same as the command: in the round, in `Last`, in `Before` or in `After` | another version |
| **the two engines of a round are not the survivor of the round before and its `Next`;** those of the first are the two of `Alone` | without the chain a round could be copied, or taken from another run |
| an engine of a round has no mark | it cannot be told from another |
| **Pods:** a uid is there twice | one Pod dies once |
| `Last` is not the victim's, with processes too | the counts below are read from it |
| **the victim's counts did not grow as its two questions make them,** since they were last known: `questions` by exactly 2, `read` by the tokens of its two prompts | until now the victim's own word was never read. A push-out adds nothing: a request is taken once and a token is chosen once |
| **processes:** the victim's `written` did not grow by at least the lines with its mark and at most 2 x length | the gate holds lines back, so the engine has written what arrived, or more |
| **Pods:** the victim's `written` did not grow by at least 2 and at most 2 x (length - 1) | the engine writes on between `Last` and the signal, and a kill of a process took 54 ms in the middle and 136 at most ([probes](../evidence/milestone-4-probes.txt)), a Pod can take longer: more lines can arrive than it had counted. By its own word both answers had begun and neither was finished |
| **`questions`, `read` or `written` of `Before` are not those last known of the survivor:** after `Alone` for an engine that answered there, zero for a new one, `After` of the round before for a survivor | otherwise a survivor could be counted from zero, a new one could bring old counts, or an engine could do other work between rounds |
| **`Alone` was not asked one question at a time:** in the first round `Before` has fewer `steps` than `Alone` has tokens, or `Last` fewer than that and half of what the victim wrote since | alone a step chooses one token at most. Questions that share steps are not alone, and would be no measure |
| **a question was asked twice:** the victim's `questions` grew by more than 2, or the survivor's by another number than the answers with its mark | the counts would no longer say what each engine did. It happens when the router asks again: no status within a minute, or a connection that breaks |
| the survivor's own two answers are not one at 0 and one at 0.8 | the design's round: each engine has one of both |
| **broken: any answer is not complete** | a lost answer also gives another answer, so a switch that does nothing would pass as caught |
| **broken `rule 4`: no other token at 0.8, or anything at all other at 0,** token or fingerprint | the rule is about chance. No difference: the switch did nothing. One at 0: something else is broken |
| **broken `rule 4`: a fingerprint at 0.8 is other at or before the first other token,** or without one | at that place the scores are still those of alone: only the random number is another. So fingerprints differ later, if at all |
| **broken `rule 4`: an answer differs that was not handed over,** or its first other token is not the survivor's | the same |
| **broken `rule 1`: not one other fingerprint** | the switch did nothing |
| **broken `rule 1`: in some answer the first other token comes before the first other fingerprint** | other scores come first, and another token can only follow from them. After that token everything may differ |
| **right version: not every question was handed over at temperature 0 and at 0.8** | one good round copied a hundred times under new marks passed every other rule |
| **right version: the places of the hand-over, at each temperature, are not all of 1 to length-1 (processes), or fewer than 20 different ones (Pods)** | the same. A place is the number of lines before the survivor's first. With Pods it is where the kill happened to fall: cuts 1 to 40 give 40 |

**What the judge takes on trust,** because the record is all it sees: the kubelet's words about a Pod, the `waiting` in `Last`, that `Last` was read right before the kill, that the first victim was asked `Alone` one question at a time (its steps show it only in part: a small overlap can hide behind its two later questions), and what the survivor says is `waiting`. With Pods also how many lines of the victim were written after `Last`: only the router's lines with its mark tell. With Pods the record also cannot tell a signal 9 of ours from one that followed a polite end: the kubelet says `Failed 137 Error 0` whatever caused it. The program that kills has to do these right, and its own tests show it (J8, J9).

The smallest numbers of kills, of places and of different questions are arguments of the judging function, so that a small test with real engines can ask for less. The command never does.

| Judged | |
|---|---|
| each answer | 64 lines (180 for tiny), positions one after the other from the length of the question. Fewer is a lost answer, and a line too many or out of place is as wrong: 1 for the right version, 2 for a broken one |
| against alone | every token and every fingerprint equal |
| printed | for 0 and 0.8 each: answers, finished by another engine, other tokens, other fingerprints, where the first other token was (from the hand-over); the longest wait at a hand-over (`Wait`); push-outs in the survivors during the rounds; how many victims had 0, 1 and 2 unfinished answers |

## Planted mistakes

All but those marked * were tried in the probe, and what is named caught them.

| Mistake | What must fail | Task |
|---|---|---|
| **Positions counted again after the hand-over** (`-break-rule-4`) | the kills, at 0.8; the model (`counts_again`); by hand, a request cut in two at every place * | J8 |
| The fast path (`-break-rule-1`) | the kills, by the fingerprints | J8 |
| One token lost: the router remembers it and does not pass it on * | stories | J7 |
| One token doubled: passed on and not remembered; the length does not fall | stories | J7 |
| A token that was cut off is passed on; gives up after two | stories | J7 |
| The position of a line is not looked at | stories: a wrong line is one of the two ways to leave a living engine. And a test of its own with an engine that repeats, jumps and starts at 0 * | J7, 5 |
| Another seed: the router sends seed + 1, or none, to the second engine * | the kills, at 0.8 | J8 |
| The second engine under other conditions | the router leaves it out, the answers stop short: refused, exit code 2, because the conditions are not one. With the router's look at the header taken out: refused too * | J8 |
| **The switch does nothing, and one answer is cut off,** for each of the two switches * | refused. With the rule before this one it passed as caught | J5 |
| A kill of Pods with one answer already finished; processes given as Pods; a third mark; first the survivor, then the victim * | refused, one test each | J5 |
| No limit for the status; an engine without a status counts as "nobody there" (the second not tried) | a test with an engine that takes the connection and says nothing, beside a healthy one that waits longer than the limit before its first token | 5 |
| `Alone` asked of one engine twice; with rule 1 broken, another token before another fingerprint * | refused, one test each | J5 |
| Keep-alive is off; the client does not use the dialer | the test that reads the options back | 5 |
| One engine writes everything: the router sends all answers to the same one * | refused: the victim wrote nothing, or the survivor did not | J8 |
| The kill is polite: signal 15 * | refused | J8 |
| The position for `Random` is the step, or counts chosen tokens of all requests * | random line at temperatures above 0 | J6 |
| `random * total` compared with `>=`; the sum from the last token on; one weight left out; not rounded to 32 bits * | the known answers of `Choose`, some of them made for this | 2 |
| Seed and position the other way round, or highest byte first * | the known answers from Python | 2 |
| `Run` waits for a reader: a channel with room for one token * | a test with a reader that takes nothing | 6 |
| `Load` takes a file with another sha256 * | one byte changed at 100 places, and a file cut off | 1 |
| Each rule of the judge, one step beyond * | refused, one test each, and the mutation job | J5 |

**Keep them cheap.** Five plants of J8 change the router or the kill: another seed, other conditions, the header not looked at, one engine for all, signal 15. With the whole of `make check-kills` each would cost 40 s and more. They get **`TestFourKills`** in `cmd/kills` instead: real processes, 4 kills, judged by the same function,
which takes the smallest number of kills, of places and of questions as arguments. The command always gives it those of the rules. In the probe 4 kills took 1.6 s with the start of both engines. The two switches need no plant that runs kills: the wrong versions are part of the check itself. The rules of the judge are planted on a record
made in a test, without any process. `PLANTS_AT_ONCE`, on its way to main, lets several plants run at once. Plants that start engines then need free ports, so `cmd/kills` asks the system for them.

**Built otherwise than said above** (J8). *The router's look at the header* has no plant that runs kills: with two engines under the same conditions it changes nothing, so four kills cannot see that it is gone. Its own test has the plant
(`router-conditions-not-looked-at`). *The second engine under other conditions* is planted in the engine: every start says conditions of its own, and the judge refuses with `other conditions`. Tried by hand with the router's look at the header
also gone, and with its look at `/state` gone too: the same refusal. `TestFourKills` starts the router with `-patience 2s`, so that a run where no engine may take the rest ends in seconds. A right run never waits for that.
`scripts/kills.sh` runs the three versions one after the other: side by side saved 5 s of 54 s, on a load of about 30. A call that passes leaves its records in `.cache/kills/passed`, in place of the earlier ones. One that does not keeps them in a folder of its own.
`scripts/check-yml-test.sh` holds the sha256 of `check.yml`, comments and pinned commits left out, so that every other change of it is looked at. The jobs `code` and `kills` both run it, so that neither can be switched off unseen.

## How each check could pass while being wrong

| Check | How | What we do |
|---|---|---|
| 100 kills | killed before or after its answer; polite; the same engine; a story in the marks | refused, see the rules |
| `waiting` right before the kill | the engine finishes in the moment between the answer and the signal | with Pods the last cut is at 40 of 64 tokens, so about 24 are missing. **It is the engine's own word: nothing checks it** |
| kills of processes | the engine had finished and only its tokens were on the way | we say what they test, and print the numbers. The Pods test the rest |
| a wrong version is caught | for another reason: a lost answer, a switch that does nothing | refused |
| the library's tokens at 0.8 | `reference.py` repeats our own formula | it finds slips, **not a wrong formula**. Independent are SHA-256 and the library's scores |
| the keep-alive test | the kernel has the settings and does not do what they say | tried once with two containers and a cut network. **On every change: nothing** |
| the comparison | all are wrong in the same way | the library's tokens, alone, at both temperatures. **Fingerprints have no judge from outside** |
| temperature 0 | it cannot see rule 4 at all | 0.8 beside it in every kill, and a version that must fail |
| the stories | the test plays the engine as the model thinks it is | real engines in the kills. **An engine that sends something else than the model knows: only the router's look at the position** |
| the model | 3 tokens, 3 tries, one answer at a time | the kills have 4 at once. **More: nothing** |
| the gate | it is not a real network | the run with Pods has none |
| Pods | one machine, one node: the system closes the connections of a dead program. **A machine that loses its power closes nothing.** | keep-alive, see above. **An engine that hangs after it took the question: nothing** |
| the size of the engine | lines moved to a package that is not counted | `go list` says what is in the program, not a list of names. **Lines pressed together: only the reviewer** |

## Tasks

One branch and one pull request each. **J** is the judge, never mixed with the code. Tasks of one wave touch different files. Aim: under 300 changed lines without tests, except where lines only go.
**First everything of milestone 3 is merged,** also the random rounds of the line, `make together` with its own `together.yml`, and the faster mutation tool. All line numbers here are from before that: J2 counts again, and if wave 1 does not end at 2,587 or less, stop and say so.
**No task of wave 1 adds a line to the engine.** J2, J2b, 1 and 1b come one after the other. J3 and J4 do not touch it.

| Wave | Task | Files | Needs | Proof |
|---|---|---|---|---|
| 0 | **J0** PRD | `docs/PRD.md`: the row of milestone 5, see [below](#sametokens-with-our-engine), and the new projects | | Reading |
| 0 | **J1** Notebook | this design, `docs/NOTEBOOK.md`, `docs/evidence/` | | Reading |
| 1 | **J2** Size | `scripts/check-size.sh` and its test, `Makefile` | | Fails with 1 line too many, and when `go list` fails |
| 1 | **J2b** Cut-off run files | `scripts/engine-speed.sh` and its test | | An empty and a half run file stop `make engine-speed` before anything runs. The look for `.tmp-` files stays |
| 1 | **1** One model file, cut 1 | `internal/weights` goes; `internal/engine/load.go`, `sizes.go`; their tests and plants; `scripts/check-joined.sh` | J2 | 1,024 tokens and fingerprints as before (`make engine`). Tests that break a model on purpose give `Sizes` the sum of their own file |
| 1 | **1b** Cuts 2 to 5 | `cmd/engine`, `internal/report/file.go`, `schedule.Fits` | 1, J2b | About 2,543 lines, at most 2,587. The fingerprints of `make engine` and `make together` as before. Two engines with one `-out`: one of them is refused. |
| 1 | **J3** Sampled reference | `reference/*.py`, the two `sampled.json` | | `make reference` works them out again. One changed token is named |
| 1 | **J4** Second model | `specs/rescue.qnt`, `rescue.map`, `check.sh`, `README.md`, `internal/tools/storymap` | | The seven checks. `blocks.map` does not change by a byte |
| 2 | **2** Choosing | `internal/answer` | 1b | Known answers from Python; chi squared with a fixed seed |
| 2 | **3** Wire | `internal/wire`, `internal/listen` | 1b | Fuzz tests: what is taken is written back the same |
| 3 | **4** Line | `internal/schedule`, not its random test | 1b, 2 | By hand: one request cut in two at every place |
| 3 | **5** Router | `internal/rescue`, `cmd/router` | 3 | Each row of the table above, with an engine played by the test |
| 3 | **J5** Record and judge | `internal/kills`, `internal/handover`, the reference in `internal/verdict`, `cmd/verdict`, `scripts/mutants.sh`, the job in `check.yml` | 3, J3 | The tables of rules |
| 4 | **J6** Random line | `internal/schedule/random_test.go`, a test against `tiny/sampled.json` | 4, J3 | Its plants |
| 4 | **J7** Stories | `internal/rescue/stories_test.go` | J4, 5 | Its plants |
| 4 | **6** Serve | `internal/serve` | 3, 4 | Many readers at once with the race detector; each kind of bad input; a reader that leaves, and all others get their answers of alone. With the race detector only short answers: it makes the engine far slower |
| 5 | **7** Command | `cmd/engine`: `-serve`; paths in `engine.yml` | 1b, 6 | A real process answers. `make engine` and `make together` as before |
| 6 | **8** Kills, processes | `cmd/kills`: rounds, gate, processes | 5, 7, J5 | 179 kills with the tiny model |
| 7 | **J8** On every change | `scripts/kills.sh` and its test, `make check-kills`, `make check-code`, the job `kills` in `check.yml` and in what `check` asks for, `TestFourKills`, plants | 8 | Each wrong version ends with exactly 1, each false run with 2 |
| 7 | **9** Pods | `cmd/kills/pods.go`, `deploy/` (cluster, engine, router, Dockerfile) | 8 | Two kills in kind |
| 8 | **J9** Real check | `scripts/kills.sh pods`, `make kills`, `kills.yml` | J8, 9 | With signal 15 instead of 9 it is refused |
| 9 | **10** Real runs | `docs/evidence/kills/` | J9 | Here, and once on GitHub. Both published |
| 10 | **11** README, fresh clone | `README.md`, `docs/milestones/4.md` | 10 | An agent that knows only the README repeats "Done when" |

Notes for single tasks:

- **1 comes first** because the others need its room. It takes out checks of milestone 2 with their plants, so its description lists each one and says why the sha256 covers it. The reviewer goes through that list. The rest of `Load` stays: a tensor that is missing or of another shape is then a mistake in `Sizes`.
- **1b** keeps every test of a damaged run file. Only the words of some errors change: they no longer name the line. It names each test and plant that goes with cut 5.
- **J3, J4 and J5** are three pull requests. Nothing in them reads the code they judge, except types from `wire`.
- **J6.** Each request gets a temperature (0 in one of three, 0.8 in one of two, else a very small to a very large one) and a seed (0 for one in eight). "Alone" is `engine.Step` and `answer.Choose`, not the line.
  One in eight takes up an earlier answer and is also held against what the line gave that one. A run fails unless it saw a push-out in an answer at a temperature above 0,
  two seeds that chose differently with shared blocks, an answer carried on, and seed 0 above temperature 0. How likely an honest run misses one was counted over 10,000
  rounds drawn from the seed 12345: each round was played and it was noted what it lacked. The three rarest were lacking in 0.892, 0.845 and 0.786 of the rounds. Taking
  rounds as independent and adding up all the conditions: about 1 run in 277 misses something after 50 rounds, about 1 in 8 billion after 200. `Line.Pushed` is held
  against the outside after every step, also for a request that had no block, got one and pushed itself out in the same step (7 times in those 10,000 rounds).
- **5.** The stories need one thing from the router: one log line each time it leaves an engine.
- **8.** Two kinds of engine, processes and Pods: start, kill, state. An interface with two users.
- **10.** `make kills` compares only runs of one machine. That Pods and processes give the same fingerprints is a result to publish, not a rule.

## `sametokens` with our engine

[3.md](3.md) promised this for milestone 4. **It moves to milestone 5.** It is not a small adapter:

| Needed | Why |
|---|---|
| A client for `/answer` and `/state` beside `internal/llama`, behind one interface | `situations` calls `llama.Client` directly |
| Settings from `/state`: largest step, one shared memory | today from llama.cpp's log |
| Fingerprints in `record`, a second count in `judge` and a column in `table` | "0 answers changed" hides the fast path. A run with fingerprints counts an answer as changed when a fingerprint differs |
| **Another rule for the cache** | the judge refuses every run that took tokens from a cache. Our engine shares blocks, and that is the promise to test. A rule becomes wider, for one kind of server, so it needs an argument and a review of its own |
| "Calls" are steps, "lost" are rows calculated again | the counts for *together* and *pushed out* must mean the same |

Milestone 5 needs the same interface anyway, for "one more server". Until then the fast path is caught over HTTP by the kills, not by the tool. The PRD says "The tool must catch it", so J0 writes it where it cannot get lost. Proposed for "Done when" of milestone 5, which gets stricter:
*"`sametokens` puts our engine through all five situations and compares fingerprints: 0 differ, and on the fast path it must report a difference. Every number links to a run."*

## Probes

**Owner: write your prediction for milestone 4 into the [notebook](../NOTEBOOK.md) before you read on.**

2026-12-25, M1 Pro, load 8 to 26, and 11 to 190 after the review, throwaway code. [Raw output](../evidence/milestone-4-probes.txt).

| Run | Kills | Answers finished by the other engine | Other tokens | Other fingerprints |
|---|---|---|---|---|
| Pods in kind, real model | 12 | 24 | 0 | 0 |
| Processes, real model | 12 | 24 | 0 | 0 |
| Processes, tiny model, with the gate | 179 | 358 | 0 | 0 |
| Processes, tiny model, positions counted again | 100 | | temperature 0: none. **0.8: 97 of 100**, the other 3 had ended before the kill | the same answers |
| Processes, tiny model, fast path | 30 | | **none** | **56 of 60 answers** |

- **Temperature 0 cannot see rule 4, and tokens cannot see rule 1.** So every kill has both temperatures, and every token a fingerprint.
- **The library agrees at 0.8:** 1,024 of 1,024 tokens, with the formula written a second time in Python.
- **The stories:** all 27,937 through the router in 8 seconds. All six mistakes planted in the router as it is now were caught, the one with the position only since a wrong line is part of the stories.
- **A kill costs the reader a pause:** 1.6 s (middle) and 3.1 s at most with Pods, because the other engine reads the question and the first half again.
- **The Mac and Linux on the same chip** gave the same 2,048 fingerprints.

**After the review,** with the router without a timer, keep-alive, and engines that finish what they began:

- **120 questions at once,** 200 tokens each, tiny model, three times: all complete, and the router never changed the engine. The longest wait for a first token was over 3 s. With a timer of 1 s, 0.4 s and 0.2 s only 103, 47 and 34 were complete.
- **179 kills behind the gate:** 0 other tokens, 0 other fingerprints in 716 answers. 43 s.
- **The wrong versions,** 20 kills each. Of the two answers that the plan gave each victim: positions counted again, other tokens in 18 of 20 at 0.8 and in none at 0. Fast path, other fingerprints in 38 of 40. About 5 s each.
- **Pods again,** 6 kills: all 24 answers as alone, both answers unfinished in the victim 6 of 6 times. The same with processes and the real model. With the tiny one behind the gate, 51 of 179.
- **Readers who leave:** the others get their answers of alone. Of 100 abandoned questions at once, 36 were refused and 64 finished.
- **The stories** pass again: 27,937, of which 2,247 end with leaving a living engine.
