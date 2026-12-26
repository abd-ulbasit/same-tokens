// Package record is the results file: what a run of the tool saw, as JSON with
// one answer per line, one kill per line, and what a kill's second server
// answered on a line of its own.
//
// It exists so that running and judging stay apart: every verdict is worked out
// from this file alone, so anyone can work it out again. If it were wrong, a
// value could change or be made up on its way through the file, and the table
// would report something the server never did. The files are public, so it also
// keeps home paths out of them.
//
// There is no checksum. Reading refuses a file that was not written this way,
// but an edit by hand that keeps to it, such as a token 10 changed to 11,
// passes.
//
// It gives no verdict and does not check that counts make sense together. That
// is the work of package judge.
package record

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

// Head is what every kind of results file starts with.
type Head struct {
	Format            int // 1
	System, Processor string
	Command           []string // folders removed, {port} {memory} {limit} kept
	Files             []File   // files named in the command, the program, every library beside it
	QuestionsSHA256   string
	Questions         int      // how many
	Length            int      // tokens per answer
	Servers           []Server // one per start, in order

	// The fields below, here and in the types after this one, are for servers
	// other than llama.cpp. Each is left out of the file when empty, so that a
	// file from before them keeps its bytes. See closed.go.
	Speaks string   `json:",omitempty"` // which kind of server, "" is llama.cpp
	Unsaid []string `json:",omitempty"` // the numbers this kind never says: 0 or false there means nothing

	// Features is for vLLM alone: which of avx2, avx512f, avx512_bf16, amx_tile
	// and amx_bf16 the processor has, as Linux says.
	Features string `json:",omitempty"`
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
	Broken       string `json:",omitempty"` // the rule the server says it breaks on purpose
}

type Counters struct {
	Start                                              string
	Calls, Read, Cached, Written, Pushed, Lost, Drafts int64
	Counted                                            *Counted `json:",omitempty"` // nil when the server does not count them
	// Steps is the server's log so far, read right after the counters. vLLM alone.
	Steps *Steps `json:",omitempty"`
}

// Steps are the sums over all lines a server wrote for its steps since it started.
type Steps struct {
	Lines, Odd           int64 // Odd: of another shape, "(dummy)", or not numbered 0, 1, 2 and so on
	Reads, Context, Next int64 // "context requests", "context tokens", "generation tokens"
}

// FirstHalf is the log of a server that is killed: before its question, and after
// its death. vLLM alone.
type FirstHalf struct{ Before, After Steps }

// Counted is what a server that counts every row of its sums says about them.
type Counted struct {
	Asked, Rows int64 // questions taken and rows calculated since it started
}

type Answer struct {
	Question int   // from 1
	Sent     []int // every token sent: the question, and the first part when there is one
	Tokens   []int // only the new ones: Length, or Length - Cut after a first part
	Cached   int   // the server's cached count for this answer

	Scores []string `json:",omitempty"` // one fingerprint of the scores for each new token
	Start  string   `json:",omitempty"` // the start mark in the answer's lines
}

type Run struct {
	Situation     string
	Cut           int     // only for Finished
	Load          float64 // 1-minute load average, read just before the first question; in a price file, before the round's engine starts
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

	Scores []string `json:",omitempty"` // fingerprints of Received
	Marked string   `json:",omitempty"` // the start mark in the lines of Received

	First *FirstHalf `json:",omitempty"` // of the server that is killed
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
