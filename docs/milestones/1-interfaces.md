# Milestone 1, for the builders

Goes with [1.md](1.md). The types below compile. Changing one after its task is merged needs a pull request that says who
else uses it.

## Shared types

One job each: `server` starts and kills. `llama` speaks the API. `situations` runs and records, and never judges. `judge`
has no files, clock or network. `table` prints. `gate` reads a folder of results.

```go
// package record: the results file, as JSON with one answer per line
// Names of the situations, in the order of the table.
const (
	Alone      = "alone"
	AloneAgain = "alone, again"
	Together   = "together" // two runs, in order
	LowMemory  = "too little memory"
	Finished   = "finished by a new request" // one run per cut
	Killed     = "killed"                    // Kills, not Runs
)

type File struct{ Name, SHA256 string } // base name only, never a folder

// Head is what both kinds of results file start with.
type Head struct {
	Format            int // 1
	System, Processor string
	Command           []string // folders removed, {port} {memory} {limit} kept
	Files             []File   // files named in the command, the program, every library beside it
	QuestionsSHA256   string
	Questions         int      // how many
	Length            int      // tokens per answer
	Servers           []Server // one per start, in order
}

type Server struct {
	Start        string // the server's own start mark
	Memory       int    // what the tool filled in for {memory}
	Limit        int    // what the tool filled in for {limit}
	Build, Info  string // log lines "build ..." and "system_info ..."
	Backend      string // CPU library the log says was loaded, "" when it names none
	LargestStep  int    // n_ubatch, from the log
	SharedMemory bool   // kv_unified, from the log
	Streams      int    // from the log, 1 with -kvu
}

type Counters struct {
	Start                                              string
	Calls, Read, Cached, Written, Pushed, Lost, Drafts int64
}

type Answer struct {
	Question int   // from 1
	Sent     []int // every token sent: the question, and the first part when there is one
	Tokens   []int // only the new ones: Length, or Length - Cut after a first part
	Cached   int   // the server's cached count for this answer
}

type Run struct {
	Situation     string
	Cut           int     // only for Finished
	Load          float64 // 1-minute load average, read just before the first question
	Seconds       float64 // from the first question sent to the last answer received
	Before, After Counters
	Answers       []Answer
	Problem       string // why it stopped early, "" when it did not
}

type Kill struct {
	Question, Cut int
	Start         string // of the server that was killed
	Received      []int  // everything that arrived
	Counts        []int  // the server's own count in each event
	Cached        int
	Final         bool // a final event arrived
	Signal        int  // how the process ended
	PortClosed    bool
	Before, After Counters // of the second server, around Rest
	Rest          Answer   // Sent = question + Received[:Cut]
	Problem       string
}

type Record struct {
	Head
	Cuts  []int
	Runs  []Run
	Kills []Kill
}

type Speed struct {
	Head
	Rounds []Round // 8, in order: normal 1 1 normal normal 1 1 normal
}

type Round struct {
	Limit int // Plan.Limit or 1
	Run   Run
}

func Write(w io.Writer, r Record) error
func Read(rd io.Reader) (Record, error)
func WriteSpeed(w io.Writer, s Speed) error
func ReadSpeed(rd io.Reader) (Speed, error)
// Clean makes a log or error text fit for a file: paths become "(path)", the host name "(host)".
func Clean(text string) string
```

```go
// package server
type Process struct{ Port int }
type End struct {
	Signal     int
	PortClosed bool
}

func Start(ctx context.Context, command []string, memory, limit int, log string) (*Process, error)
func (p *Process) Done() <-chan struct{}
func (p *Process) Kill() (End, error)
func Files(command []string) ([]record.File, error)

// package llama
type Client struct{ Port int }
type Event struct {
	Tokens        []int
	Count, Cached int
	Final         bool
}

func (c Client) Ready(ctx context.Context) bool
func (c Client) Ask(ctx context.Context, send []int, length int) (tokens []int, cached int, err error)
func (c Client) Stream(ctx context.Context, send []int, length int, each func(Event)) error
func (c Client) Counters(ctx context.Context) (record.Counters, error)
func ReadLog(log io.Reader) (s record.Server, complete bool, err error) // complete: the line "model loaded" is there

// package situations
type Plan struct {
	Command                 []string
	Questions               [][]int
	Length, AtOnce          int // 128, 8
	Cuts                    []int
	Memory, LowMemory       int
	Limit                   int // the normal limit; Speed compares it with 1
	StartLimit, AnswerLimit time.Duration
	Logs                    string // folder for the servers' logs, never committed
}

func Run(ctx context.Context, p Plan) (record.Record, error)
func Speed(ctx context.Context, p Plan) (record.Speed, error)

// package judge
// Code is the fixed name of a reason. Tests and the gate use it, never the words.
type Code string

const (
	Counts         Code = ""
	ControlChanged Code = "control-changed" // "alone, again" differs: every row gets this
	Missing        Code = "missing"         // no such run, or a question missing, doubled or not as sent when alone
	Stopped        Code = "stopped"         // Problem is set: a time limit, a crash, a missing counter
	WrongLength    Code = "wrong-length"
	OtherTraffic   Code = "other-traffic" // read or written differs from ours, or is 0
	Cached         Code = "cached"
	Drafts         Code = "drafts"
	Restarted      Code = "restarted"   // two start marks in one run, or a counter fell
	NoSettings     Code = "no-settings" // largest step, shared memory or streams not in the log, or not shared
	NotAlone       Code = "not-alone"
	NotTogether    Code = "not-together"
	PushedOut      Code = "pushed-out" // where nobody should be
	NotPushedOut   Code = "not-pushed-out"
	PushedTooEarly Code = "pushed-too-early"
	NotKilled      Code = "not-killed" // it ended by itself
	KilledTooLate  Code = "killed-too-late"
	StillAnswers   Code = "still-answers"
	SameStart      Code = "same-start"
	LostToken      Code = "lost-token"
	Rounds         Code = "rounds" // missing, or in the wrong order
	TooNoisy       Code = "too-noisy"
)

type Row struct {
	Name           string // a situation, or "sent together, calculated apart"
	Cut            int    // 0 when there is none
	Run            int    // 1 or 2 for the two together runs, else 0
	Asked, Changed int
	First, Last    int     // earliest and latest position of a first difference, from 1; 0 when none
	PerStep        float64 // requests per step, at least; 0 where it decides nothing
	PerCall        float64 // tokens written per call; 0 where it decides nothing
	Pushed         int64
	Code           Code
	Refused        string // the reason in words, "" when the row counts
}

type Price struct {
	Normal, One      float64 // tokens per second, middle of four rounds
	Ratio, Low, High float64 // Normal / One: middle, lowest and highest of four pairs
	Code             Code
	Refused          string
}

func Table(r record.Record) []Row
func Speed(s record.Speed) Price

// package table
func Print(w io.Writer, h record.Head, rows []judge.Row, price *judge.Price) error

// package fake
type Options struct {
	Lie                  string
	Slots, Memory, Limit int
	State                string // folder that outlives the process
	Log                  io.Writer
}

func New(o Options) (http.Handler, error)
func Lies() []string
func Answering(state string) (bool, error) // an answer is in progress, or was when the server ended

// package gate
func Evidence(dir string) error
func Milestone1(dir string) error
func Tables(dir string) error
func Differs(a, b record.Head) string // what two files of one format do not share, "" when nothing
```

What the names leave open:

- `server.Start` picks a port that the system does not hand out by itself, claims it against other users of the package until `Kill`, never uses one where somebody answers, puts the program in its own process group and fills in `{port}`, `{memory}` and `{limit}`. `Kill` sends signal 9 to the whole group, waits, then tries the port. When the tool stops for any reason, Ctrl-C included, no server is left. (In a probe an interrupted script left one running.)
- `server.Files` skips links and hashes the files themselves.
- `Client.Counters` returns an error that names a missing counter. `situations` writes errors into `Problem` and goes on where it can.
- `llama.ReadLog` fills only what the log knows: build, info, backend, largest step, shared memory, streams. `situations` fills `Start`, `Memory` and `Limit`.
- llama.cpp b13647 says it is ready just before it logs `model loaded`, and one thread writes its log in order. `situations` reads the log until that line is there, within the limit for starting. Without it the settings are not trusted.
- The length of a question is that of `Alone.Sent`. `Finished` sends it plus the first `Cut` tokens of the "alone" answer. `Tokens` never repeats what was sent.
- The first "alone" gets a row only when it is refused. Then every other row gets the same code, because there is nothing to compare with. Every other expected run always gets a row, also when it is missing.
- `Speed` runs the rounds normal, 1, 1, normal, normal, 1, 1, normal. Pairs are rounds 1 and 2, 3 and 4, 5 and 6, 7 and 8. The middle of four numbers is the mean of the two middle ones. Each round is a run of `together` at cut 0 on a new server with the same memory. Round 1 is the measure for what was sent. Whether an answer changed between rounds is left to the tables.
- `table.Print` gets a price only for a table with limit 1. Its callers join the two: `sametokens show -speed SPEED-FILE FILE`, and `gate`, which takes the speed file with the same beginning. Both fail if the files name another build, model or questions.

`Head.System` is Go's `GOOS`, a space and `GOARCH`: the gate wants `darwin arm64` in `results/mac` and `linux amd64` in `results/runner`.

Files in `results/`: `mac/` and `runner/` each hold, for `q8_0` and `f16`, `-normal.json`, `-one.json`, `-speed.json`, and the tables
`-normal.txt` and `-one.txt`. `larger/` holds `q8_0-normal.json` and `q8_0-normal.txt`.
- A second real server later means a second package beside `llama`. No interface until then. Our own engine only has to offer the part below.

## The part of llama.cpp's API we use

| | |
|---|---|
| `GET /health` | 200 when ready |
| `POST /completion`, sent | `prompt` (numbers), `n_predict`, `temperature` 0, `ignore_eos` true, `return_tokens` true, `cache_prompt` false, `stream`, `timings_per_token` true |
| answer, and each event `data: {...}` | `tokens`, `tokens_predicted` (the count), `timings.cache_n`, `stop` (true in the final event, which has no tokens) |
| `GET /metrics` | Header `Process-Start-Time-Unix` is the start mark. `llamacpp:` + `n_decode_total` (calls that succeeded; with a full memory one turn of the scheduler can make several), `prompt_tokens_total` (read), `prompt_tokens_cached_total`, `tokens_predicted_total` (written, added when an answer ends), `kv_preemptions_total` (pushed), `kv_preempted_tokens_total` (lost), `spec_decode_num_drafts_total` |
| log with `-lv 4` | `build ...`, `system_info: ...`, `loaded CPU backend from ...` (Linux only, and only when `-lv 4` stands before `-ngl`), `llama_context: n_ubatch = 1`, `kv_unified = true`, `llama_kv_cache: ... 8/1 seqs` (the second number is the streams), then `model loaded` |

Not used: `n_busy_slots_per_decode`. It is an average since the start and counts paused requests.

## Rules with a number in them

| Rule | Limit |
|---|---|
| every run and every cut | each question exactly once; `Sent` is the question as sent when alone, plus the first part when there is one; read and written equal ours and are not 0; no `Problem` |
| tokens per answer | 128; after a first part, cut + new = 128 |
| requests per step, at least | written / (calls + (read + written + lost) / largest step). Needs shared memory and 1 stream, else refused |
| together | 2 or more requests per step |
| together, with either largest step | calls >= tokens per answer: a request writes at most one token per call. This also keeps requests per step at or below the number of questions |
| the same with largest step 1 | written / calls is 2 or more: "sent together, calculated apart". Else refused |
| alone, finished, second half of a kill | calls >= written |
| too little memory | pushed > 0 and lost / pushed > tokens in the longest question. Every other row: pushed = 0 |
| kill | cut <= received < 128, `Counts[i]` = tokens received up to event i, no final event, signal 9, port closed, another start mark afterwards |
| kill and its control | `Rest.Sent` = question + first cut tokens received. If those differ from "alone", the answer counts as changed at that position |
| speed | 8 rounds in order, each after a warm-up (8 or more tokens written before it, else `missing`), each with a time from 1 nanosecond to 1e6 seconds (else `missing`) and 2 or more tokens written per call, and the normal ones with 2 or more requests per step; highest ratio / lowest <= 1.5 |

A token lost in a stream is lost every time, because the answer is the same every time. The refusal names the question. That
question is then replaced in a pull request of its own (**J**), and all tables are made again.

## The lies

`fakeserver -lie NAME -state FOLDER`. The fake has a small real scheduler, so its honest counters are true. The folder
outlives the process. It holds the number of starts, and a mark while an answer is in progress, so the next process knows
that the last one was killed in the middle. Tests use 6 short questions and short time limits, and check the code, not the
words.

| Lie | Must give |
|---|---|
| none | 0 in every row, no refusal |
| `late-log` (not a lie: ready before the log says its settings, as llama.cpp can be) | as none: every row counts |
| `wrong-first`, `wrong-middle`, `wrong-last` (when together) | 1 changed, at exactly that position |
| `wrong-second-time` (when the same question is together a second time, on one server) | the second together run: 1 changed, at exactly that position; every other row 0 |
| `wrong-again` (second start, nothing was in progress) | all rows refused: `control-changed` |
| `beside-alone` (fewer calls than tokens written) | alone refused, and with it all rows: `not-alone` |
| `same-text` (other token), `other-text` (same token) | 1 changed; 0 |
| `never-combines`, `claims-busy`, each with largest step 512 **and** 1 | together refused: `not-together`. Speed refused too |
| `splits-after-count` (log shows largest step 1) | "sent together, calculated apart", never "together" |
| `no-shared-memory`, `no-settings` (in the log) | together refused |
| `never-pushes`, `pushes-nothing`, `pushes-before-answer` | low memory refused |
| `wrong-after-push` | low memory 1, other rows 0 |
| `pushes-when-together` | together refused |
| `forgets-position` | finished and killed: all changed, at cut + 1 |
| `wrong-after-restart` (an answer was in progress) | killed changed, finished 0 |
| `same-start-mark` (after a kill in the middle of an answer) | killed refused: `same-start` |
| `wrong-in-stream` (one wrong token in a streamed first half, before the first cut) | killed changed at that position, finished 0 |
| `beside-continued` (fewer calls than tokens written, only for continued answers) | finished and killed refused: `not-alone`; the other rows count |
| `restarts-midway` (the start mark changes among answers asked together, counters go on) | the first together run and the low-memory row refused: `restarted`. The second together run begins with the new mark, which is not in the list of servers, so it is refused as `no-settings` |
| `short`, `long` | refused: 1 token too few or too many |
| `uses-cache`, `drafts`, `no-counter`, `resets-counters`, `other-traffic` | refused, each with its own reason |
| `traffic-in-first-half` | **not caught.** Killed counts as usual, and the note under the table is there |
| `loses-stream-token`, `all-at-once`, `dies-early`, `survives` | killed refused, each with its own reason |
| `hangs-at-start`, `hangs-in-answer` | refused, with the time limit in the text |
| `half-speed` (with limit 1) | speed about 2 |
| `uneven-speed` (one round three times slower) | speed refused: `too-noisy` |

## Tasks

One branch and one pull request each, under 300 changed lines without data; split it if it grows. **J** is the judge.
Tasks in one wave touch different files. Each may use everything merged in earlier waves and the types above, nothing else.

| Wave | Task | Files | Proof |
|---|---|---|---|
| 1 | **1 J** Go checks | `go.mod`, `Makefile`, `scripts/check-go.sh`, `scripts/mutants.sh`, `.github/workflows/check.yml` | A sample module with bad format, a race, an untested package and a surviving mutant: each fails |
| 1 | **2** Model files | `scripts/get-llama.sh` (all sha256), `reference/pyproject.toml`, `reference/uv.lock`, `.github/workflows/models.yml` | One wrong byte is refused. The workflow says whether Linux makes the same bytes |
| 1 | **3 J** Questions | `questions/48.json`, `reference/reference.py` | `make check` fails on one changed number |
| 2 | **4** Results file | `internal/record` | Write, then read, gives the same. Fuzz test |
| 2 | **5 J** Fake server | `internal/fake`, `cmd/fakeserver` | Honest counters add up. Each lie does what its name says |
| 3 | **6** Start and kill | `internal/server` | A server inside a shell script dies too. Busy port refused. Nothing left after Ctrl-C |
| 3 | **7** Speak to llama.cpp | `internal/llama` | Replies and a log saved from the real server. Fuzz tests |
| 3 | **8 J** Rows | `internal/judge/table.go` | Every limit above, just inside and just outside. Mutants |
| 4 | **9** Situations without a kill | `internal/situations/run.go` | The honest fake gives the expected record |
| 4 | **10 J** Price | `internal/judge/speed.go` | Noisy, missing and too few rounds are refused. Mutants |
| 4 | **11** Print | `internal/table` | Saved rows give saved text |
| 5 | **12** Kills | `internal/situations/kill.go`, and in `run.go` the one call to it, after the finished runs | Honest fake, many random cuts, printed seed |
| 5 | **13** Speed | `internal/situations/speed.go` | Order and warm-up, seen from the fake's side |
| 5 | **14 J** Gate | `internal/gate`, `cmd/gate` | Each of these fails: a flag dropped, a zero changed, speed missing or refused, **one library changed**, a table edited by hand, no results at all |
| 6 | **15** Command line | `cmd/sametokens` | Exit codes 0, 1, 2 |
| 7 | **16 J** All lies | `cmd/sametokens/lies_test.go` | The table above |
| 7 | **17** Real runs | `scripts/llama-tables.sh`, `Makefile`, `.github/workflows/runner-table.yml` | Runs on a branch |
| 8 | **18** Mac, **19** runner, **20** larger model | `results/mac`, `results/runner`, `results/larger` | The gate |
| 9 | **21** README and fresh clone | `README.md`, `Makefile`, `docs/milestones/1.md` | An agent that knows only the README repeats "Done when" |

Notes for single tasks:

- **1.** Coverage: `go test -race` with a script that fails under 85% for any package except `main`. Mutants: our own `internal/tools/mutate`, on `internal/judge` only, run by `make mutants`; a survivor needs a reason in `internal/judge/mutants.txt`. We tried [Gremlins](https://github.com/go-gremlins/gremlins) v0.10.1: it found the planted `>=` survivor but changes no constant, so a limit of 2 loosened to 1 would go unnoticed.
- **2.** The converter needs `sentencepiece` 0.2.3: give it its own group, pinned by `uv.lock`. The model file holds a name, taken from the input folder unless told otherwise, so its sha256 depends on that folder. Pass `--model-name SmolLM2-135M`, then record the new sha256. If Linux makes other bytes, publish the Mac's files as a release and download those everywhere. `--model-name` does not set everything: `general.finetune` still takes the name of the input folder, which is the model's commit. Linux made the same bytes as the Mac ([run](https://github.com/abd-ulbasit/same-tokens/actions/runs/51345409034)).
- **3.** Copy the texts under "The questions" below, do not invent any.
- **9.** Call `record.Clean` on a text before storing it in `Problem`. Write the head once right after the first server starts (to `io.Discard` will do), so that a refusal shows up before the long run and not after it.
- **12.** After a kill `Stream` almost always ends in an error, with every event up to then. That is the normal case, so it does not go into `Problem`. An error of nil does not show that the server lived: `Final`, the signal and the port tell. Kills go in rising order of the questions within a cut, in rising order of cuts: the judge reads "killed earlier" that way. A stream that ended before `Kill` was called is a problem to write down, because with a wrapper script the signal then says nothing about the server.
- **13.** `uneven-speed` slows the third start in a state folder, so each speed run needs a fresh folder.
- **14.** `gate evidence DIR` is for every machine: all files there, all from one build and one set of questions, no row and no speed result refused. `gate milestone-1 DIR` is for the Mac only and adds the PRD's numbers. `gate tables DIR` makes every table again and compares; it fails on an empty folder. The judge takes the length of an answer and the cuts from the file, so `gate` checks that they are 128 and 32, 64 and 96 (64 alone for the larger model), and that both "together" runs are there.
- **16.** Some lies break more than one rule, and the code that is expected is the one named in the table: `short` and `long` also change the written count, and `never-combines` and `claims-busy` also refuse the low-memory row, because nobody is pushed out. The `wrong-...` lies about "together" and `same-text` change one answer in the low-memory row too, since it is asked together as well.
- **17.** One table at a time everywhere: the server uses 4 threads and the runner has 4 cores. One job per format; normal, one token and speed in the same job, because two runners can have different processors. Files are uploaded even when a row is refused.
- **18.** Adds `make gate` to `make check`, not only `gate tables results`: the tables alone do not show that a table and its file are both gone. The results of wave 8 come in one pull request, because the gate wants all three folders.
- **20.** SmolLM2-1.7B at commit `effd688a12921b4cc83e3312b6feb579f70f9c71`, Q8_0, normal setting, cut 64 only. 3.4 GB; safetensors sha256 `1193528982f4ac0c0b707ce36fd7dc03a0ef6f3e1a432deb886dce2e90c300c0`. The script makes `large.gguf` from it, sha256 `b19cac80a78022eb7a563c4b2a1ad4ada57f7f49fae94109b8759d649e63e742`, and the gate accepts no other file.

## The questions

Written for this repository; eight of the first nine openings are also questions of the reference. Until 2026-12-24 number 4 was
`SELECT name FROM users WHERE` and number 14 `for i in range(10):`, see below. Every opening is used with every
ending, all openings with the first ending first. An ending starts with one space.

```
 1  Hello
 2  def fibonacci(n):
 3  The capital of France is
 4  The train to the coast leaves at
 5  Water boils at a temperature of
 6  The difference between TCP and UDP is
 7  Once upon a time there was a small village where
 8  Kubernetes is a system that runs containers. When a Pod dies,
 9  The recipe calls for two cups of flour, one egg and a pinch of salt. First,
10  To keep tomatoes alive in a dry summer,
11  The bus was late again because
12  A bicycle stays upright when
13  He unpacked the old radio and found
14  To sharpen a kitchen knife, hold it
15  The library closes at nine, and late books
16  On a clear night in winter, the stars
```

1. No ending.
2. `There is a short answer and a long answer. The short one fits on a postcard, and it goes like this:`
3. `Before we get to that, a few words about the weather. It rained on Monday, and by Wednesday the whole street smelled of wet leaves. Nobody minded much, since the bakery stayed open. With that settled, let us go back to the start and say that`

1,670 tokens, the shortest question 1, the longest 74, counted by `reference/reference.py questions`. Keep the longest well
under the tokens lost per push, or the low-memory row will be refused. It was 92 and 97 in the
[probes](../evidence/milestone-1-probes.txt), with the questions of before 2026-12-24.

**Replacing a question.** A question whose answer loses a token in a stream cannot be killed and counted. That is the only
reason to replace one. How many answers change is never a reason.

1. Write new openings in a fixed order and commit the list before trying any of them.
2. Ask all 48 questions and every new opening, each with its three endings, in both formats and in the larger model. Keep the
   output for all of them and name the processors. Include every processor on which a token was lost.
3. Take the questions to replace in rising order. Each gets the next unused opening that lost nothing anywhere.
4. Make every table again, on every machine. The tables are compared, so they need the same questions.

On 2026-12-24 numbers 4 and 14 were replaced, with their endings also 20, 30, 36 and 46. The list was written before it was
tried, but by then we had seen tables with the old questions, from a Mac and from GitHub. On the Mac 4, 14, 20 and 30 had never
changed, 36 and 46 had. On GitHub's AMD processor 4 had changed too. So somebody can say that steady questions were taken out.
The [evidence](../evidence/milestone-1-lost-token.txt) lists what each of the six had done.
