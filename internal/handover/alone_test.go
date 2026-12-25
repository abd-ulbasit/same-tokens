// The rows about alone, each by one change.

package handover

import (
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
)

// both changes the same answer of the two engines' lists of alone.
func both(run *kills.Run, i int, do func(a *kills.Answer)) {
	do(&run.Alone[0][i])
	do(&run.Alone[1][i])
}

// The list holds question 1 at 0, question 1 at 0.8, question 2 at 0 and so on.
func TestKillsRefusedAlone(t *testing.T) {
	remark := func(mark string) func(r *kills.Run) {
		return func(r *kills.Run) {
			for i := range r.Alone[1] {
				engines(&r.Alone[1][i], 0, 12, mark)
			}
		}
	}
	checkChanges(t, "processes", "", []change{
		{"two marks in one list", func(r *kills.Run) { r.Alone[0][3].Lines[5].Engine = "E1" },
			exitRefused, `alone, engine 1: lines of two engines, "E0" and "E1"`},
		{"no mark in the first line", func(r *kills.Run) { r.Alone[0][0].Lines[0].Engine = "" }, exitRefused,
			"alone, engine 1: question 1 at 0: token 1 is of an engine without a mark"},
		{"one engine asked twice", remark("E0"), exitRefused, `alone: both lists are of engine "E0"`},
		{"not the engines of the first kill", remark("E9"), exitRefused,
			`alone: the engines are "E0" and "E9", the first kill's are "E0" and "E1"`},
		{"an answer missing", func(r *kills.Run) { r.Alone[0] = r.Alone[0][1:] }, exitRefused,
			"alone, engine 1: 7 answers, want 8"},
		{"a question twice", func(r *kills.Run) { r.Alone[1][1] = r.Alone[1][0] }, exitRefused,
			"alone, engine 2: question 1 at 0 is there twice"},
		{"no lines", func(r *kills.Run) { both(r, 0, func(a *kills.Answer) { a.Lines = nil }) }, exitRefused,
			"alone, engine 1: question 1 at 0: 0 lines of 12"},
		{"short", func(r *kills.Run) { r.Alone[1][2].Lines = r.Alone[1][2].Lines[:11] }, exitRefused,
			"alone, engine 2: question 2 at 0: 11 lines of 12"},
		{"stopped early", func(r *kills.Run) { r.Alone[1][2].Problem = "eof" }, exitRefused,
			`alone, engine 2: question 2 at 0: it says "eof"`},
		{"a wait", func(r *kills.Run) { r.Alone[1][2].Wait = 5 }, exitRefused,
			"alone, engine 2: question 2 at 0: a wait of 5 ms without a hand-over"},
		{"a position", func(r *kills.Run) { r.Alone[0][2].Lines[4].Position++ }, exitRefused,
			"alone, engine 1: question 2 at 0: line 5 is at position 7, want 6"},
		{"no fingerprint", func(r *kills.Run) { r.Alone[0][2].Lines[4].Fingerprint = "" }, exitRefused,
			`alone, engine 1: question 2 at 0: the fingerprint "" at token 5`},
		{"another seed", func(r *kills.Run) { r.Alone[0][3].Seed++ }, exitRefused,
			"alone, engine 1: question 2 at 0.8: asked with seed"},
		{"no such question", func(r *kills.Run) { r.Alone[0][3].Question = 5 }, exitRefused,
			"alone, engine 1: question 5, the reference has 4"},
		{"question 0", func(r *kills.Run) { r.Alone[0][3].Question = 0 }, exitRefused,
			"alone, engine 1: question 0, the reference has 4"},
		{"another temperature", func(r *kills.Run) { r.Alone[0][3].Temperature = 0.7 }, exitRefused,
			"alone, engine 1: question 2 at temperature 0.7, want 0 or 0.8"},
		{"engines differ in a token", func(r *kills.Run) { r.Alone[1][2].Lines[8].Token++ }, exitRefused,
			"alone, question 2 at 0, token 9: the two engines differ"},
		{"engines differ in a fingerprint", func(r *kills.Run) { r.Alone[1][7].Lines[11].Fingerprint = "0000000000000000" },
			exitRefused, "alone, question 4 at 0.8, token 12: the two engines differ"},
		{"not the library's at 0", func(r *kills.Run) { both(r, 0, func(a *kills.Answer) { a.Lines[0].Token++ }) },
			exitRefused, "alone, question 1 at 0, token 1: it is"},
		{"not the library's at 0.8, its last token", func(r *kills.Run) {
			both(r, 7, func(a *kills.Answer) { a.Lines[3].Token++ })
		}, exitRefused, "alone, question 4 at 0.8, token 4: it is"},
		// Past the reference's 4 tokens the library says nothing: the answers of
		// the kills are then not those of alone.
		{"behind the library's tokens", func(r *kills.Run) { both(r, 0, func(a *kills.Answer) { a.Lines[4].Token++ }) },
			exitDiffers, "first difference: round 1, question 1 at 0, token 5"},
	})
	checkChanges(t, "processes", "rule 1", []change{
		{"rule 1 and not the library's at 0.8", func(r *kills.Run) {
			both(r, 1, func(a *kills.Answer) { a.Lines[0].Token++ })
		}, exitRefused, "alone, question 1 at 0.8, token 1: it is"},
	})
	checkChanges(t, "processes", "rule 4", []change{
		{"rule 4 and not the library's at 0", func(r *kills.Run) {
			both(r, 0, func(a *kills.Answer) { a.Lines[0].Token++ })
		}, exitRefused, "alone, question 1 at 0, token 1: it is"},
	})
}
