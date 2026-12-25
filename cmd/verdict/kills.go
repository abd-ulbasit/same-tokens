package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/handover"
	"github.com/abd-ulbasit/same-tokens/internal/kills"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
)

// The smallest numbers of kills: the PRD's for the right version, and the
// design's for a broken one. And, with Pods, the different places at which a
// hand-over must have happened. No option of the command changes them.
const (
	leastKills       = 100
	leastBrokenKills = 10
	leastPodPlaces   = 20
)

// killsAsked reads the words behind "kills": where, the broken version if one is
// expected, and the three files. These words decide the rules, never the record.
func killsAsked(words []string) (asked handover.Asked, files []string, ok bool) {
	if len(words) != 4 && len(words) != 5 {
		return asked, nil, false
	}
	asked, files = handover.Asked{Where: words[0], Least: leastKills}, words[1:]
	if len(files) == 4 {
		broken := map[string]string{"rule-1": "rule 1", "rule-4": "rule 4"}[files[0]]
		if broken == "" {
			return asked, nil, false
		}
		asked.Broken, asked.Least, files = broken, leastBrokenKills, files[1:]
	}
	return asked, files, asked.Where == "processes" || asked.Where == "pods"
}

// covering fills in what the right version must have tried, which depends on the
// reference: every question, and with processes every place a hand-over can be.
func covering(asked handover.Asked, want verdict.KillsReference) handover.Asked {
	asked.Questions, asked.Places = len(want.Questions), leastPodPlaces
	if asked.Where == "processes" {
		asked.Places = want.Length - 1
	}
	return asked
}

// judgeKills prints what the run showed, also when answers differ. A refusal
// prints none of it: numbers of a run that shows nothing could be read as a
// result.
func judgeKills(words []string, out io.Writer) (int, error) {
	asked, files, ok := killsAsked(words)
	if !ok {
		return couldNotRun, fmt.Errorf("%s", usage)
	}
	want, err := readKillsReference(files[0], files[1])
	if err != nil {
		return couldNotRun, err
	}
	run, err := readKills(files[2])
	if err != nil {
		return couldNotRun, err
	}
	seen, err := handover.Judge(want, covering(asked, want), run)
	if err != nil {
		return couldNotRun, fmt.Errorf("refused, %s: %w", files[2], err)
	}
	code, mark := passed, "ok    "
	if !seen.Passed() {
		code, mark = notPassed, "differ"
	}
	lines := append(seen.Lines(), fmt.Sprintf("%s  verdict kills %s", mark, strings.Join(words, " ")))
	return say(out, code, strings.Join(lines, "\n"))
}

func readKillsReference(tokensPath, sampledPath string) (verdict.KillsReference, error) {
	tokens, err := os.Open(tokensPath)
	if err != nil {
		return verdict.KillsReference{}, fmt.Errorf("opening the reference tokens: %w", err)
	}
	defer tokens.Close()
	sampled, err := os.Open(sampledPath)
	if err != nil {
		return verdict.KillsReference{}, fmt.Errorf("opening the reference at a temperature: %w", err)
	}
	defer sampled.Close()
	want, err := verdict.ReadKillsReference(tokens, sampled)
	if err != nil {
		return verdict.KillsReference{}, fmt.Errorf("%s and %s: %w", tokensPath, sampledPath, err)
	}
	return want, nil
}

func readKills(path string) (kills.Run, error) {
	file, err := os.Open(path)
	if err != nil {
		return kills.Run{}, fmt.Errorf("opening the record of the kills: %w", err)
	}
	defer file.Close()
	run, err := kills.ReadRun(file)
	if err != nil {
		return kills.Run{}, fmt.Errorf("%s: %w", path, err)
	}
	return run, nil
}
