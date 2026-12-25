// One test for each row of "Rules of the judge" of
// docs/milestones/4-interfaces.md that refuses a round or the run: an honest
// record with one thing changed must be refused (exit code 2) with its own
// sentence. A change to a round is made in an early one and in the last one.

package handover

import (
	"fmt"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// The exit codes of the command, which these tests speak in.
const (
	exitPassed, exitDiffers, exitRefused = 0, 1, 2
)

func judgeKills(want verdict.KillsReference, asked Asked, run kills.Run) (int, string) {
	seen, err := Judge(want, asked, run)
	switch {
	case err != nil:
		return exitRefused, err.Error()
	case !seen.Passed():
		return exitDiffers, strings.Join(seen.Lines(), "\n")
	}
	return exitPassed, strings.Join(seen.Lines(), "\n")
}

func expect(t *testing.T, asked Asked, run kills.Run, code int, says string) {
	t.Helper()
	got, text := judgeKills(small, asked, run)
	if got != code || !strings.Contains(text, says) {
		t.Errorf("exit %d: %s\nwant exit %d and %q", got, text, code, says)
	}
}

// change is one step away from an honest record.
type change struct {
	name string
	do   func(run *kills.Run)
	code int
	says string
}

func checkChanges(t *testing.T, where, broken string, changes []change) {
	t.Helper()
	for _, c := range changes {
		t.Run(c.name, func(t *testing.T) {
			run := honestKills(where, broken)
			c.do(&run)
			expect(t, smallAsked(where, broken), run, c.code, c.says)
		})
	}
}

// inRound is one step away from an honest round. In says, {v} is the question
// that was handed over and {o} the survivor's own.
type inRound struct {
	name string
	do   func(k *kills.Kill)
	says string
}

// Rounds 2 and 10 kill the survivor of the round before, rounds 3 and 12 the new
// engine. 12 is the last. In each the survivor wrote two lines or more.
var tried = []int{2, 3, 10, 12}

func (c inRound) sentence(round int) string {
	says := strings.ReplaceAll(c.says, "{v}", fmt.Sprint(1+(round-1)%4))
	says = strings.ReplaceAll(says, "{o}", fmt.Sprint(1+round%4))
	return fmt.Sprintf("round %d%s", round, says)
}

// checkRounds wants each change refused, in every round of tried.
func checkRounds(t *testing.T, where, broken string, changes []inRound) {
	t.Helper()
	for _, c := range changes {
		t.Run(c.name, func(t *testing.T) {
			for _, r := range tried {
				run := honestKills(where, broken)
				c.do(&run.Kills[r-1])
				expect(t, smallAsked(where, broken), run, exitRefused, c.sentence(r))
			}
		})
	}
}

// engines gives lines from up to another engine's mark. The wait goes too, or an
// answer without a hand-over would be refused for that.
func engines(a *kills.Answer, from, to int, engine string) {
	a.Wait = 0
	for i := from; i < to; i++ {
		a.Lines[i].Engine = engine
	}
}

// victimLines is how many lines of the victim arrived, of both its answers.
func victimLines(k *kills.Kill) int {
	n := 0
	for _, a := range k.Answers {
		for _, line := range a.Lines {
			if line.Engine == k.Victim {
				n++
			}
		}
	}
	return n
}

// written sets how much the victim's count of written tokens grew.
func written(k *kills.Kill, growth func(lines int) int) {
	lines := victimLines(k)
	k.Last.Written += growth(lines) - min(lines+3, 24)
}

func TestKillsRefusedRun(t *testing.T) {
	checkChanges(t, "processes", "", []change{
		{"where is pods", func(r *kills.Run) { r.Where = "pods" }, exitRefused,
			`the record is of "pods", asked for "processes"`},
		{"one kill too few", func(r *kills.Run) { r.Kills = r.Kills[:11] }, exitRefused, "11 kills, want 12 or more"},
		{"answers of another length", func(r *kills.Run) { r.Length = 11 }, exitRefused, "answers of 11 tokens, want 12"},
		{"no conditions", func(r *kills.Run) { r.Kills[0].Conditions[0] = "" }, exitRefused, "round 1: no conditions"},
		{"other conditions in the first round", func(r *kills.Run) { r.Kills[0].After.Conditions = "x" }, exitRefused,
			`round 1: other conditions, "x"`},
	})
	checkChanges(t, "processes", "rule 1", []change{
		{"too few kills", func(r *kills.Run) { r.Kills = r.Kills[:11] }, exitRefused, "11 kills, want 12 or more"},
	})
}

func TestKillsRefusedBuild(t *testing.T) {
	const other = `: other conditions, "x", the run began with "` + conditions + `"`
	const says4 = `: broken is "rule 4", asked for ""`
	checkRounds(t, "processes", "", []inRound{
		{"the first engine", func(k *kills.Kill) { k.Conditions[0] = "x" }, other},
		{"the second engine", func(k *kills.Kill) { k.Conditions[1] = "x" }, other},
		{"the victim's state", func(k *kills.Kill) { k.Last.Conditions = "x" }, other},
		{"the state before", func(k *kills.Kill) { k.Before.Conditions = "x" }, other},
		{"the state after", func(k *kills.Kill) { k.After.Conditions = "x" }, other},
		{"a whole round of another build", func(k *kills.Kill) {
			k.Conditions = [2]string{"x", "x"}
			k.Last.Conditions, k.Before.Conditions, k.After.Conditions = "x", "x", "x"
		}, other},
		{"says broken", func(k *kills.Kill) { k.Broken = "rule 4" }, says4},
		{"the victim says broken", func(k *kills.Kill) { k.Last.Broken = "rule 4" }, says4},
		{"the survivor says broken before", func(k *kills.Kill) { k.Before.Broken = "rule 4" }, says4},
		{"the survivor says broken after", func(k *kills.Kill) { k.After.Broken = "rule 4" }, says4},
	})
	checkRounds(t, "processes", "rule 1", []inRound{
		{"says nothing is broken", func(k *kills.Kill) { k.Broken = "" }, `: broken is "", asked for "rule 1"`},
		{"one of two", func(k *kills.Kill) { k.Broken = "rule 1, one of two" }, `: broken is "rule 1, one of two"`},
	})
}

func TestKillsRefusedEnd(t *testing.T) {
	checkRounds(t, "processes", "", []inRound{
		{"signal 15", func(k *kills.Kill) { k.Signal = 15 }, ": the engine ended by signal 15, want 9"},
	})
	pod := func(words string) func(*kills.Kill) { return func(k *kills.Kill) { k.Pod = words } }
	const says = ": the Pod did not end by signal 9"
	checkRounds(t, "pods", "", []inRound{
		{"processes given as Pods", func(k *kills.Kill) { k.Pod, k.Signal = "", 9 }, says + `: the kubelet says ""`},
		{"phase", pod("u Succeeded 137 Error 0"), says},
		{"a polite end", pod("u Failed 143 Error 0"), says},
		{"exit code 2", pod("u Failed 2 Error 0"), says},
		{"out of memory", pod("u Failed 137 OOMKilled 0"), says},
		{"restarted", pod("u Failed 137 Error 1"), says},
		{"no uid", pod(" Failed 137 Error 0"), says},
		{"one word more", pod("u Failed 137 Error 0 x"), says},
		{"a uid twice", pod("u0 Failed 137 Error 0"), `: the Pod "u0" was killed before`},
		{"one answer finished", func(k *kills.Kill) { k.Last.Waiting = 1 },
			": right before the kill the victim had 1 unfinished answers, want 2"},
		{"three unfinished", func(k *kills.Kill) { k.Last.Waiting = 3 },
			": right before the kill the victim had 3 unfinished answers, want 2"},
		{"the state of another", func(k *kills.Kill) { k.Last.Engine = k.Survivor },
			": the state right before the kill is of engine"},
	})
}

func TestKillsRefusedMarks(t *testing.T) {
	const next = ": the engine that took the victim's place has the mark "
	checkRounds(t, "processes", "", []inRound{
		{"no victim", func(k *kills.Kill) { k.Victim = "" }, ": the victim or the survivor has no mark"},
		{"no survivor", func(k *kills.Kill) { k.Survivor = "" }, ": the victim or the survivor has no mark"},
		{"a mark comes back", func(k *kills.Kill) { k.Victim = "E0" }, `: engine "E0" was killed before`},
		{"a mark comes back as survivor", func(k *kills.Kill) { k.Survivor = "E0" }, `: engine "E0" was killed before`},
		{"two engines with one mark", func(k *kills.Kill) { k.Survivor = k.Victim }, ": the victim and the survivor are both"},
		{"no next", func(k *kills.Kill) { k.Next = "" }, next + `""`},
		{"the next is the dead one", func(k *kills.Kill) { k.Next = k.Victim }, next},
		{"the next is the survivor", func(k *kills.Kill) { k.Next = k.Survivor }, next},
		{"the next is an old one", func(k *kills.Kill) { k.Next = "E0" }, next + `"E0"`},
		{"not the engines that were left", func(k *kills.Kill) {
			for i := range k.Answers {
				for j := range k.Answers[i].Lines {
					if k.Answers[i].Lines[j].Engine == k.Survivor {
						k.Answers[i].Lines[j].Engine = "Z"
					}
				}
			}
			k.Survivor, k.Before.Engine, k.After.Engine = "Z", "Z", "Z"
		}, ": the engines are"},
		{"a third mark", func(k *kills.Kill) { k.Answers[1].Lines[7].Engine = "Z" },
			`, question {o} at 0: a line of engine "Z"`},
		{"a line without a mark", func(k *kills.Kill) { k.Answers[1].Lines[0].Engine = "" },
			": question {o} at 0: token 1 is of an engine without a mark"},
		{"first the survivor, then the victim", func(k *kills.Kill) {
			engines(&k.Answers[0], 0, 1, k.Survivor)
			engines(&k.Answers[0], 1, 12, k.Victim)
		}, ", question {v} at 0: the survivor wrote and then the victim"},
		{"one answer of the victim", func(k *kills.Kill) { engines(&k.Answers[0], 0, 12, k.Survivor) },
			": the victim wrote for 1 answers, want 2"},
		{"three of the victim", func(k *kills.Kill) { engines(&k.Answers[1], 0, 3, k.Victim) },
			": the victim wrote for 3 answers, want 2"},
		{"both at 0", func(k *kills.Kill) { k.Answers[2] = k.Answers[0] },
			": the victim wrote for two answers at 0, want one at 0 and one at 0.8"},
		{"both of its own at 0", func(k *kills.Kill) { k.Answers[3] = k.Answers[1] },
			": the survivor's own two answers are at 0, want one at 0 and one at 0.8"},
		{"both of its own at 0.8", func(k *kills.Kill) { k.Answers[1] = k.Answers[3] },
			": the survivor's own two answers are at 0.8"},
		{"finished before the kill", func(k *kills.Kill) { engines(&k.Answers[2], 0, 12, k.Victim) },
			", question {v} at 0.8: the victim wrote for it and the survivor did not"},
	})
}

func TestKillsRefusedAnswers(t *testing.T) {
	checkRounds(t, "processes", "", []inRound{
		{"no such question", func(k *kills.Kill) { k.Answers[0].Question = 5 }, ": question 5, the reference has 4"},
		{"another temperature", func(k *kills.Kill) { k.Answers[0].Temperature = 1 }, ": question {v} at temperature 1"},
		{"another seed", func(k *kills.Kill) { k.Answers[2].Seed++ }, ": question {v} at 0.8: asked with seed"},
		{"a short fingerprint", func(k *kills.Kill) { k.Answers[2].Lines[0].Fingerprint = "abc" },
			`: question {v} at 0.8: the fingerprint "abc" at token 1`},
		{"a fingerprint in capitals", func(k *kills.Kill) { k.Answers[2].Lines[0].Fingerprint = "0123456789ABCDEF" },
			`: question {v} at 0.8: the fingerprint "0123456789ABCDEF" at token 1`},
		{"complete and stopped early", func(k *kills.Kill) { k.Answers[2].Problem = "eof" },
			`, question {v} at 0.8: all its lines are there and it says "eof"`},
		{"a negative wait", func(k *kills.Kill) { k.Answers[0].Wait = -1 }, ", question {v} at 0: a wait of -1 ms"},
		{"a wait without a hand-over", func(k *kills.Kill) { k.Answers[1].Wait = 5 },
			", question {o} at 0: a wait of 5 ms without a hand-over"},
	})
}

func TestKillsRefusedCounts(t *testing.T) {
	const states = ": the states before and after the round are of"
	const between = ": before the round the survivor's questions, read and written are"
	checkRounds(t, "processes", "", []inRound{
		{"state before of another", func(k *kills.Kill) { k.Before.Engine = "Z" }, states},
		{"no state before", func(k *kills.Kill) { k.Before.Engine = "" }, states},
		{"state after of another", func(k *kills.Kill) { k.After.Engine = "Z" }, states},
		// The survivor did other work between the rounds: before and after agree.
		{"a question between rounds", func(k *kills.Kill) { k.Before.Questions++; k.After.Questions++ }, between},
		{"a token read between rounds", func(k *kills.Kill) { k.Before.Read++; k.After.Read++ }, between},
		{"a token written between rounds", func(k *kills.Kill) { k.Before.Written++; k.After.Written++ }, between},
		{"its questions asked twice", func(k *kills.Kill) { k.After.Questions++ },
			": the survivor's questions grew by 5, the marks say 4"},
		{"one question of the survivor less", func(k *kills.Kill) { k.After.Questions-- },
			": the survivor's questions grew by 3, the marks say 4"},
		{"the victim's question asked twice", func(k *kills.Kill) { k.Last.Questions++ },
			": the victim's questions grew by 3, want 2"},
		{"read one more", func(k *kills.Kill) { k.After.Read++ }, ": the survivor's read grew by"},
		{"read one less", func(k *kills.Kill) { k.After.Read-- }, ": the survivor's read grew by"},
		{"written one more", func(k *kills.Kill) { k.After.Written++ }, ": the survivor's written grew by"},
		{"written one less", func(k *kills.Kill) { k.After.Written-- }, ": the survivor's written grew by"},
		{"the victim's state is another's", func(k *kills.Kill) { k.Last.Engine = k.Survivor },
			": the state right before the kill is of engine"},
		{"one question more", func(k *kills.Kill) { k.Last.Questions++ }, ": the victim's questions grew by 3, want 2"},
		{"one question less", func(k *kills.Kill) { k.Last.Questions-- }, ": the victim's questions grew by 1, want 2"},
		{"the victim read more", func(k *kills.Kill) { k.Last.Read++ }, ": the victim's read grew by"},
		{"the victim read less", func(k *kills.Kill) { k.Last.Read-- }, ": the victim's read grew by"},
		{"written less than arrived", func(k *kills.Kill) { written(k, func(n int) int { return n - 1 }) },
			": the victim's written grew by"},
		{"written more than two answers", func(k *kills.Kill) { written(k, func(int) int { return 25 }) },
			": the victim's written grew by 25, want from"},
	})
	whole := honestKills("processes", "")
	written(&whole.Kills[0], func(int) int { return 25 })
	expect(t, smallAsked("processes", ""), whole, exitRefused,
		"round 1: the victim's written grew by 25, want from 2 to 24")
	// What the victim wrote can be all that arrived, or both answers whole.
	for _, r := range tried {
		for _, growth := range []func(int) int{func(n int) int { return n }, func(int) int { return 24 }} {
			run := honestKills("processes", "")
			written(&run.Kills[r-1], growth)
			// The next round's counts stand on the survivor's, not on these.
			expect(t, smallAsked("processes", ""), run, exitPassed, "kills: 12 of processes")
		}
	}
}

// since takes the survivor's counts as if it had started anew, or had the counts
// of another engine: before and after move together.
func since(k *kills.Kill, questions, read, written int) {
	for _, s := range []*wire.State{&k.Before, &k.After} {
		s.Questions, s.Read, s.Written = s.Questions+questions, s.Read+read, s.Written+written
	}
}

// Before must be what was last known: after alone for the first survivor, zero
// for a new engine, and the state after the round before for a survivor.
func TestKillsRefusedBefore(t *testing.T) {
	const says = ": before the round the survivor's questions, read and written are "
	checkChanges(t, "processes", "", []change{
		{"the first survivor from zero", func(r *kills.Run) {
			b := r.Kills[0].Before
			since(&r.Kills[0], -b.Questions, -b.Read, -b.Written)
		}, exitRefused, "round 1" + says + "[0 0 0], last known [8 20 96]"},
		{"a new survivor with old counts", func(r *kills.Run) { since(&r.Kills[1], 8, 20, 96) }, exitRefused,
			"round 2" + says + "[8 20 96], last known [0 0 0]"},
		{"a survivor that did other work", func(r *kills.Run) { since(&r.Kills[2], 1, 3, 12) }, exitRefused,
			"round 3" + says},
	})
}

// Alone is a measure only when one question was asked at a time. An honest
// record has the fewest steps that this allows, so one step less is too few.
func TestKillsRefusedAloneTogether(t *testing.T) {
	survivor := change{"the survivor", func(r *kills.Run) { r.Kills[0].Before.Steps-- }, exitRefused,
		"round 1: the survivor wrote the 96 tokens of alone in 95 steps: it was not asked one at a time"}
	// It wrote 5 tokens since with processes and with Pods: 3 steps or more.
	victim := change{"the victim", func(r *kills.Run) { r.Kills[0].Last.Steps-- }, exitRefused,
		"round 1: the victim made 98 steps, at least 99 if alone was asked one at a time"}
	// 6 tokens can be written in the same 3 steps.
	even := change{"an even number since", func(r *kills.Run) { r.Kills[0].Last.Written++ }, exitPassed, "kills: 12 of processes"}
	checkChanges(t, "processes", "", []change{survivor, victim, even})
	checkChanges(t, "pods", "", []change{survivor, victim})
	checkChanges(t, "processes", "rule 1", []change{survivor, victim})
}

// A Pod writes on after it has said what it wrote, so more lines can arrive than
// it counted. What it counts is held between two tokens and two answers that are
// not finished.
func TestKillsPodsWritesOn(t *testing.T) {
	asked := smallAsked("pods", "")
	for _, c := range []struct {
		written, code int
		says          string
	}{
		{1, exitRefused, "the victim's written grew by 1, want from 2 to 22"},
		{2, exitPassed, "kills: 12 of pods"},
		{22, exitPassed, "kills: 12 of pods"},
		{23, exitRefused, "the victim's written grew by 23, want from 2 to 22"},
	} {
		for _, r := range tried {
			run := honestKills("pods", "")
			k := &run.Kills[r-1]
			k.Last.Written += c.written - min(victimLines(k)+3, 22)
			expect(t, asked, run, c.code, c.says)
		}
	}
}

// Every Pod of 100 kills writes on for 100 ms after its state was read: two or
// three tokens of each answer at the real model's speed, here five.
func TestKillsPodsWritesOnInEveryRound(t *testing.T) {
	want := fullSize(t, "")
	asked := Asked{Where: "pods", Least: 100, Places: 20, Questions: 16}
	run := honestPlan(want, asked, usual(want, "pods"))
	short := 0
	for r := range run.Kills {
		k := &run.Kills[r]
		lines := victimLines(k)
		said := max(2, lines-10)
		k.Last.Written += said - min(lines+3, 2*(want.Length-1))
		if said < lines {
			short++
		}
	}
	if code, text := judgeKills(want, asked, run); code != exitPassed || short < 90 {
		t.Errorf("exit %d with %d rounds where more arrived than was counted: %s", code, short, text)
	}
}

// In the first round the counts start from what alone asked.
func TestKillsRefusedFirstCounts(t *testing.T) {
	checkChanges(t, "processes", "", []change{
		{"questions", func(r *kills.Run) { r.Kills[0].Last.Questions = 2 }, exitRefused,
			"round 1: the victim's questions grew by -6, want 2"},
		{"read", func(r *kills.Run) { r.Kills[0].Last.Read++ }, exitRefused, "round 1: the victim's read grew by 3,"},
		{"written", func(r *kills.Run) { r.Kills[0].Last.Written += 24 }, exitRefused,
			"round 1: the victim's written grew by"},
	})
}

// after makes the record of a plan of its own and judges it.
func after(t *testing.T, asked Asked, p plan, code int, says string) {
	t.Helper()
	expect(t, asked, honestPlan(small, asked, p), code, says)
}

// Sentences that name two engines name the right ones. In the first round only
// the rule about the next engine sees that it is one of the two.
func TestKillsRefusedNames(t *testing.T) {
	const next = "round 1: the engine that took the victim's place has the mark "
	checkChanges(t, "processes", "", []change{
		{"the next is the first victim", func(r *kills.Run) { r.Kills[0].Next = "E0" }, exitRefused, next + `"E0"`},
		{"the next is the first survivor", func(r *kills.Run) { r.Kills[0].Next = "E1" }, exitRefused, next + `"E1"`},
		{"not chained", func(r *kills.Run) {
			k := &r.Kills[1]
			for i := range k.Answers {
				for j := range k.Answers[i].Lines {
					if k.Answers[i].Lines[j].Engine == "E2" {
						k.Answers[i].Lines[j].Engine = "Z"
					}
				}
			}
			k.Survivor, k.Before.Engine, k.After.Engine = "Z", "Z", "Z"
		}, exitRefused, `round 2: the engines are "E1" and "Z", the round before left "E1" and "E2"`},
	})
}

// No kills at all is refused, whatever was asked for, and one kill can be judged.
func TestKillsFewest(t *testing.T) {
	none := honestKills("processes", "")
	none.Kills = nil
	expect(t, Asked{Where: "processes"}, none, exitRefused, "0 kills, want 0 or more")
	one := honestKills("processes", "")
	one.Kills = one.Kills[:1]
	expect(t, Asked{Where: "processes", Least: 1, Places: 1, Questions: 1}, one, exitPassed, "kills: 1 of processes")
}

// The right version must have tried enough: one good round over and over is one
// place of one question.
func TestKillsCovered(t *testing.T) {
	asked, plain := smallAsked("processes", ""), usual(small, "processes")
	for warmth, at := range []string{"0", "0.8"} {
		one := func(question, cut int) plan {
			return func(r, w int) (int, int) {
				q, c := plain(r, w)
				if w == warmth && question > 0 {
					q = question
				}
				if w == warmth && cut > 0 {
					c = cut
				}
				return q, c
			}
		}
		after(t, asked, one(1, 0), exitRefused, "at temperature "+at+", 1 different questions were handed over, want 4")
		after(t, asked, one(0, 3), exitRefused, "at temperature "+at+", the hand-over was at 1 different places, want 11")
	}
	// One place of the eleven is missing.
	after(t, asked, func(r, w int) (int, int) {
		q, c := plain(r, w)
		if r == 10 {
			c = 1
		}
		return q, c
	}, exitRefused, "the hand-over was at 10 different places, want 11")
	// An answer with a line too many does not add a place behind the last one.
	run := honestPlan(small, asked, func(r, w int) (int, int) {
		q, c := plain(r, w)
		if r == 10 {
			c = 1
		}
		return q, c
	})
	for _, i := range []int{0, 2} {
		a := &run.Kills[11].Answers[i]
		engines(a, 0, 12, run.Kills[11].Victim)
		a.Lines = append(a.Lines, a.Lines[11])
		a.Lines[12].Engine = run.Kills[11].Survivor
	}
	recount(&run, small)
	expect(t, asked, run, exitRefused, "the hand-over was at 10 different places, want 11")
	// With Pods the places can be any, as long as there are enough.
	pods := smallAsked("pods", "")
	pods.Places = 11
	after(t, pods, usual(small, "pods"), exitPassed, "kills: 12 of pods")
	pods.Places = 12
	after(t, pods, usual(small, "pods"), exitRefused, "at 11 different places, want 12")
	// A broken version is looked at for its own reason, at any place.
	for _, broken := range []string{"rule 1", "rule 4"} {
		after(t, smallAsked("processes", broken), func(int, int) (int, int) { return 1, 3 }, exitDiffers, "kills: 12")
	}
}
