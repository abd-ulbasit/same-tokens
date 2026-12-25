package judge_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The keys a results file had before milestone 5, and those it adds. A key in
// neither list is a field that the frozen verdicts were never shown.
var (
	oldKeys = strings.Fields(`Head Format System Processor Command Files Name SHA256 QuestionsSHA256 Questions Length
		Servers Start Memory Limit Build Info Backend LargestStep SharedMemory Streams
		Cuts Runs Situation Cut Load Seconds Before After Answers Problem
		Calls Read Cached Written Pushed Lost Drafts Question Sent Tokens
		Kills Received Counts Final Signal PortClosed Rest Rounds Run`)
	addedKeys = strings.Fields(`Speaks Unsaid Broken Counted Asked Rows Scores Marked`) // and Start, a key of old
)

// Every field of both kinds of file must be old or in the list of new ones. %#v
// prints each field of a struct, also an empty one, so one that is added later
// shows here without anybody filling it in. It needs one value in every list.
func TestNoFieldIsForgotten(t *testing.T) {
	answer := []record.Answer{{}}
	run := record.Run{Answers: answer}
	head := record.Head{Files: []record.File{{}}, Servers: []record.Server{{}}}
	text := fmt.Sprintf("%#v %#v",
		record.Record{Head: head, Runs: []record.Run{run}, Kills: []record.Kill{{}}},
		record.Speed{Head: head, Rounds: []record.Round{{Run: run}}})
	found := map[string]bool{}
	for _, m := range regexp.MustCompile(`[{ ](\w+):`).FindAllStringSubmatch(text, -1) {
		found[m[1]] = true
	}
	for key := range found {
		if !slices.Contains(oldKeys, key) && !slices.Contains(addedKeys, key) {
			t.Errorf("the record has a field %q that is neither old nor in the list of new ones: the frozen verdicts must be shown it", key)
		}
	}
	for _, key := range oldKeys {
		if !found[key] {
			t.Errorf("no field %q was seen: the values above no longer reach every type", key)
		}
	}
}
