package judge

import (
	"cmp"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// base is what the rows are judged against: the first "alone", once it has passed.
type base struct {
	record record.Record
	kind   kind
	server record.Server
	alone  []record.Answer // question 1 first
}

// aloneServer is the server of the first "alone", or an empty one when it is not
// known, which the rules of that run then refuse.
func aloneServer(r record.Record) record.Server {
	var s record.Server
	if at := runsOf(r, record.Alone, 0); len(at) == 1 {
		s, _ = findServer(r, r.Runs[at[0]].Before.Start)
	}
	return s
}

// findServer finds a server by its start mark. Without a mark, or with one that
// two entries carry, we cannot know which settings were in force.
func findServer(r record.Record, start string) (record.Server, bool) {
	var found []record.Server
	for _, s := range r.Servers {
		if s.Start == start {
			found = append(found, s)
		}
	}
	if start == "" || len(found) != 1 {
		return record.Server{}, false
	}
	return found[0], true
}

func judgeAlone(r record.Record, k kind) (base, *refusal) {
	at, why := onlyRuns(r, record.Alone, 0, 1)
	if why != nil {
		return base{}, why
	}
	b := base{record: r, kind: k, alone: byQuestion(r.Runs[at[0]].Answers, r.Questions), server: aloneServer(r)}
	// Alone is its own measure of what was sent; the rest of its rules are those of every run.
	s := b.subject(at[0], b.alone, 0)
	why = firstRefusal(s, b.oneAtATime()...)
	return b, why
}

// byQuestion gives the answers in the order of the questions, or nothing when
// they are not exactly one for each question from 1 to n. It works through the
// answers, never up to n, so a made-up n costs no time or memory.
func byQuestion(answers []record.Answer, n int) []record.Answer {
	all := slices.Clone(answers) // Table does not change its input
	slices.SortFunc(all, func(x, y record.Answer) int { return cmp.Compare(x.Question, y.Question) })
	for i, a := range all {
		if a.Question != i+1 {
			return nil
		}
	}
	if len(all) != n {
		return nil
	}
	return all
}

// control is the comparison that must give 0: "alone, again", on a new server.
func (b base) control() *refusal {
	at, why := onlyRuns(b.record, record.AloneAgain, 0, 1)
	if why != nil {
		return why
	}
	s := b.subject(at[0], b.alone, 0)
	if why := firstRefusal(s, b.oneAtATime(newServer)...); why != nil {
		why.words = "alone, again: " + why.words
		return why
	}
	row, why := b.again(Row{})
	switch {
	case why != nil:
		return why
	case row.Changed != 0:
		return refuse(ControlChanged, "%d of %d answers changed when asked again with nobody else there, the first at position %d: no difference can be told from this",
			row.Changed, b.record.Questions, row.First)
	case row.OtherScores != 0:
		return refuse(ControlChanged, "%d of %d answers had other scores when asked again with nobody else there, the first at position %d: no difference can be told from this",
			row.OtherScores, b.record.Questions, row.ScoresFirst)
	}
	return nil
}

// again compares "alone, again", of which there is one run: see control.
func (b base) again(row Row) (Row, *refusal) {
	why := b.compare(&row, b.record.Runs[runsOf(b.record, record.AloneAgain, 0)[0]].Answers, 0)
	return row, why
}

// judge fills in one expected row.
func (b base) judge(row Row) Row {
	var why *refusal
	switch row.Name {
	case record.AloneAgain: // the control has passed: nothing changed, and this says how much was compared
		row, why = b.again(row)
	case record.LowMemory:
		row, why = b.lowMemory(row)
	case record.Finished:
		row, why = b.finished(row)
	case record.Killed:
		row, why = b.killed(row)
	default:
		row, why = b.together(row)
	}
	if why != nil {
		return refused(row, why)
	}
	return row
}
