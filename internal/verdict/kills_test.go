// One test for each row of the two tables of rules in
// docs/milestones/4-interfaces.md: an honest record with one thing changed must
// be refused (exit code 2) or judged not the same (1), with its own sentence.

package verdict

import (
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
)

// The exit codes of the command, which these tests speak in.
const (
	exitPassed, exitDiffers, exitRefused = 0, 1, 2
)

func judgeKills(want KillsReference, asked KillsAsked, run kills.Run) (int, string) {
	seen, err := Kills(want, asked, run)
	switch {
	case err != nil:
		return exitRefused, err.Error()
	case !seen.Passed():
		return exitDiffers, strings.Join(seen.Lines(), "\n")
	}
	return exitPassed, strings.Join(seen.Lines(), "\n")
}

func TestHonestRecords(t *testing.T) {
	for _, c := range []struct {
		where, broken string
		code          int
	}{
		{"processes", "", exitPassed}, {"pods", "", exitPassed},
		{"processes", "rule 1", exitDiffers}, {"processes", "rule 4", exitDiffers},
		{"pods", "rule 1", exitDiffers}, {"pods", "rule 4", exitDiffers},
	} {
		want, a := asked(t, c.where, c.broken)
		if code, text := judgeKills(want, a, honestKills(want, a)); code != c.code {
			t.Errorf("%s %q: exit %d, want %d: %s", c.where, c.broken, code, c.code, text)
		}
	}
}

// change is one step away from an honest record.
type killsChange struct {
	name string
	do   func(run *kills.Run, want KillsReference)
	code int
	says string
}

func checkChanges(t *testing.T, where, broken string, changes []killsChange) {
	t.Helper()
	want, a := asked(t, where, broken)
	for _, c := range changes {
		t.Run(c.name, func(t *testing.T) {
			run := honestKills(want, a)
			c.do(&run, want)
			code, text := judgeKills(want, a, run)
			if code != c.code || !strings.Contains(text, c.says) {
				t.Errorf("exit %d: %s\nwant exit %d and %q", code, text, c.code, c.says)
			}
		})
	}
}

// The answers of a round: 0 and 2 are handed over, at temperature 0 and 0.8; 1
// and 3 are the survivor's own.
func ans(run *kills.Run, round, i int) *kills.Answer { return &run.Kills[round-1].Answers[i] }

// both changes the same line of the two engines' lists of alone.
func both(run *kills.Run, i int, do func(a *kills.Answer)) {
	do(&run.Alone[0][i])
	do(&run.Alone[1][i])
}

func engines(a *kills.Answer, from, to int, engine string) {
	for i := from; i < to; i++ {
		a.Lines[i].Engine = engine
	}
}

// cutOff ends an answer early and keeps the survivor's counts true, as if it
// had stopped calculating there.
func cutOff(round, i int) func(*kills.Run, KillsReference) {
	return func(run *kills.Run, want KillsReference) {
		a := ans(run, round, i)
		a.Lines = a.Lines[:len(a.Lines)-1]
		a.Problem = "the router cut the connection"
		recount(run, want)
	}
}

func TestKillsRefusedRun(t *testing.T) {
	checkChanges(t, "processes", "", []killsChange{
		{"where is pods", func(r *kills.Run, _ KillsReference) { r.Where = "pods" }, exitRefused,
			`the record is of "pods", asked for "processes"`},
		{"99 kills", func(r *kills.Run, _ KillsReference) { r.Kills = r.Kills[:99] }, exitRefused,
			"99 kills, want 100 or more"},
		{"answers of another length", func(r *kills.Run, _ KillsReference) { r.Length = 179 }, exitRefused,
			"answers of 179 tokens, want 180"},
		{"conditions differ", func(r *kills.Run, _ KillsReference) { r.Kills[2].Conditions[1] += " x" }, exitRefused,
			"round 3: the two engines ran under other conditions"},
		{"no conditions", func(r *kills.Run, _ KillsReference) { r.Kills[2].Conditions = [2]string{} }, exitRefused,
			"round 3: no conditions"},
		{"says broken", func(r *kills.Run, _ KillsReference) { r.Kills[2].Broken = "rule 1" }, exitRefused,
			`round 3: broken is "rule 1", asked for ""`},
		{"victim says broken", func(r *kills.Run, _ KillsReference) { r.Kills[2].Last.Broken = "rule 4" }, exitRefused,
			`round 3: broken is "rule 4", asked for ""`},
		{"survivor says broken before", func(r *kills.Run, _ KillsReference) { r.Kills[2].Before.Broken = "rule 4" },
			exitRefused, `round 3: broken is "rule 4", asked for ""`},
		{"survivor says broken after", func(r *kills.Run, _ KillsReference) { r.Kills[2].After.Broken = "rule 4" },
			exitRefused, `round 3: broken is "rule 4", asked for ""`},
	})
	checkChanges(t, "processes", "rule 1", []killsChange{
		{"9 kills", func(r *kills.Run, _ KillsReference) { r.Kills = r.Kills[:9] }, exitRefused,
			"9 kills, want 10 or more"},
		{"says nothing is broken", func(r *kills.Run, _ KillsReference) { r.Kills[2].Broken = "" }, exitRefused,
			`round 3: broken is "", asked for "rule 1"`},
		{"one of two", func(r *kills.Run, _ KillsReference) { r.Kills[0].Broken = "rule 1, one of two" }, exitRefused,
			`round 1: broken is "rule 1, one of two"`},
	})
}

func TestKillsRefusedAlone(t *testing.T) {
	checkChanges(t, "processes", "", []killsChange{
		{"two marks in one list", func(r *kills.Run, _ KillsReference) { r.Alone[0][3].Lines[5].Engine = "E1" },
			exitRefused, `alone, engine 1: lines of two engines, "E0" and "E1"`},
		{"one engine asked twice", func(r *kills.Run, _ KillsReference) {
			for i := range r.Alone[1] {
				engines(&r.Alone[1][i], 0, 180, "E0")
			}
		}, exitRefused, `alone: both lists are of engine "E0"`},
		{"not the engines of the first kill", func(r *kills.Run, _ KillsReference) {
			for i := range r.Alone[1] {
				engines(&r.Alone[1][i], 0, 180, "E9")
			}
		}, exitRefused, `alone: the engines are "E0" and "E9", the first kill's are "E0" and "E1"`},
		{"an answer missing", func(r *kills.Run, _ KillsReference) { r.Alone[0] = r.Alone[0][1:] },
			exitRefused, "alone, engine 1: 11 answers, want 12"},
		{"a question twice", func(r *kills.Run, _ KillsReference) { r.Alone[1][1] = r.Alone[1][0] },
			exitRefused, "alone, engine 2: question 1 at 0 is there twice"},
		{"no lines", func(r *kills.Run, _ KillsReference) { both(r, 0, func(a *kills.Answer) { a.Lines = nil }) },
			exitRefused, "alone, engine 1: question 1 at 0: 0 lines of 180"},
		{"short", func(r *kills.Run, _ KillsReference) { r.Alone[1][2].Lines = r.Alone[1][2].Lines[:179] },
			exitRefused, "alone, engine 2: question 2 at 0: 179 lines of 180"},
		{"stopped early", func(r *kills.Run, _ KillsReference) { r.Alone[1][2].Problem = "eof" },
			exitRefused, `alone, engine 2: question 2 at 0: it says "eof"`},
		{"a position", func(r *kills.Run, _ KillsReference) { r.Alone[0][2].Lines[4].Position++ },
			exitRefused, "alone, engine 1: question 2 at 0: line 5 is at position"},
		{"no fingerprint", func(r *kills.Run, _ KillsReference) { r.Alone[0][2].Lines[4].Fingerprint = "" },
			exitRefused, `alone, engine 1: question 2 at 0: the fingerprint "" at token 5`},
		{"another seed", func(r *kills.Run, _ KillsReference) { r.Alone[0][3].Seed++ },
			exitRefused, "alone, engine 1: question 2 at 0.8: asked with seed"},
		{"no such question", func(r *kills.Run, _ KillsReference) { r.Alone[0][3].Question = 7 },
			exitRefused, "alone, engine 1: question 7, the reference has 6"},
		{"question 0", func(r *kills.Run, _ KillsReference) { r.Alone[0][3].Question = 0 },
			exitRefused, "alone, engine 1: question 0, the reference has 6"},
		{"another temperature", func(r *kills.Run, _ KillsReference) { r.Alone[0][3].Temperature = 0.7 },
			exitRefused, "alone, engine 1: question 2 at temperature 0.7, want 0 or 0.8"},
		{"engines differ in a token", func(r *kills.Run, _ KillsReference) { r.Alone[1][2].Lines[100].Token++ },
			exitRefused, "alone, question 2 at 0, token 101: the two engines differ"},
		{"engines differ in a fingerprint", func(r *kills.Run, _ KillsReference) {
			r.Alone[1][3].Lines[179].Fingerprint = "0000000000000000"
		}, exitRefused, "alone, question 2 at 0.8, token 180: the two engines differ"},
		{"not the library's at 0", func(r *kills.Run, _ KillsReference) {
			both(r, 0, func(a *kills.Answer) { a.Lines[0].Token++ })
		}, exitRefused, "alone, question 1 at 0, token 1: it is"},
		{"not the library's at 0.8, its last token", func(r *kills.Run, _ KillsReference) {
			both(r, 11, func(a *kills.Answer) { a.Lines[23].Token++ })
		}, exitRefused, "alone, question 6 at 0.8, token 24: it is"},
		// Past the reference's 24 tokens the library says nothing: the answers of
		// the kills are then not those of alone.
		{"behind the library's tokens", func(r *kills.Run, _ KillsReference) {
			both(r, 0, func(a *kills.Answer) { a.Lines[24].Token++ })
		}, exitDiffers, "first difference: round 1, question 1 at 0, token 25"},
	})
	checkChanges(t, "processes", "rule 1", []killsChange{
		{"rule 1 and not the library's at 0.8", func(r *kills.Run, _ KillsReference) {
			both(r, 1, func(a *kills.Answer) { a.Lines[0].Token++ })
		}, exitRefused, "alone, question 1 at 0.8, token 1: it is"},
	})
	checkChanges(t, "processes", "rule 4", []killsChange{
		{"rule 4 and not the library's at 0", func(r *kills.Run, _ KillsReference) {
			both(r, 0, func(a *kills.Answer) { a.Lines[0].Token++ })
		}, exitRefused, "alone, question 1 at 0, token 1: it is"},
	})
}

func TestKillsRefusedEnd(t *testing.T) {
	checkChanges(t, "processes", "", []killsChange{
		{"signal 15", func(r *kills.Run, _ KillsReference) { r.Kills[1].Signal = 15 }, exitRefused,
			"round 2: the engine ended by signal 15, want 9"},
	})
	pod := func(words string) func(*kills.Run, KillsReference) {
		return func(r *kills.Run, _ KillsReference) { r.Kills[1].Pod = words }
	}
	const says = "round 2: the Pod did not end by signal 9"
	checkChanges(t, "pods", "", []killsChange{
		{"processes given as Pods", func(r *kills.Run, _ KillsReference) {
			for i := range r.Kills {
				r.Kills[i].Pod, r.Kills[i].Signal = "", 9
			}
		}, exitRefused, `round 1: the Pod did not end by signal 9: the kubelet says ""`},
		{"a record of processes", func(r *kills.Run, _ KillsReference) { r.Where = "processes" }, exitRefused,
			`the record is of "processes", asked for "pods"`},
		{"phase", pod("u Succeeded 137 Error 0"), exitRefused, says},
		{"a polite end", pod("u Failed 143 Error 0"), exitRefused, says},
		{"exit code 2", pod("u Failed 2 Error 0"), exitRefused, says},
		{"out of memory", pod("u Failed 137 OOMKilled 0"), exitRefused, says},
		{"restarted", pod("u Failed 137 Error 1"), exitRefused, says},
		{"no uid", pod(" Failed 137 Error 0"), exitRefused, says},
		{"one word more", pod("u Failed 137 Error 0 x"), exitRefused, says},
		{"one answer finished", func(r *kills.Run, _ KillsReference) { r.Kills[1].Last.Waiting = 1 }, exitRefused,
			"round 2: right before the kill the victim had 1 unfinished answers, want 2"},
		{"three unfinished", func(r *kills.Run, _ KillsReference) { r.Kills[1].Last.Waiting = 3 }, exitRefused,
			"round 2: right before the kill the victim had 3 unfinished answers, want 2"},
		{"the state of another", func(r *kills.Run, _ KillsReference) { r.Kills[1].Last.Engine = r.Kills[1].Survivor },
			exitRefused, `round 2: the state right before the kill is of engine "E2", the victim is "E1"`},
	})
}

func TestKillsRefusedMarks(t *testing.T) {
	checkChanges(t, "processes", "", []killsChange{
		{"a third mark", func(r *kills.Run, w KillsReference) { ans(r, 3, 1).Lines[7].Engine = "E9"; recount(r, w) },
			exitRefused, `round 3, question 4 at 0: a line of engine "E9"`},
		{"first the survivor, then the victim", func(r *kills.Run, w KillsReference) {
			engines(ans(r, 3, 0), 0, 3, "E3")
			engines(ans(r, 3, 0), 3, 180, "E2")
			recount(r, w)
		}, exitRefused, "round 3, question 3 at 0: the survivor wrote and then the victim"},
		{"one answer of the victim", func(r *kills.Run, w KillsReference) {
			engines(ans(r, 3, 0), 0, 180, "E3")
			recount(r, w)
		}, exitRefused, "round 3: the victim wrote for 1 answers, want 2"},
		{"three of the victim", func(r *kills.Run, w KillsReference) {
			engines(ans(r, 3, 1), 0, 3, "E2")
			recount(r, w)
		}, exitRefused, "round 3: the victim wrote for 3 answers, want 2"},
		{"both at 0", func(r *kills.Run, w KillsReference) {
			*ans(r, 3, 2) = *ans(r, 3, 0)
			recount(r, w)
		}, exitRefused, "round 3: the victim wrote for two answers at 0, want one at 0 and one at 0.8"},
		{"finished before the kill", func(r *kills.Run, w KillsReference) {
			engines(ans(r, 3, 2), 0, 180, "E2")
			recount(r, w)
		}, exitRefused, "round 3, question 5 at 0.8: the victim wrote for it and the survivor did not"},
		{"a mark comes back", func(r *kills.Run, _ KillsReference) { r.Kills[4].Victim = "E0" }, exitRefused,
			`round 5: engine "E0" was killed before`},
		{"a mark comes back as survivor", func(r *kills.Run, _ KillsReference) { r.Kills[4].Survivor = "E0" },
			exitRefused, `round 5: engine "E0" was killed before`},
		{"two engines with one mark", func(r *kills.Run, _ KillsReference) { r.Kills[4].Survivor = "E4" },
			exitRefused, `round 5: the victim and the survivor are both "E4"`},
		{"the next is the dead one", func(r *kills.Run, _ KillsReference) { r.Kills[4].Next = "E4" }, exitRefused,
			`round 5: the engine that took the victim's place has the mark "E4"`},
		{"the next is the survivor", func(r *kills.Run, _ KillsReference) { r.Kills[4].Next = "E5" }, exitRefused,
			`round 5: the engine that took the victim's place has the mark "E5"`},
		{"the next is an old one", func(r *kills.Run, _ KillsReference) { r.Kills[4].Next = "E0" }, exitRefused,
			`round 5: the engine that took the victim's place has the mark "E0"`},
		{"no next", func(r *kills.Run, _ KillsReference) { r.Kills[4].Next = "" }, exitRefused,
			`round 5: the engine that took the victim's place has the mark ""`},
		{"read one more", func(r *kills.Run, _ KillsReference) { r.Kills[4].After.Read++ }, exitRefused,
			"round 5: the survivor's read grew by"},
		{"read one less", func(r *kills.Run, _ KillsReference) { r.Kills[4].After.Read-- }, exitRefused,
			"round 5: the survivor's read grew by"},
		{"written one more", func(r *kills.Run, _ KillsReference) { r.Kills[4].After.Written++ }, exitRefused,
			"round 5: the survivor's written grew by"},
		{"written one less", func(r *kills.Run, _ KillsReference) { r.Kills[4].After.Written-- }, exitRefused,
			"round 5: the survivor's written grew by"},
		{"state before of another", func(r *kills.Run, _ KillsReference) { r.Kills[4].Before.Engine = "E4" },
			exitRefused, `round 5: the states before and after the round are of "E4" and "E5", the survivor is "E5"`},
		{"state after of another", func(r *kills.Run, _ KillsReference) { r.Kills[4].After.Engine = "E4" },
			exitRefused, `round 5: the states before and after the round are of "E5" and "E4"`},
		{"no such question", func(r *kills.Run, _ KillsReference) { ans(r, 2, 0).Question = 7 }, exitRefused,
			"round 2: question 7, the reference has 6"},
		{"another temperature", func(r *kills.Run, _ KillsReference) { ans(r, 2, 0).Temperature = 1 }, exitRefused,
			"round 2: question 5 at temperature 1"},
		{"another seed", func(r *kills.Run, _ KillsReference) { ans(r, 2, 2).Seed++ }, exitRefused,
			"round 2: question 1 at 0.8: asked with seed"},
		{"no fingerprint", func(r *kills.Run, _ KillsReference) { ans(r, 2, 2).Lines[0].Fingerprint = "abc" },
			exitRefused, `round 2: question 1 at 0.8: the fingerprint "abc" at token 1`},
		{"complete and stopped early", func(r *kills.Run, _ KillsReference) { ans(r, 2, 2).Problem = "eof" },
			exitRefused, `round 2, question 1 at 0.8: all its lines are there and it says "eof"`},
	})
}
