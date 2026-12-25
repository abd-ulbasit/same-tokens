// The rows of what is judged, and those of a run that says it is broken.

package verdict

import (
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
)

func TestKillsJudged(t *testing.T) {
	checkChanges(t, "processes", "", []killsChange{
		{"another token", func(r *kills.Run, _ KillsReference) { ans(r, 3, 2).Lines[9].Token++ }, exitDiffers,
			"first difference: round 3, question 5 at 0.8, token 10: the token is"},
		{"another fingerprint", func(r *kills.Run, _ KillsReference) {
			ans(r, 3, 1).Lines[179].Fingerprint = "0000000000000000"
		}, exitDiffers, "first difference: round 3, question 4 at 0, token 180: the fingerprint is"},
		{"a lost answer", cutOff(3, 2), exitDiffers, "first difference: round 3, question 5 at 0.8: 179 lines of 180"},
		{"a lost answer of the survivor's own", cutOff(3, 3), exitDiffers, "question 6 at 0.8: 179 lines of 180"},
		{"nothing came", func(r *kills.Run, w KillsReference) { ans(r, 3, 3).Lines = nil; recount(r, w) },
			exitDiffers, "question 6 at 0.8: 0 lines of 180"},
		{"a token twice and one left out", func(r *kills.Run, _ KillsReference) {
			a := ans(r, 3, 1)
			a.Lines[5] = a.Lines[4]
		}, exitDiffers, "question 4 at 0: line 6 is at position"},
		{"one line too many", func(r *kills.Run, w KillsReference) {
			a := ans(r, 3, 1)
			a.Lines = append(a.Lines, a.Lines[179])
			recount(r, w)
		}, exitDiffers, "question 4 at 0: 181 lines of 180"},
		{"a position", func(r *kills.Run, _ KillsReference) { ans(r, 3, 1).Lines[179].Position++ }, exitDiffers,
			"question 4 at 0: line 180 is at position"},
	})
}

// A wrong version must fail for its own reason: everything else is refused.
func TestKillsBrokenCutOff(t *testing.T) {
	for _, broken := range []string{"rule 1", "rule 4"} {
		want, a := asked(t, "processes", broken)
		// A switch that does nothing, and one answer that is cut off.
		run := honestKills(want, KillsAsked{Where: "processes", Least: 10})
		for i := range run.Kills {
			run.Kills[i].Broken, run.Kills[i].Last.Broken = broken, broken
		}
		recount(&run, want)
		cutOff(2, 0)(&run, want)
		code, text := judgeKills(want, a, run)
		says := "round 2, question 5 at 0: 179 lines of 180: a lost answer"
		if code != exitRefused || !strings.Contains(text, says) {
			t.Errorf("%s: exit %d: %s", broken, code, text)
		}
		// Also when the switch works.
		checkChanges(t, "processes", broken, []killsChange{
			{broken + " and a lost answer", cutOff(2, 2), exitRefused, "179 lines of 180: a lost answer"},
		})
	}
}

// still takes the difference out of every handed-over answer.
func still(broken string) func(*kills.Run, KillsReference) {
	return func(run *kills.Run, want KillsReference) {
		for r := range run.Kills {
			for _, i := range []int{0, 2} {
				a := &run.Kills[r].Answers[i]
				warmth := i / 2
				cut := cutOf(run.Where, want.Length, r)
				*a = killsAnswer(want, broken, a.Question, warmth, cut, run.Kills[r].Victim, run.Kills[r].Survivor)
			}
		}
	}
}

func TestKillsBrokenRule4(t *testing.T) {
	// In round 3 the victim wrote 3 tokens: index 3 is the survivor's first.
	checkChanges(t, "processes", "rule 4", []killsChange{
		{"the switch does nothing", still("rule 4"), exitRefused,
			"no token at 0.8 is another one than alone: the switch did nothing"},
		{"another token at 0", func(r *kills.Run, _ KillsReference) { ans(r, 3, 0).Lines[3].Token++ }, exitRefused,
			"round 3, question 3 at 0: another token than alone at temperature 0"},
		{"another token at 0, its own question", func(r *kills.Run, _ KillsReference) { ans(r, 3, 1).Lines[9].Token++ },
			exitRefused, "round 3, question 4 at 0: another token than alone at temperature 0"},
		{"its own answer, a token", func(r *kills.Run, _ KillsReference) { ans(r, 3, 3).Lines[9].Token++ },
			exitRefused, "round 3, question 6 at 0.8: it was not handed over and differs from alone"},
		{"its own answer, a fingerprint", func(r *kills.Run, _ KillsReference) {
			ans(r, 3, 1).Lines[9].Fingerprint = "0000000000000000"
		}, exitRefused, "round 3, question 4 at 0: it was not handed over and differs from alone"},
		{"the victim's token", func(r *kills.Run, _ KillsReference) { ans(r, 3, 2).Lines[2].Token++ }, exitRefused,
			"round 3, question 5 at 0.8: the first other token, 3, is the victim's"},
		{"one other token is enough, and it is the survivor's first", func(r *kills.Run, w KillsReference) {
			still("rule 4")(r, w)
			ans(r, 3, 2).Lines[3].Token++
		}, exitDiffers, "first difference: round 3, question 5 at 0.8, token 4"},
	})
}

func TestKillsBrokenRule1(t *testing.T) {
	checkChanges(t, "processes", "rule 1", []killsChange{
		{"the switch does nothing", still("rule 1"), exitRefused,
			"no fingerprint is another one than alone: the switch did nothing"},
		{"a token and no fingerprint", func(r *kills.Run, w KillsReference) {
			still("rule 1")(r, w)
			ans(r, 3, 0).Lines[9].Token++
		}, exitRefused, "round 3, question 3 at 0: the first other token, 10, comes before the first other fingerprint"},
		{"a token before the fingerprint", func(r *kills.Run, _ KillsReference) { ans(r, 3, 0).Lines[2].Token++ },
			exitRefused, "round 3, question 3 at 0: the first other token, 3, comes before the first other fingerprint"},
		{"its own answer, a token alone", func(r *kills.Run, _ KillsReference) { ans(r, 3, 3).Lines[0].Token++ },
			exitRefused, "round 3, question 6 at 0.8: the first other token, 1, comes before"},
		// At one place the two may differ: other scores can give another token.
		{"at the same place", func(r *kills.Run, _ KillsReference) { ans(r, 3, 0).Lines[3].Token++ }, exitDiffers,
			"first difference: round 1"},
		{"one other fingerprint is enough", func(r *kills.Run, w KillsReference) {
			still("rule 1")(r, w)
			ans(r, 3, 1).Lines[179].Fingerprint = "0000000000000000"
		}, exitDiffers, "first difference: round 3, question 4 at 0, token 180"},
	})
}

// With processes the state right before the kill is printed, never judged.
func TestKillsProcessesLastIsPrinted(t *testing.T) {
	want, a := asked(t, "processes", "")
	run := honestKills(want, a)
	run.Kills[0].Last.Waiting, run.Kills[1].Last.Waiting, run.Kills[2].Last.Waiting = 0, 1, 1
	run.Kills[3].Last.Waiting = 3
	ans(&run, 3, 2).Lines[9].Token++
	ans(&run, 4, 2).Lines[cutOf("processes", 180, 3)+5].Fingerprint = "0000000000000000"
	seen, err := Kills(want, a, run)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(seen.Lines(), "\n")
	for _, line := range []string{
		"kills: 100 of processes",
		"temperature 0: 200 answers, 100 finished by another engine, 0 with other tokens, 0 with other fingerprints; " +
			"no other token behind a hand-over",
		"temperature 0.8: 200 answers, 100 finished by another engine, 1 with other tokens, 1 with other fingerprints; " +
			"first other token 6 to 6 tokens behind the hand-over",
		"answers lost: 0",
		"longest wait at a hand-over: 199 ms",
		"push-outs in the survivors during the rounds: 100",
		"victims with 0, 1 and 2 unfinished answers right before the kill: 1, 2, 96, and 1 with another number",
		"first difference: round 3, question 5 at 0.8, token 10",
	} {
		if !strings.Contains(got, line) {
			t.Errorf("no line %q in:\n%s", line, got)
		}
	}
}
