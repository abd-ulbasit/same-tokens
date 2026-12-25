// What an honest run of kills would have written, made without any process: for
// processes and for Pods, for the right version and for both broken ones. Every
// test of a rule changes one thing in a copy of such a record.

package handover

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

const conditions = "model=1111111111111111 program=2222222222222222 system=linux/arm64"

// small is a reference of a size that is quick to judge. The command's own
// numbers and the real reference files are tried in TestHonestAtFullSize.
var small = func() verdict.KillsReference {
	want := verdict.KillsReference{Length: 12}
	for q := range 4 {
		question := verdict.KillsQuestion{Prompt: make([]int, q+1), Seed: uint64(q + 1)}
		for warmth := range question.Answers {
			question.Answers[warmth] = []int{10 * q, 10*q + warmth, 7, 8}
		}
		want.Questions = append(want.Questions, question)
	}
	return want
}()

// smallAsked is 12 kills, every question and, with processes, every place.
func smallAsked(where, broken string) Asked {
	places := 11
	if where == "pods" {
		places = 8
	}
	return Asked{Where: where, Broken: broken, Least: 12, Places: places, Questions: 4}
}

// said is the line of one token when nothing is wrong.
func said(want verdict.KillsReference, question, warmth, i int, engine string) wire.Token {
	q := want.Questions[question-1]
	token := 100*question + 10*warmth + i%7
	if i < len(q.Answers[warmth]) {
		token = q.Answers[warmth][i]
	}
	return wire.Token{Position: len(q.Prompt) + i, Token: token,
		Fingerprint: fmt.Sprintf("%08x%04x%04x", question, warmth, i), Engine: engine}
}

// killsAnswer is a whole answer, the first cut lines from one engine and the rest
// from another. With cut at its length, one engine wrote all of it.
func killsAnswer(want verdict.KillsReference, broken string, question, warmth, cut int, first, then string) kills.Answer {
	a := kills.Answer{Question: question, Temperature: []float64{0, 0.8}[warmth]}
	if warmth == 1 {
		a.Seed = want.Questions[question-1].Seed
	}
	for i := range want.Length {
		engine := first
		if i >= cut {
			engine = then
		}
		a.Lines = append(a.Lines, said(want, question, warmth, i, engine))
		// With rule 4 broken, chance is counted from the request's own first
		// token: every answer at 0.8 is another one than the library's.
		if broken == "rule 4" && warmth == 1 {
			a.Lines[i].Token++
		}
	}
	return a
}

// spoil makes a handed-over answer differ as each broken version would. With
// rule 4 the scores at the first other token are still those of alone, so its
// fingerprint is too.
func spoil(a *kills.Answer, broken string, cut int) {
	for i := cut; i < len(a.Lines); i++ {
		switch {
		case broken == "rule 4" && a.Temperature > 0:
			a.Lines[i].Token++
			if i > cut {
				a.Lines[i].Fingerprint = "ffffffffffffffff"
			}
		case broken == "rule 1":
			a.Lines[i].Fingerprint = "eeeeeeeeeeeeeeee"
			if i >= cut+2 {
				a.Lines[i].Token++
			}
		}
	}
}

// plan says which question the victim of a round (from 0) answers at one of the
// two temperatures, and after how many lines it is killed.
type plan func(round, warmth int) (question, cut int)

func usual(want verdict.KillsReference, where string) plan {
	return func(r, _ int) (int, int) {
		cut := 1 + r%(want.Length-1)
		if where == "pods" {
			cut = 1 + (3*r)%(want.Length-1)
			if want.Length == 64 {
				cut = 1 + (37*r)%40
			}
		}
		return 1 + r%len(want.Questions), cut
	}
}

// honestPlan is a whole record of asked.Least rounds. The victim is mostly the
// survivor of the round before. Every third round it is the new engine, so that
// a survivor survives again and a new engine is killed.
func honestPlan(want verdict.KillsReference, asked Asked, p plan) kills.Run {
	run := kills.Run{Where: asked.Where, Length: want.Length}
	for e, engine := range []string{"E0", "E1"} {
		for q := 1; q <= len(want.Questions); q++ {
			for warmth := range 2 {
				run.Alone[e] = append(run.Alone[e], killsAnswer(want, asked.Broken, q, warmth, want.Length, engine, engine))
			}
		}
	}
	victim, survivor := "E0", "E1"
	for r := range asked.Least {
		next := fmt.Sprintf("E%d", r+2)
		run.Kills = append(run.Kills, round(want, asked, p, r, victim, survivor, next))
		if (r+1)%3 == 2 {
			victim = next
		} else {
			victim, survivor = survivor, next
		}
	}
	recount(&run, want)
	return run
}

func round(want verdict.KillsReference, asked Asked, p plan, r int, victim, survivor, next string) kills.Kill {
	state := func(engine string) wire.State {
		return wire.State{Engine: engine, Conditions: conditions, Broken: asked.Broken, Pushed: 1}
	}
	k := kills.Kill{Victim: victim, Survivor: survivor, Next: next,
		Conditions: [2]string{conditions, conditions}, Broken: asked.Broken,
		Last: state(victim), Before: state(survivor), After: state(survivor)}
	k.Last.Waiting, k.After.Pushed = 2, 2
	if asked.Where == "pods" {
		k.Pod = fmt.Sprintf("u%d Failed 137 Error 0", r)
	} else {
		k.Signal = 9
	}
	for warmth := range 2 {
		question, cut := p(r, warmth)
		a := killsAnswer(want, asked.Broken, question, warmth, cut, victim, survivor)
		spoil(&a, asked.Broken, cut)
		a.Wait = 100 + r
		k.Answers[2*warmth] = a
		own := 1 + (r+1)%len(want.Questions)
		k.Answers[2*warmth+1] = killsAnswer(want, asked.Broken, own, warmth, want.Length, survivor, survivor)
	}
	return k
}

var made = map[[2]string]kills.Run{}

// honestKills is the record of the small reference, worked out once and copied.
func honestKills(where, broken string) kills.Run {
	key := [2]string{where, broken}
	run, ok := made[key]
	if !ok {
		run = honestPlan(small, smallAsked(where, broken), usual(small, where))
		made[key] = run
	}
	return clone(run)
}

// clone copies everything a test can change.
func clone(run kills.Run) kills.Run {
	for e := range run.Alone {
		run.Alone[e] = slices.Clone(run.Alone[e])
		for i := range run.Alone[e] {
			run.Alone[e][i].Lines = slices.Clone(run.Alone[e][i].Lines)
		}
	}
	run.Kills = slices.Clone(run.Kills)
	for r := range run.Kills {
		for i := range run.Kills[r].Answers {
			a := &run.Kills[r].Answers[i]
			a.Lines = slices.Clone(a.Lines)
		}
	}
	return run
}

// recount fills the engines' counts from the lines, so that a test can change an
// answer and leave the counts true.
func recount(run *kills.Run, want verdict.KillsReference) {
	alone := wire.State{Questions: 2 * len(want.Questions), Written: 2 * len(want.Questions) * want.Length}
	for _, q := range want.Questions {
		alone.Read += 2 * len(q.Prompt)
	}
	// The fewest steps an honest engine can make: one token a step alone, and in
	// the rounds one for each of the two questions of the victim.
	alone.Steps = alone.Written
	known := map[string]wire.State{run.Kills[0].Victim: alone, run.Kills[0].Survivor: alone}
	for i := range run.Kills {
		k := &run.Kills[i]
		count := func(s *wire.State, from wire.State) {
			s.Questions, s.Read, s.Written, s.Steps = from.Questions, from.Read, from.Written, from.Steps
		}
		was, last := known[k.Survivor], known[k.Victim]
		count(&k.Before, was)
		lines := 0
		for _, a := range k.Answers {
			first, mine := true, false
			for _, line := range a.Lines {
				switch line.Engine {
				case k.Victim:
					lines, mine = lines+1, true
				case k.Survivor:
					if first {
						was.Questions, was.Read, first = was.Questions+1, was.Read+line.Position, false
					}
					was.Written++
				}
			}
			if mine {
				last.Questions, last.Read = last.Questions+1, last.Read+len(want.Questions[a.Question-1].Prompt)
			}
		}
		// The victim has mostly written more than the reader got.
		last.Written += min(lines+3, 2*want.Length)
		if run.Where == "pods" {
			last.Written = known[k.Victim].Written + min(lines+3, 2*(want.Length-1))
		}
		last.Steps += (last.Written - known[k.Victim].Written + 1) / 2
		was.Steps += want.Length // the survivor's answers share steps
		count(&k.Last, last)
		count(&k.After, was)
		known[k.Survivor] = was
		delete(known, k.Next)
	}
}

// fullSize reads the reference of one model. The paths are written whole:
// scripts/verdicts-affected-test.sh finds them by their text.
func fullSize(t *testing.T, model string) verdict.KillsReference {
	t.Helper()
	paths := [2]string{"../../reference/tokens.json", "../../reference/sampled.json"}
	if model == "tiny" {
		paths = [2]string{"../../reference/tiny/tokens.json", "../../reference/tiny/sampled.json"}
	}
	tokens, err1 := os.Open(paths[0])
	sampled, err2 := os.Open(paths[1])
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	defer tokens.Close()
	defer sampled.Close()
	want, err := verdict.ReadKillsReference(tokens, sampled)
	if err != nil {
		t.Fatal(err)
	}
	return want
}
