package main

// Every lie of the fake server goes through the built command, and the command
// must say what the table under "fakeserver -lie NAME" in
// docs/milestones/1-interfaces.md says. This is the check that the tool finds
// mistakes: if an entry here is weaker than the design, a tool that misses the
// mistake passes. The checks are in lies_check_test.go.

import (
	"slices"
	"sync"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
)

// The numbers of every run here. The design's 512 stands for the normal limit;
// 64 is one that does not lie above the memory of "too little memory", which
// the command would refuse.
const (
	firstCut, secondCut = 8, 16
	answerTokens        = 32
	normalLimit         = "64"
)

// afterCut stands for the position one after the cut of the row, anywhere for a
// position that depends on when the requests arrived.
const (
	afterCut = -1
	anywhere = -2
)

// row is what a row must say when it is not "counts, 0 changed".
type row struct {
	code        judge.Code
	changed, at int // at: where every changed answer first differs
}

func refused(code judge.Code) row { return row{code: code} }
func changed(n, at int) row       { return row{changed: n, at: at} }

// rows are the exceptions, by the name of the situation. "together", "finished"
// and "killed" mean both rows of that name; a run or cut can be named too.
type rows map[string]row

// entry is one line of the design's table. A row that no field speaks of counts,
// with 0 changed.
type entry struct {
	rows  rows
	alone judge.Code // alone is refused, and with it every row
	all   judge.Code // every row is refused
	apart bool       // the together rows are "sent together, calculated apart"
	// step1 asks for a second run with a largest step of 1: same exceptions.
	step1 bool
	// speed is what "speed" must say, nil when the design says nothing about it.
	speed *speed
	// noRun is for the lies that are about the speed alone.
	noRun bool
	text  string // every refusal holds this
	note  bool   // the note about killed rows is under the table
	// oneCut leaves out the second cut, and three asks 3 questions in place of 6,
	// for a lie where each kill takes seconds. With 2, both "together" rows are
	// refused: reading the questions takes calls too, so even two answers that
	// are always beside each other come to fewer than 2 requests per step.
	oneCut, three bool
	flags         []string
}

// speed is a refusal code, or a range for how many times as fast normal is.
type speed struct {
	code      judge.Code
	low, high float64
}

// together is the design's "1 changed, at exactly that position". The answers of
// "too little memory" are asked together too (note 16).
func together(at int) entry {
	return entry{rows: rows{"together": changed(1, at), "too little memory": changed(1, at)}}
}

// neverTogether is the design's row for never-combines and claims-busy. Nobody
// is pushed out either (note 16).
var neverTogether = entry{
	rows:  rows{"together": refused(judge.NotTogether), "too little memory": refused(judge.NotPushedOut)},
	step1: true,
	speed: &speed{code: judge.NotTogether},
}

func killedOnly(code judge.Code) entry { return entry{rows: rows{"killed": refused(code)}} }

func lowMemoryOnly(code judge.Code) entry {
	return entry{rows: rows{"too little memory": refused(code)}}
}

var design = map[string]entry{
	"none":     {},
	"late-log": {},

	"wrong-first":  together(1),
	"wrong-middle": together(answerTokens / 2),
	"wrong-last":   together(answerTokens),
	"wrong-again":  {all: judge.ControlChanged},
	"beside-alone": {alone: judge.NotAlone},
	// The first "together" run is right, the second is not.
	"wrong-second-time": {rows: rows{"together, run 2": changed(1, answerTokens/2)}},
	"same-text":         together(answerTokens / 2), // "1 changed"
	"other-text":        {},                         // "0"

	"never-combines": neverTogether,
	"claims-busy":    neverTogether,

	"splits-after-count": {apart: true},
	"no-shared-memory":   {rows: rows{"together": refused(judge.NoSettings)}},
	"no-settings":        {rows: rows{"together": refused(judge.NoSettings)}},

	// "low memory refused": nobody pushed out, or nothing shows that an answer
	// had begun.
	"never-pushes":         lowMemoryOnly(judge.NotPushedOut),
	"pushes-nothing":       lowMemoryOnly(judge.PushedTooEarly),
	"pushes-before-answer": lowMemoryOnly(judge.PushedTooEarly),

	"wrong-after-push":     {rows: rows{"too little memory": changed(1, anywhere)}},
	"pushes-when-together": {rows: rows{"together": refused(judge.PushedOut)}},
	// "finished and killed: all changed, at cut + 1"
	"forgets-position": {rows: rows{"finished": changed(6, afterCut), "killed": changed(6, afterCut)}},
	// "killed changed, finished 0": every second half is a new server's.
	"wrong-after-restart": {rows: rows{"killed": changed(6, afterCut)}},
	"same-start-mark":     killedOnly(judge.SameStart),
	// "killed changed at that position": the wrong token is the 8th.
	"wrong-in-stream":  {rows: rows{"killed": changed(6, 8)}},
	"beside-continued": {rows: rows{"finished": refused(judge.NotAlone), "killed": refused(judge.NotAlone)}},
	"restarts-midway": {rows: rows{
		"together, run 1": refused(judge.Restarted), "too little memory": refused(judge.Restarted),
		"together, run 2": refused(judge.NoSettings)}},

	// "refused: 1 token too few or too many"
	"short": {alone: judge.WrongLength},
	"long":  {alone: judge.WrongLength},
	// "refused, each with its own reason"
	"uses-cache":      {alone: judge.Cached},
	"drafts":          {alone: judge.Drafts},
	"no-counter":      {alone: judge.Stopped, text: "kv_preemptions_total"},
	"resets-counters": {alone: judge.Restarted},
	"other-traffic":   {alone: judge.OtherTraffic},

	// "not caught. Killed counts as usual, and the note under the table is there"
	"traffic-in-first-half": {note: true},

	"loses-stream-token": killedOnly(judge.LostToken),
	"all-at-once":        killedOnly(judge.KilledTooLate),
	"dies-early":         killedOnly(judge.NotKilled),
	// The tool waits 5 seconds for the port after each of these kills, so one
	// cut and few questions.
	"survives": {rows: rows{"killed": refused(judge.StillAnswers)}, oneCut: true, three: true},

	// "refused, with the time limit in the text". The limit is short only here,
	// where nothing honest has to beat it.
	"hangs-at-start":  {alone: judge.Stopped, text: "not done within 2s", flags: []string{"-start-limit", "2s"}},
	"hangs-in-answer": {alone: judge.Stopped, text: "not done within 2s", flags: []string{"-answer-limit", "2s"}},

	// "speed about 2". The calls of this server take 20 and 40 ms, so answers
	// of 32 tokens are long enough.
	"half-speed": {noRun: true, speed: &speed{low: 1.5, high: 2.3}},
	// Calls of 2 ms: long answers, so that a round is long beside what a busy
	// machine adds.
	"uneven-speed": {noRun: true, speed: &speed{code: judge.TooNoisy}, flags: []string{"-length", "128"}},
}

// atOnce is how many lies are tried side by side. The runs mostly wait, so this
// does not follow GOMAXPROCS as t.Parallel does.
const atOnce = 8

// The speeds that are timed are measured after everything else, so that the rest
// of this test is not in their times. The two are side by side: a speed run
// mostly waits, and both held so under load.
func TestEveryLie(t *testing.T) {
	t.Parallel()
	for name := range design {
		if !slices.Contains(fake.Lies(), name) {
			t.Errorf("the table has %q, which is no lie of the fake server", name)
		}
	}
	var lies sync.WaitGroup
	free := make(chan struct{}, atOnce)
	for _, name := range fake.Lies() {
		e, known := design[name]
		if !known {
			t.Errorf("the lie %q has no entry: add what the design says the tool must say", name)
			continue
		}
		if e.noRun {
			continue
		}
		lies.Go(func() {
			free <- struct{}{}
			defer func() { <-free }()
			t.Run(name, func(t *testing.T) {
				checkRun(t, name, e, normalLimit)
				if e.step1 {
					checkRun(t, name, e, "1")
				}
				if e.speed != nil { // a refusal, which no timing changes
					checkSpeed(t, name, e)
				}
			})
		})
	}
	lies.Wait()
	var timed sync.WaitGroup
	for _, name := range fake.Lies() {
		if e := design[name]; e.noRun {
			timed.Go(func() { t.Run(name, func(t *testing.T) { checkSpeed(t, name, e) }) })
		}
	}
	timed.Wait()
}
