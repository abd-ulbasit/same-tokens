// Package report is what goes into the engine and what comes out, as JSON: the
// questions it is asked (Ask) and what one run of it saw (Run).
//
// It exists so that running and judging stay apart: the engine is told no
// answers, and another program judges from the file alone. If it were wrong, a
// token or a number inside the model could change or be made up on its way, and
// the verdict would be about something the engine never did.
//
// Reading accepts exactly what writing writes, so an unknown, missing, doubled
// or differently spelled key, null and any other layout are errors. Beyond that
// form it checks each text by itself: a sha256 is 64 lower-case hex digits, a
// fingerprint 16, and a part is one of Parts.
//
// Ranges and counts are NOT checked here: a last of 0 or below, a first after
// last, a negative load, a question 0, a negative position or token, token and
// fingerprint lists of different length, a wrong number of answers, a log of
// steps or a count that cannot be true, a wrong number of arrivals, and broken
// and together: a run that says it broke rule 1 is read like any other, and so
// is any number of requests at once. For a run, package verdict, which judges,
// must check all of these, and refuse such a run where it does not belong. For
// an ask, cmd/engine must.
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

// Answer is what the engine said to one question.
type Answer struct {
	Tokens       []int    `json:"tokens"`
	Fingerprints []string `json:"fingerprints"` // one per token, 16 hex digits
	First        float64  `json:"first"`        // seconds from sending the question to the first token
	Last         float64  `json:"last"`         // seconds from sending the question to the last token
}

// Run is one run of the engine over all questions.
type Run struct {
	SHA256      string   `json:"sha256"`       // of the model file that was loaded
	Threads     int      `json:"threads"`      // the number of threads Step was given
	LargestStep int      `json:"largest_step"` // most rows in one Step, counted
	Load        float64  `json:"load"`         // 1-minute load average, read just before the first question
	Answers     []Answer `json:"answers"`
	Values      []Values `json:"values"` // of the watched positions; Every is 1

	// The rest is about answering several requests at once. None of these keys
	// is written when it is empty, so a file written before stays as it was.
	Broken   string  `json:"broken,omitempty"`   // "rule 1" when the engine broke that rule on purpose, else ""
	Together int     `json:"together,omitempty"` // most requests at once; 0: each question alone, with memory of its own
	Blocks   int     `json:"blocks,omitempty"`   // how many blocks of memory the requests shared, when Together is not 0
	Counted  Counted `json:"counted,omitzero"`   // what the engine counted itself
	// Steps is the log: for each step, one entry per request that had rows in it,
	// as question (from 1), first position (from 0) and number of rows. A step
	// without entries is one in which nothing was calculated.
	Steps [][][3]int `json:"steps,omitempty"`
}

// Counted is how much the engine calculated, by its own count.
type Counted struct {
	Steps int `json:"steps"`
	Rows  int `json:"rows"`
}

// Ask is what the engine is told: the questions without their answers.
type Ask struct {
	Length    int     `json:"length"` // tokens per answer
	Questions [][]int `json:"questions"`
	Watch     []Place `json:"watch"` // whose layer values are wanted
	// Arrives has one entry per question: the step before which it joins the
	// line of requests, from 0.
	Arrives []int `json:"arrives,omitempty"`
}

// Place is one position of one question.
type Place struct {
	Question int `json:"question"` // from 1
	Position int `json:"position"` // from 0
}
