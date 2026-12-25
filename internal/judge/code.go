// Package judge turns a results file into the rows of the table: for every run
// that should be there, how many answers changed, or why the run cannot say.
//
// It exists so that the verdict comes from the file alone, with no server, clock
// or network, and anyone can work it out again. If it were wrong, the tool would
// report that nothing changed when it did, or count a run that shows nothing:
// the two mistakes this project is about.
//
// A rule that cannot be decided, because what it needs is not in the file, is a
// refusal. It is never a pass.
package judge

// Code is the fixed name of a reason. Tests and the gate use it, never the words.
type Code string

const (
	Counts         Code = ""
	ControlChanged Code = "control-changed" // "alone, again" differs: every row gets this
	Missing        Code = "missing"         // no such run, or a question missing, doubled or not as sent when alone; a round's warm-up or time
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
	Rounds         Code = "rounds"        // missing, in the wrong order, or not "together"
	NotSaid        Code = "not-said"      // the rule needs a number that this server does not give
	OtherEngine    Code = "other-engine"  // a token with the mark of another start
	Uncounted      Code = "uncounted"     // more rows than the questions explain
	NoScores       Code = "no-scores"     // a fingerprint is missing or malformed, or one is there where none can be
	Contradiction  Code = "contradiction" // another token, and the same fingerprint at its place
	LogDiffers     Code = "log-differs"   // vLLM: the lines of the steps do not add up to the counters or to each other
	TooNoisy       Code = "too-noisy"
	TooBusy        Code = "too-busy"   // the price of the safe path: the machine was not quiet
	WrongPath      Code = "wrong-path" // the price of the safe path: a round did not take its path
)

// Row is one line of the table. A refused row carries no numbers, so that nobody
// reads a count from a run that cannot give one.
type Row struct {
	Name           string // a situation, or "sent together, calculated apart"
	Cut            int    // 0 when there is none
	Run            int    // 1 or 2 for the two together runs, else 0
	Asked, Changed int    // Changed: answers with another token
	First, Last    int    // earliest and latest position of a first difference, from 1; 0 when none
	// The fingerprints of the scores, for a server that gives them. Compared is
	// how many were held against "alone": 0 means not compared, not "0 differ".
	Compared, OtherScores   int     // OtherScores: answers with another fingerprint
	ScoresFirst, ScoresLast int     // as First and Last
	PerStep                 float64 // requests per step, at least; our engine: tokens written per step; 0 where it decides nothing
	PerCall                 float64 // tokens written per call; 0 where it decides nothing
	Pushed                  int64
	Code                    Code
	Refused                 string // the reason in words, "" when the row counts
}

// Price is what one token per step costs in speed. A refused price carries no
// numbers, as a refused row.
type Price struct {
	Normal, One      float64 // tokens per second, middle of four rounds
	Ratio, Low, High float64 // Normal / One: middle, lowest and highest of four pairs
	Code             Code
	Refused          string
}
