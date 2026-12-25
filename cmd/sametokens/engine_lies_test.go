package main

// Every lie of the fake of our engine goes through the built command, and the
// command must say what the table under "Planted mistakes" in
// docs/milestones/5-interfaces.md says, row by row. For the old lies, which that
// table does not list, it is what their habit must do by the rules for our
// engine in the same file. If an entry here is weaker than the design, a tool
// that misses the mistake passes. The checks are in engine_check_test.go.

import (
	"slices"
	"sync"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
)

// The numbers of every run here: one cut, three questions and six starts of an
// engine before the first one that is killed.
const (
	engineCut      = 8
	engineAnswer   = 32
	enginesBefore  = 6
	engineMemory   = 64
	engineLowBlock = 6
)

// engineRow is what a row must say when it is not "counts, 0 and 0": a refusal,
// or so many answers with other tokens and with other scores, each at one place.
type engineRow struct {
	code    judge.Code
	changed int
	scores  int
	at      int // where every changed answer first differs, or anywhere
}

// engineEntry is one lie. A row that nothing speaks of counts with 0 and 0.
type engineEntry struct {
	each map[string]engineRow // by the name of the situation, as rows
	all  judge.Code           // every row is refused
	// alone is refused, and with it every row.
	alone judge.Code
	text  string   // every refusal holds this
	note  bool     // the note about killed rows is under the table
	free  bool     // no answer is held: all its lines leave together
	flags []string // for the tool
}

func engineRefused(code judge.Code) engineRow { return engineRow{code: code} }

// spoiled is one other token, which has other scores, in the rows asked together.
func spoiled(at int) engineEntry {
	r := engineRow{changed: 1, scores: 1, at: at}
	return engineEntry{each: map[string]engineRow{"together": r, "too little memory": r}}
}

func inRow(situation string, r engineRow) engineEntry {
	return engineEntry{each: map[string]engineRow{situation: r}}
}

var engineDesign = map[string]engineEntry{
	"none": {note: true},

	"other-score": {each: map[string]engineRow{"together": {scores: 1, at: engineAnswer / 2},
		"too little memory": {scores: 1, at: engineAnswer / 2}}},
	"same-scores": {each: map[string]engineRow{"together": engineRefused(judge.Contradiction),
		"too little memory": engineRefused(judge.Contradiction)}},
	"no-scores":          {alone: judge.Stopped, text: "fingerprint"},
	"short-score":        {alone: judge.Stopped, text: "fingerprint"},
	"other-mark":         {alone: judge.Stopped, text: "two marks"},
	"short":              {alone: judge.Stopped, text: "ended early"},
	"long":               {alone: judge.Stopped, text: "a line too many"},
	"loses-stream-token": {alone: judge.Stopped, text: "out of order"},
	// The engine of the very first kill cannot tell that it is that of a kill.
	// The design says that every kill after that one is spoiled. The fake spoils
	// every second one: after a spoiled kill the engine is asked to continue a
	// wrong token, and does not take that for a continuation.
	"wrong-in-stream": inRow("killed", engineRow{changed: 1, scores: 1, at: engineCut}),
	"keeps-secretly":  {alone: judge.Cached},
	"works-twice":     {alone: judge.Uncounted},
	"asked-too-often": {alone: judge.OtherTraffic},

	"wrong-first":  spoiled(1),
	"wrong-middle": spoiled(engineAnswer / 2),
	"wrong-last":   spoiled(engineAnswer),
	"wrong-again":  {all: judge.ControlChanged},
	"wrong-second-time": inRow("together, run 2",
		engineRow{changed: 1, scores: 1, at: engineAnswer / 2}),
	"wrong-after-push": inRow("too little memory", engineRow{changed: 1, scores: 1, at: anywhere}),
	"forgets-position": {each: map[string]engineRow{
		"finished": {changed: 3, scores: 3, at: engineCut + 1}, "killed": {changed: 3, scores: 3, at: engineCut + 1}}},
	"wrong-after-restart": inRow("killed", engineRow{changed: 3, scores: 3, at: engineCut + 1}),
	"beside-continued":    {each: map[string]engineRow{"finished": engineRefused(judge.NotAlone), "killed": engineRefused(judge.NotAlone)}},
	"beside-alone":        {alone: judge.NotAlone},
	"same-start-mark":     inRow("killed", engineRefused(judge.SameStart)),
	"restarts-midway":     {each: map[string]engineRow{"together": engineRefused(judge.Restarted), "too little memory": engineRefused(judge.Restarted)}},
	"never-combines":      {each: map[string]engineRow{"together": engineRefused(judge.NotTogether), "too little memory": engineRefused(judge.NotPushedOut)}},
	// Package own takes the build from the conditions, so it stops first. By file
	// the judge says no-settings.
	"no-settings":          {alone: judge.Stopped, text: "words program="},
	"never-pushes":         inRow("too little memory", engineRefused(judge.NotPushedOut)),
	"pushes-nothing":       inRow("too little memory", engineRefused(judge.PushedTooEarly)),
	"pushes-before-answer": inRow("too little memory", engineRefused(judge.PushedTooEarly)),
	"pushes-when-together": inRow("together", engineRefused(judge.PushedOut)),
	"no-counter":           {alone: judge.Stopped, flags: []string{"-start-limit", "1s"}},
	"resets-counters":      {alone: judge.Restarted},
	"other-traffic":        {alone: judge.OtherTraffic},
	"all-at-once":          {each: map[string]engineRow{"killed": engineRefused(judge.KilledTooLate)}, free: true},
	"dies-early":           {alone: judge.Stopped},
	// The limit is short only here, where nothing honest has to beat it.
	"hangs-at-start":  {alone: judge.Stopped, text: "not done within 1s", flags: []string{"-start-limit", "1s"}},
	"hangs-in-answer": {alone: judge.Stopped, text: "not done within 1s", flags: []string{"-answer-limit", "1s"}},
}

// Lies that are not run here. survives needs a second process, which only the
// built fake server leaves behind, and that one pauses 2 s at every start; the
// tool's side of it is the same for every server and is held by TestEveryLie.
// The two about speed change only how long a step takes. says-safe has a test of
// its own.
var engineNotHere = []string{"survives", "half-speed", "uneven-speed", "says-safe"}

func TestEveryEngineLie(t *testing.T) {
	t.Parallel()
	tested := slices.Clone(engineNotHere)
	for name := range engineDesign {
		tested = append(tested, name)
	}
	slices.Sort(tested)
	if lies := fake.EngineLies(); !slices.Equal(tested, lies) {
		t.Errorf("the table has %v\nthe lies are %v: add what the design says the tool must say", tested, lies)
	}
	var lies sync.WaitGroup
	free := make(chan struct{}, atOnce) // the runs mostly wait, as in TestEveryLie
	for name, e := range engineDesign {
		lies.Go(func() {
			free <- struct{}{}
			defer func() { <-free }()
			t.Run(name, func(t *testing.T) {
				b, got := runEngineLie(t, name, e)
				checkEngineRun(t, b, got, e)
			})
		})
	}
	lies.Wait()
}
