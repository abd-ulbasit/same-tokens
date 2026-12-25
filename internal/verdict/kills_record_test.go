// What an honest run of kills would have written, made without any process:
// for processes and for Pods, for the right version and for both broken ones.
// Every test of a rule changes one thing in such a record.

package verdict

import (
	"fmt"
	"os"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

const conditions = "model=1111111111111111 program=2222222222222222 system=linux/arm64"

// killsReference reads the reference of one model, "" or "tiny". The paths are
// written whole: scripts/verdicts-affected-test.sh finds them by their text.
func killsReference(t *testing.T, model string) KillsReference {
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
	want, err := ReadKillsReference(tokens, sampled)
	if err != nil {
		t.Fatal(err)
	}
	return want
}

// asked is what a command line asks for: processes go with the tiny model,
// Pods with the real one.
func asked(t *testing.T, where, broken string) (KillsReference, KillsAsked) {
	t.Helper()
	model, least := "tiny", 100
	if where == "pods" {
		model = ""
	}
	if broken != "" {
		least = 10
	}
	return killsReference(t, model), KillsAsked{Where: where, Broken: broken, Least: least}
}

// said is the line of one token when nothing is wrong.
func said(want KillsReference, question, warmth, i int, engine string) wire.Token {
	q := want.Questions[question-1]
	token := 100*question + 10*warmth + i%7
	if i < len(q.Answers[warmth]) {
		token = q.Answers[warmth][i]
	}
	return wire.Token{Position: len(q.Prompt) + i, Token: token,
		Fingerprint: fmt.Sprintf("%08x%04x%04x", question, warmth, i), Engine: engine}
}

// killsAnswer is a whole answer, the first cut lines from one engine and the rest from
// another. With cut at its length, one engine wrote all of it.
func killsAnswer(want KillsReference, broken string, question, warmth, cut int, first, then string) kills.Answer {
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

// spoil makes a handed-over answer differ as each broken version would.
func spoil(a *kills.Answer, broken string, cut int) {
	for i := cut; i < len(a.Lines); i++ {
		switch {
		case broken == "rule 4" && a.Temperature > 0:
			a.Lines[i].Token++
			a.Lines[i].Fingerprint = "ffffffffffffffff"
		case broken == "rule 1":
			a.Lines[i].Fingerprint = "eeeeeeeeeeeeeeee"
			if i >= cut+2 {
				a.Lines[i].Token++
			}
		}
	}
}

// cutOf is how many lines the victim of a round wrote.
func cutOf(where string, length, round int) int {
	if where == "pods" {
		return 1 + (37*round)%40
	}
	return 1 + round%(length-1)
}

// honestKills is a whole record. Each round has another victim: the survivor of one
// round is the victim of the next.
func honestKills(want KillsReference, asked KillsAsked) kills.Run {
	run := kills.Run{Where: asked.Where, Length: want.Length}
	for e, engine := range []string{"E0", "E1"} {
		for q := 1; q <= len(want.Questions); q++ {
			for warmth := range 2 {
				run.Alone[e] = append(run.Alone[e], killsAnswer(want, asked.Broken, q, warmth, want.Length, engine, engine))
			}
		}
	}
	for r := range asked.Least {
		run.Kills = append(run.Kills, round(want, asked, r))
	}
	recount(&run, want)
	return run
}

func round(want KillsReference, asked KillsAsked, r int) kills.Kill {
	victim, survivor := fmt.Sprintf("E%d", r), fmt.Sprintf("E%d", r+1)
	k := kills.Kill{Victim: victim, Survivor: survivor, Next: fmt.Sprintf("E%d", r+2),
		Conditions: [2]string{conditions, conditions}, Broken: asked.Broken,
		Last: wire.State{Engine: victim, Broken: asked.Broken, Waiting: 2}}
	if asked.Where == "pods" {
		k.Pod = fmt.Sprintf("uid-%d Failed 137 Error 0", r)
	} else {
		k.Signal = 9
	}
	cut, n := cutOf(asked.Where, want.Length, r), len(want.Questions)
	for i := range k.Answers {
		question, warmth := 1+(4*r+i)%n, i/2
		if i%2 == 1 { // the survivor's own question
			k.Answers[i] = killsAnswer(want, asked.Broken, question, warmth, want.Length, survivor, survivor)
			continue
		}
		k.Answers[i] = killsAnswer(want, asked.Broken, question, warmth, cut, victim, survivor)
		spoil(&k.Answers[i], asked.Broken, cut)
		k.Answers[i].Wait = 100 + r
	}
	return k
}

// recount fills the survivor's states from the lines, so that a test can change
// an answer and leave the counts true.
func recount(run *kills.Run, want KillsReference) {
	for i := range run.Kills {
		k := &run.Kills[i]
		k.Before = wire.State{Engine: k.Survivor, Broken: k.Broken, Read: 500, Written: 700, Pushed: 1}
		k.After = k.Before
		k.After.Pushed += 1
		for _, a := range k.Answers {
			first := true
			for _, line := range a.Lines {
				if line.Engine != k.Survivor {
					continue
				}
				if first {
					k.After.Read += line.Position
					first = false
				}
				k.After.Written++
			}
		}
	}
}
