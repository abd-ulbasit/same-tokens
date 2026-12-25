// The rows of what is judged, and those of a run that says it is broken.

package handover

import (
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
)

func TestHonestRecords(t *testing.T) {
	for _, c := range []struct {
		where, broken string
		code          int
	}{
		{"processes", "", exitPassed}, {"pods", "", exitPassed},
		{"processes", "rule 1", exitDiffers}, {"processes", "rule 4", exitDiffers},
		{"pods", "rule 1", exitDiffers}, {"pods", "rule 4", exitDiffers},
	} {
		expect(t, smallAsked(c.where, c.broken), honestKills(c.where, c.broken), c.code, "kills: 12")
		// Without a difference none is named.
		_, text := judgeKills(small, smallAsked(c.where, c.broken), honestKills(c.where, c.broken))
		if strings.Contains(text, "first difference") != (c.code == exitDiffers) {
			t.Errorf("%s %q: %s", c.where, c.broken, text)
		}
		if c.code == exitPassed && strings.Count(text, "; no other token behind a hand-over") != 2 {
			t.Errorf("%s: %s", c.where, text)
		}
	}
}

// With the real reference files and the numbers the command asks for.
func TestHonestAtFullSize(t *testing.T) {
	for _, c := range []struct {
		model string
		asked Asked
		kills int
	}{
		{"tiny", Asked{Where: "processes", Least: 100, Places: 179, Questions: 6}, 179},
		{"", Asked{Where: "pods", Least: 100, Places: 20, Questions: 16}, 100},
	} {
		want := fullSize(t, c.model)
		made := c.asked
		made.Least = c.kills
		run := honestPlan(want, made, usual(want, c.asked.Where))
		if code, text := judgeKills(want, c.asked, run); code != exitPassed {
			t.Errorf("%s: exit %d: %s", c.asked.Where, code, text)
		}
	}
}

// cutOff ends an answer early and keeps the engines' counts true, as if it had
// stopped calculating there.
func cutOff(round, i int) func(*kills.Run) {
	return func(run *kills.Run) {
		a := &run.Kills[round-1].Answers[i]
		a.Lines = a.Lines[:len(a.Lines)-1]
		a.Problem = "the router cut the connection"
		recount(run, small)
	}
}

// judgedIn wants each change, made in an early round and in the last one, to be
// judged: exit 1 with its sentence.
func judgedIn(t *testing.T, broken string, changes []inRound) {
	t.Helper()
	for _, c := range changes {
		t.Run(c.name, func(t *testing.T) {
			for _, r := range tried {
				run := honestKills("processes", broken)
				c.do(&run.Kills[r-1])
				recount(&run, small)
				expect(t, smallAsked("processes", broken), run, exitDiffers, c.sentence(r))
			}
		})
	}
}

func TestKillsJudged(t *testing.T) {
	// In a right record no answer differs, so the first difference is this one.
	const at = "first difference: round "
	for _, r := range tried {
		for _, c := range []inRound{
			{"token", func(k *kills.Kill) { k.Answers[2].Lines[9].Token++ }, ", question {v} at 0.8, token 10: the token is"},
			{"fingerprint", func(k *kills.Kill) { k.Answers[1].Lines[11].Fingerprint = "0000000000000000" },
				", question {o} at 0, token 12: the fingerprint is"},
			{"a lost answer", func(k *kills.Kill) { k.Answers[2].Lines = k.Answers[2].Lines[:11] },
				", question {v} at 0.8: 11 lines of 12: a lost answer"},
			{"a lost answer of its own", func(k *kills.Kill) { k.Answers[3].Lines = k.Answers[3].Lines[:11] },
				", question {o} at 0.8: 11 lines of 12"},
			{"nothing came", func(k *kills.Kill) { k.Answers[3].Lines = nil }, ", question {o} at 0.8: 0 lines of 12"},
			{"one left out and one twice", func(k *kills.Kill) { k.Answers[1].Lines[5] = k.Answers[1].Lines[4] },
				", question {o} at 0: line 6 is at position"},
			{"one line too many", func(k *kills.Kill) {
				k.Answers[1].Lines = append(k.Answers[1].Lines, k.Answers[1].Lines[11])
			}, ", question {o} at 0: 13 lines of 12"},
			{"a position", func(k *kills.Kill) { k.Answers[1].Lines[11].Position++ },
				", question {o} at 0: line 12 is at position"},
		} {
			run := honestKills("processes", "")
			c.do(&run.Kills[r-1])
			recount(&run, small)
			expect(t, smallAsked("processes", ""), run, exitDiffers, at+strings.TrimPrefix(c.sentence(r), "round "))
		}
	}
}

// The first difference is named where it is, from the first line on. At one
// place the token is named before its fingerprint.
func TestKillsFirstDifference(t *testing.T) {
	const other = "0000000000000000"
	const at = "first difference: round 1, question 1 at 0.8, token "
	for _, c := range []struct {
		token, fingerprint int // the line that is changed, -1 for none
		says               string
	}{
		{0, -1, at + "1: the token is"},
		{-1, 0, at + "1: the fingerprint is"},
		{5, 0, at + "1: the fingerprint is"},
		{0, 5, at + "1: the token is"},
		{9, 9, at + "10: the token is"},
		{9, 8, at + "9: the fingerprint is"},
	} {
		run := honestKills("processes", "")
		if c.token >= 0 {
			run.Kills[0].Answers[2].Lines[c.token].Token++
		}
		if c.fingerprint >= 0 {
			run.Kills[0].Answers[2].Lines[c.fingerprint].Fingerprint = other
		}
		expect(t, smallAsked("processes", ""), run, exitDiffers, c.says)
	}
	// Also at temperature 0, a token and its fingerprint are enough.
	run := honestKills("processes", "")
	run.Kills[0].Answers[0].Lines[9].Token++
	run.Kills[0].Answers[0].Lines[9].Fingerprint = other
	expect(t, smallAsked("processes", ""), run, exitDiffers, "round 1, question 1 at 0, token 10: the token is")
}

// Where a broken version differs at the very first line.
func TestKillsBrokenFirstLine(t *testing.T) {
	const other = "0000000000000000"
	const zero = "round 1, question 1 at 0: it differs from alone at temperature 0"
	const not = "round 1, question 2 at 0.8: it was not handed over and differs from alone"
	whole(t, "rule 4", func(r *kills.Run) { r.Kills[0].Answers[0].Lines[0].Token++ }, exitRefused, zero)
	whole(t, "rule 4", func(r *kills.Run) { r.Kills[0].Answers[0].Lines[0].Fingerprint = other }, exitRefused, zero)
	whole(t, "rule 4", func(r *kills.Run) { r.Kills[0].Answers[3].Lines[0].Token++ }, exitRefused, not)
	whole(t, "rule 4", func(r *kills.Run) { r.Kills[0].Answers[3].Lines[0].Fingerprint = other }, exitRefused, not)
	// One other fingerprint is enough, also at the first line, and a token
	// that comes after it is in order.
	whole(t, "rule 1", func(r *kills.Run) {
		still(r)
		r.Kills[0].Answers[3].Lines[0].Fingerprint = other
	}, exitDiffers, "kills: 12")
	whole(t, "rule 1", func(r *kills.Run) {
		still(r)
		r.Kills[0].Answers[3].Lines[0].Fingerprint = other
		r.Kills[0].Answers[3].Lines[5].Token++
	}, exitDiffers, "kills: 12")
}

// still takes the difference out of every handed-over answer: a switch that does
// nothing.
func still(run *kills.Run) {
	broken := run.Kills[0].Broken
	for r := range run.Kills {
		k := &run.Kills[r]
		for warmth := range 2 {
			a := &k.Answers[2*warmth]
			cut := handOver(*k, *a)
			*a = killsAnswer(small, broken, a.Question, warmth, cut, k.Victim, k.Survivor)
		}
	}
}

// A wrong version must fail for its own reason: a lost answer refuses, also with
// a switch that does nothing.
func TestKillsBrokenCutOff(t *testing.T) {
	for _, broken := range []string{"rule 1", "rule 4"} {
		for _, r := range tried {
			for _, works := range []bool{true, false} {
				run := honestKills("processes", broken)
				if !works {
					still(&run)
				}
				cutOff(r, 2)(&run)
				c := inRound{says: ", question {v} at 0.8: 11 lines of 12: a lost answer"}
				expect(t, smallAsked("processes", broken), run, exitRefused, c.sentence(r))
			}
		}
	}
}

// whole changes a broken record as a whole.
func whole(t *testing.T, broken string, do func(*kills.Run), code int, says string) {
	t.Helper()
	run := honestKills("processes", broken)
	do(&run)
	expect(t, smallAsked("processes", broken), run, code, says)
}

// cutAt is the index of the survivor's first line in an answer that was handed
// over.
func cutAt(k *kills.Kill, i int) int { return handOver(*k, k.Answers[i]) }

func TestKillsBrokenRule4(t *testing.T) {
	const zero = ", question {v} at 0: it differs from alone at temperature 0"
	const late = "does not come after the first other token"
	const not = ", question {o} at 0.8: it was not handed over and differs from alone"
	checkRounds(t, "processes", "rule 4", []inRound{
		{"another token at 0", func(k *kills.Kill) { k.Answers[0].Lines[cutAt(k, 0)].Token++ }, zero},
		{"another fingerprint at 0", func(k *kills.Kill) { k.Answers[0].Lines[11].Fingerprint = "0000000000000000" }, zero},
		{"its own, a token at 0", func(k *kills.Kill) { k.Answers[1].Lines[9].Token++ },
			", question {o} at 0: it differs from alone at temperature 0"},
		{"its own, a token", func(k *kills.Kill) { k.Answers[3].Lines[9].Token++ }, not},
		{"its own, a fingerprint", func(k *kills.Kill) { k.Answers[3].Lines[9].Fingerprint = "0000000000000000" }, not},
		{"the victim's token", func(k *kills.Kill) { k.Answers[2].Lines[0].Token++ },
			", question {v} at 0.8: the first other token, 1, is the victim's"},
		{"a fingerprint before the token", func(k *kills.Kill) { k.Answers[2].Lines[0].Fingerprint = "0000000000000000" },
			", question {v} at 0.8: the first other fingerprint, 1, " + late},
		{"a fingerprint and no token", func(k *kills.Kill) {
			for i := range k.Answers[2].Lines {
				k.Answers[2].Lines[i] = said(small, k.Answers[2].Question, 1, i, k.Answers[2].Lines[i].Engine)
				k.Answers[2].Lines[i].Token++ // as rule 4 alone
			}
			k.Answers[2].Lines[11].Fingerprint = "0000000000000000"
		}, ", question {v} at 0.8: the first other fingerprint, 12, " + late},
	})
	for _, r := range tried {
		whole(t, "rule 4", func(run *kills.Run) {
			k := &run.Kills[r-1]
			k.Answers[2].Lines[cutAt(k, 2)].Fingerprint = "0000000000000000"
		}, exitRefused, late)
		// One other token is enough, and it is the survivor's first.
		whole(t, "rule 4", func(run *kills.Run) {
			still(run)
			k := &run.Kills[r-1]
			k.Answers[2].Lines[cutAt(k, 2)].Token++
		}, exitDiffers, inRound{says: ", question {v} at 0.8, token"}.sentence(r))
	}
	whole(t, "rule 4", still, exitRefused, "no token at 0.8 is another one than alone: the switch did nothing")
}

func TestKillsBrokenRule1(t *testing.T) {
	const early = "comes before the first other fingerprint"
	checkRounds(t, "processes", "rule 1", []inRound{
		{"a token before the fingerprint", func(k *kills.Kill) { k.Answers[0].Lines[0].Token++ },
			", question {v} at 0: the first other token, 1, " + early},
		{"its own, a token alone", func(k *kills.Kill) { k.Answers[3].Lines[0].Token++ },
			", question {o} at 0.8: the first other token, 1, " + early},
	})
	for _, r := range tried {
		whole(t, "rule 1", func(run *kills.Run) {
			still(run)
			run.Kills[r-1].Answers[0].Lines[9].Token++
		}, exitRefused, inRound{says: ", question {v} at 0: the first other token, 10, " + early}.sentence(r))
		// At one place the two may differ: other scores can give another token.
		whole(t, "rule 1", func(run *kills.Run) {
			k := &run.Kills[r-1]
			k.Answers[0].Lines[cutAt(k, 0)].Token++
		}, exitDiffers, "kills: 12")
		// One other fingerprint is enough, at either temperature.
		for i := range 4 {
			whole(t, "rule 1", func(run *kills.Run) {
				still(run)
				run.Kills[r-1].Answers[i].Lines[11].Fingerprint = "0000000000000000"
			}, exitDiffers, ", token 12: the fingerprint is")
		}
	}
	whole(t, "rule 1", still, exitRefused, "no fingerprint is another one than alone: the switch did nothing")
}

// With processes the state right before the kill is printed, never judged.
func TestKillsPrinted(t *testing.T) {
	run := honestKills("processes", "")
	for r, waiting := range []int{0, 1, 1, 3, -1} {
		run.Kills[r].Last.Waiting = waiting
	}
	// Three other tokens behind a hand-over at 0.8, 2, then 4, then 6 behind
	// it, one at 0, and one of another answer at 0, which has no hand-over.
	one := &run.Kills[7]
	one.Answers[0].Lines[cutAt(one, 0)+1].Token++
	for _, c := range [][2]int{{1, 2}, {2, 4}, {3, 6}} {
		k := &run.Kills[c[0]]
		k.Answers[2].Lines[cutAt(k, 2)+c[1]].Token++
	}
	run.Kills[5].Answers[1].Lines[0].Token++
	run.Kills[6].Answers[0].Lines[11].Fingerprint = "0000000000000000"
	seen, err := Judge(small, smallAsked("processes", ""), run)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"kills: 12 of processes",
		"temperature 0: 24 answers, 12 finished by another engine, 2 with other tokens, 1 with other fingerprints; " +
			"first other token 1 to 1 tokens behind the hand-over",
		"temperature 0.8: 24 answers, 12 finished by another engine, 3 with other tokens, 0 with other fingerprints; " +
			"first other token 2 to 6 tokens behind the hand-over",
		"answers lost: 0",
		"longest wait at a hand-over: 111 ms",
		"push-outs in the survivors during the rounds: 12",
		"victims with 0, 1 and 2 unfinished answers right before the kill: 1, 2, 7, and 2 with another number",
	}
	got := seen.Lines()
	if !slices.Equal(got[:len(got)-1], want) || !strings.HasPrefix(got[len(got)-1], "first difference: round 2, ") {
		t.Errorf("printed:\n%s", strings.Join(got, "\n"))
	}
}
