package table

// The table of our engine. It says a fingerprint of the scores for every token,
// so there are two columns more, and two paths to take, so the table says which
// one was taken. It gives no largest step and no requests per step: it counts
// its own steps.

import (
	"bytes"
	"fmt"
	"strconv"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The widths of the columns that the table of llama.cpp does not have.
const (
	scoresWidth    = 18
	perStepWidth   = 27
	compared       = "Compared: a fingerprint of all scores for every new token."
	notCompared    = "not compared"
	perStepHeading = "tokens per step"
)

const engineNotes = `changed at, at: the earliest and the latest position at which an answer first differs, in tokens, then in scores.
tokens per step: tokens written per step, a lower bound: a step may only read.
This table is about what happened in these situations, for this model, on this type of processor.
`

// pathLine says which path the servers of the file took, as they say it. Where
// they do not all say the same, every answer is named: the table must not stand
// under the name of one of them.
// An engine with no build never said what it is, so it has no path to name.
func pathLine(servers []record.Server) string {
	var paths []string
	for _, s := range servers {
		if s.Build == "" {
			continue
		}
		switch s.Broken {
		case "":
			paths = append(paths, "safe: no server says that it breaks a rule")
		case "rule 1":
			paths = append(paths, "fast: the servers break rule 1 on purpose")
		default:
			paths = append(paths, "the servers break "+s.Broken+" on purpose")
		}
	}
	return oneValue(paths)
}

func printEngineLine(out *bytes.Buffer, name, changed, at, scores, scoresAt, step, pushed string) {
	fmt.Fprintf(out, "%-*s%-*s%-*s%-*s%-*s%-*s%s\n", nameWidth, fitName(out, name),
		changedWidth, changed, atWidth, at, scoresWidth, scores, atWidth, scoresAt, perStepWidth, step, pushed)
}

func printEngineRow(out *bytes.Buffer, row judge.Row) {
	if isRefused(row.Code, row.Refused) {
		printRefused(out, rowName(row), row.Code, row.Refused)
		return
	}
	// Compared counts fingerprints. With none, or with no answer asked, a 0 would
	// read as "looked and found nothing".
	seen := row.Compared > 0 && row.Asked > 0
	changed, scores := notCompared, notCompared
	if seen || row.Changed != 0 {
		changed = fmt.Sprintf("%d of %d", row.Changed, row.Asked)
	}
	if seen {
		scores = fmt.Sprintf("%d of %d", row.OtherScores, row.Asked)
	}
	step := "-"
	if row.PerStep > 0 {
		step = atLeast(row.PerStep)
	}
	printEngineLine(out, rowName(row), changed, positions(row.First, row.Last), scores,
		positions(row.ScoresFirst, row.ScoresLast), step, strconv.FormatInt(row.Pushed, 10))
}
