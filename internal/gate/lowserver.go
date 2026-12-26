package gate

// Every table of rows has one run with little memory, on a server of its own,
// as package situations starts them. The memory of a server is asked by its
// start mark, so a file that put another run or a kill on that server would have
// it measured with less memory than the row says, and pass.

import "github.com/abd-ulbasit/same-tokens/internal/record"

// lowServer gives the start mark of the server with little memory, and refuses
// everything else that has it. Without such a run, or when it never had a server,
// the mark is "" and says nothing of the others: such a file is refused anyway.
func lowServer(path string, r record.Record, p *problems) string {
	var low string
	var its int // the run that gave low, read only when there is one
	for i, run := range r.Runs {
		if run.Situation == record.LowMemory {
			low, its = run.Before.Start, i
		}
	}
	if low == "" {
		return ""
	}
	for i, run := range r.Runs {
		if i != its && run.Before.Start == low {
			p.add("%s: the run %q, cut %d, is on the server with little memory", path, run.Situation, run.Cut)
		}
	}
	for _, k := range r.Kills {
		// The killed server, and the one that gave the second half.
		if k.Start == low || k.Before.Start == low {
			p.add("%s: the kill of question %d, cut %d, is on the server with little memory", path, k.Question, k.Cut)
		}
	}
	return low
}
