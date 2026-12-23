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
	Together   = "together" // two runs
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
	Turns, Read, Cached, Written, Pushed, Lost, Drafts int64
}

type Answer struct {
	Question int   // from 1
	Sent     []int // every token sent: the question, and the first part when there is one
	Tokens   []int
	Cached   int // the server's cached count for this answer
}

type Run struct {
	Situation     string
	Cut           int // only for Finished
	Load, Seconds float64
	Before, After Counters
	Answers       []Answer
	Problem       string // why it stopped early, "" when it did not
}

type Kill struct {
	Question, Cut int
	Start         string // the server that was killed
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
	Rounds []Round
}

type Round struct {
	Limit int // 512 or 1
	Run   Run
}

func Write(w io.Writer, r Record) error
func Read(rd io.Reader) (Record, error)
func WriteSpeed(w io.Writer, s Speed) error
func ReadSpeed(rd io.Reader) (Speed, error)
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
func ReadLog(log io.Reader) (record.Server, error)

// package situations
type Plan struct {
	Command                 []string
	Questions               [][]int
	Length, AtOnce          int // 128, 8
	Cuts                    []int
	Memory, LowMemory       int
	Limit                   int
	StartLimit, AnswerLimit time.Duration
	Logs                    string // folder for the servers' logs, never committed
}

func Run(ctx context.Context, p Plan) (record.Record, error)
func Speed(ctx context.Context, p Plan) (record.Speed, error)

// package judge
type Row struct {
	Name           string
	Asked, Changed int
	First, Last    int     // earliest and latest position of a first difference, from 1; 0 when none
	AtLeast        float64 // requests per step
	Pushed         int64
	Refused        string // the reason, "" when the row counts
}

type Price struct {
	Normal, One      float64 // tokens per second, median
	Ratio, Low, High float64 // Normal / One: median, lowest and highest pair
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
	Log                  io.Writer
}

func New(o Options) (http.Handler, error)
func Lies() []string

// package gate
func Evidence(dir string) error
func Milestone1(dir string) error
func Tables(dir string) error
```

What the names leave open:

- `server.Start` picks a free port, fails if anybody answers there, puts the program in its own process group and fills in `{port}`, `{memory}` and `{limit}`. `Kill` sends signal 9 to the whole group, waits, then tries the port. When the tool stops for any reason, Ctrl-C included, no server is left. (In a probe an interrupted script left one running.)
- `server.Files` skips links and hashes the files themselves.
- `Client.Counters` returns an error that names a missing counter. `situations` writes errors into `Problem` and goes on where it can.
- A second real server later means a second package beside `llama`. No interface until then. Our own engine only has to offer the part below.

## The part of llama.cpp's API we use

| | |
|---|---|
| `GET /health` | 200 when ready |
| `POST /completion`, sent | `prompt` (numbers), `n_predict`, `temperature` 0, `ignore_eos` true, `return_tokens` true, `cache_prompt` false, `stream`, `timings_per_token` true |
| answer, and each event `data: {...}` | `tokens`, `tokens_predicted` (the count), `timings.cache_n`, `stop` (true in the final event, which has no tokens) |
| `GET /metrics` | Header `Process-Start-Time-Unix` is the start mark. `llamacpp:` + `n_decode_total` (turns), `prompt_tokens_total` (read), `prompt_tokens_cached_total`, `tokens_predicted_total` (written, added when an answer ends), `kv_preemptions_total` (pushed), `kv_preempted_tokens_total` (lost), `spec_decode_num_drafts_total` |
| log with `-lv 4` | `build ...`, `system_info: ...`, `loaded CPU backend from ...` (read in the source; the Mac build does not print it), `llama_context: n_ubatch = 1`, `kv_unified = true`, `llama_kv_cache: ... 8/1 seqs` (the second number is the streams) |

Not used: `n_busy_slots_per_decode`. It is an average since the start and counts paused requests.

## Rules with a number in them

| Rule | Limit |
|---|---|
| requests per step, at least | written / (turns + (read + written + lost) / largest step). Needs shared memory and 1 stream, else refused |
| together | 2 or more. Below 2 with largest step 1: "sent together, calculated apart". Below 2 otherwise: refused |
| alone, finished, second half of a kill | turns >= written |
| too little memory | pushed > 0 and lost / pushed > tokens in the longest question. Every other row: pushed = 0 |
| kill | cut <= received < 128, `Counts[i]` = tokens received up to event i, no final event, signal 9, port closed, another start mark afterwards |
| kill and its control | `Rest.Sent` = question + first cut tokens received. If those differ from "alone", the answer counts as changed at that position |
| speed | 4 pairs, highest ratio / lowest <= 1.5, and the rules for its own kind of "together" in every round |

## The lies

`fakeserver -lie NAME`. The fake has a small real scheduler, so its honest counters are true. Tests use 6 short questions and
short time limits.

| Lie | Must give |
|---|---|
| none | 0 in every row, no refusal |
| `wrong-first`, `wrong-middle`, `wrong-last` (when together) | 1 changed, at exactly that position |
| `wrong-again` | all rows refused |
| `same-text` (other token), `other-text` (same token) | 1 changed; 0 |
| `never-combines`, `claims-busy` | together refused |
| `splits-after-count` (log shows largest step 1) | "sent together, calculated apart", never "together" |
| `no-shared-memory`, `no-settings` (in the log) | together refused |
| `never-pushes`, `pushes-nothing`, `pushes-before-answer` | low memory refused |
| `wrong-after-push` | low memory 1, other rows 0 |
| `pushes-when-together` | together refused |
| `forgets-position` | finished and killed: all changed, at cut + 1 |
| `wrong-after-restart` | killed changed, finished 0 |
| `short`, `long` | refused: 1 token too few or too many |
| `uses-cache`, `drafts`, `no-counter`, `resets-counters`, `other-traffic` | refused, each with its own reason |
| `traffic-in-first-half` | **not caught.** Killed counts as usual, and the note under the row is there |
| `loses-stream-token`, `all-at-once`, `dies-early`, `survives` | killed refused, each with its own reason |
| `hangs-at-start`, `hangs-in-answer` | refused, with the time limit in the text |
| `half-speed` (with limit 1) | speed about 2 |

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
| 5 | **12** Kills | `internal/situations/kill.go` | Honest fake, many random cuts, printed seed |
| 5 | **13** Speed | `internal/situations/speed.go` | Order and warm-up, seen from the fake's side |
| 5 | **14 J** Gate | `internal/gate`, `cmd/gate` | Each of these fails: a flag dropped, a zero changed, speed missing or refused, **one library changed**, a table edited by hand, no results at all |
| 6 | **15** Command line | `cmd/sametokens` | Exit codes 0, 1, 2 |
| 7 | **16 J** All lies | `cmd/sametokens/lies_test.go` | The table above |
| 7 | **17** Real runs | `scripts/llama-tables.sh`, `Makefile`, `.github/workflows/runner-table.yml` | Runs on a branch |
| 8 | **18** Mac, **19** runner, **20** larger model | `results/mac`, `results/runner`, `results/larger` | The gate |
| 9 | **21** README and fresh clone | `README.md`, `Makefile`, `docs/milestones/1.md` | An agent that knows only the README repeats "Done when" |

Notes for single tasks:

- **1.** Coverage: `go test -race` with a script that fails under 85% for any package except `main`. Mutants: [Gremlins](https://github.com/go-gremlins/gremlins) v0.10.1 through `go run`, outside `go.mod`, on `internal/judge` only; a survivor needs a reason in `internal/judge/mutants.txt`. It needs Go 1.27 and we have not tried it. If it misses the planted survivor, write a small script.
- **2.** The converter needs `sentencepiece` 0.2.3: give it its own group, pinned by `uv.lock`. The model file holds a name, taken from the input folder unless told otherwise, so its sha256 depends on that folder. Pass `--model-name SmolLM2-135M`, then record the new sha256. If Linux makes other bytes, publish the Mac's files as a release and download those everywhere.
- **3.** These are the 48 questions of the early runs: 1,149 tokens, the longest 42. The openings are ordinary English and code.
- **14.** `gate evidence DIR` is for every machine: all files there, all from one build, no row refused. The one exception is a changed "alone, again", which is a result by itself. `gate milestone-1 DIR` is for the Mac only and adds the PRD's numbers. `gate tables DIR` makes every table again and compares; it fails on an empty folder.
- **17.** One table at a time everywhere: the server uses 4 threads and the runner has 4 cores. One job per format; normal, one token and speed in the same job, because two runners can have different processors. Files are uploaded even when a row is refused.
- **18.** Adds `gate tables results` to `make check`. The three pull requests of wave 8 merge one after the other.
- **20.** SmolLM2-1.7B at commit `effd688a12921b4cc83e3312b6feb579f70f9c71`, Q8_0, normal setting, cut 64 only. 3.4 GB; safetensors sha256 `1193528982f4ac0c0b707ce36fd7dc03a0ef6f3e1a432deb886dce2e90c300c0`.
