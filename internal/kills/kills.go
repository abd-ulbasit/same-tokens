// Package kills is the record of a run of kills: what was asked, what each
// engine said and how each one ended. The program that kills writes it and the
// judge, package verdict, reads it. It judges nothing.
//
// It exists apart from both so that the program that kills cannot also decide
// what its run shows. If it were wrong, the judge would hold its rules against
// something else than what happened: a line or a field that is lost, doubled or
// read as 0 could pass. So a file is read only when writing it again gives the
// same bytes.
package kills

import "github.com/abd-ulbasit/same-tokens/internal/wire"

// Run is one run of kills.
type Run struct {
	Where  string      `json:"where"` // "processes" or "pods". The judge is told too, and refuses the other
	Length int         `json:"length"`
	Alone  [2][]Answer `json:"alone"` // the same questions, asked of each of the two engines of the first kill, one at a time
	Kills  []Kill      `json:"kills"`
}

// Answer is one question and what came back for it.
type Answer struct {
	Question    int          `json:"question"` // from 1
	Temperature float64      `json:"temperature"`
	Seed        uint64       `json:"seed"`
	Lines       []wire.Token `json:"lines"`   // as they came
	Problem     string       `json:"problem"` // why it stopped early, "" when it did not
	// Wait is how long the reader waited at the hand-over, in milliseconds: between
	// the last line of one engine and the first of the next. 0 without a hand-over.
	// It is printed and not judged.
	Wait int `json:"wait"`
}

// Kill is one round: one engine is killed, the other finishes.
type Kill struct {
	Victim     string     `json:"victim"` // start marks
	Survivor   string     `json:"survivor"`
	Conditions [2]string  `json:"conditions"` // of the two
	Broken     string     `json:"broken"`     // of both, or "rule 4, one of two" and so on
	Last       wire.State `json:"last"`       // of the victim: asked right before the kill, with nothing in between
	Signal     int        `json:"signal"`     // processes: from the wait status
	Pod        string     `json:"pod"`        // Pods: "uid phase exitCode reason restarts", the kubelet's words
	Before     wire.State `json:"before"`     // of the survivor
	After      wire.State `json:"after"`
	Next       string     `json:"next"` // start mark of the engine that took the victim's place
	Answers    [4]Answer  `json:"answers"`
}
