package verdict

import (
	"os"
	"strings"
	"testing"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestKillsReference(t *testing.T) {
	for _, c := range []struct {
		model                     string
		questions, tokens, length int
	}{{"", 16, 64, 64}, {"tiny", 6, 24, 180}} {
		want := killsReference(t, c.model)
		last := want.Questions[len(want.Questions)-1]
		if len(want.Questions) != c.questions || want.Length != c.length ||
			len(last.Answers[0]) != c.tokens || len(last.Answers[1]) != c.tokens || last.Seed == 0 {
			t.Errorf("%q: %d questions, length %d, %+v", c.model, len(want.Questions), want.Length, last)
		}
	}
}

func TestKillsReferenceRefused(t *testing.T) {
	tokens := readFile(t, "../../reference/tiny/tokens.json")
	sampled := readFile(t, "../../reference/tiny/sampled.json")
	const sum = "493654a9d8793a4d17df4dfbeefeb61247dbdbf92ea6c4a6b1089d7cf342cb88"
	for _, c := range []struct{ old, new, says string }{
		{`"sha256": "` + sum, `"sha256": "` + strings.Repeat("0", 64), "reading the reference at a temperature: sha256: of another model"},
		{`"temperature": 0.8`, `"temperature": 0.7`, "temperature: temperature 0.7, want 0.8"},
		{`"temperature": 0.8`, `"temperature": "0.8"`, "temperature"},
		{`"numbers": "float32"`, `"numbers": "float64"`, `numbers: "float64", want float32`},
		{`"border": 2e-05`, `"border": null`, `"border" is null`},
		{`"border": 2e-05`, `"border": "x"`, "border"},
		{`"border": 2e-05,`, ``, `"border" is missing`},
		{`"border": 2e-05`, `"border": 2e-05, "border": 2e-05`, "there twice"},
		{`"nearest": {"distance"`, `"nearest": {"far": 1, "distance"`, `unknown key "far"`},
		{`"distance": 4.384e-05`, `"distance": "x"`, "nearest"},
		{`"prompt": [17]`, `"prompt": [18]`, "question 1: prompt: not the question of the tokens"},
		{`"seed": 1,`, `"seed": -1,`, "question 1: seed: a negative seed"},
		{`"seed": 1,`, `"seed": 1.5,`, "question 1: seed"},
		{`"answer": [31, `, `"answer": [`, "question 1: answer: 23 tokens at 0.8, the tokens have 24"},
		{`"answer": [31, `, `"answer": [-31, `, "question 1: answer: a negative token"},
		{`"random": [0.5050940349395223`, `"random": ["x"`, "question 1: random"},
		{`"distance": [`, `"distance": ["x", `, "question 1: distance"},
		{`"seed": 1,`, `"seed": 1, "extra": 1,`, `unknown key "extra"`},
		{sampled, `[]`, "not an object"},
		{sampled, `{`, "line 1"},
	} {
		changed := strings.Replace(sampled, c.old, c.new, 1)
		if changed == sampled {
			t.Fatalf("%q is not in sampled.json", c.old)
		}
		_, err := ReadKillsReference(strings.NewReader(tokens), strings.NewReader(changed))
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%.60q for %.60q: got %v, want %q", c.new, c.old, err, c.says)
		}
	}
	_, err := ReadKillsReference(strings.NewReader(`{`), strings.NewReader(sampled))
	if err == nil || !strings.Contains(err.Error(), "reference tokens") {
		t.Errorf("broken tokens: %v", err)
	}
}

// Another number of questions than the tokens have, also in a file that is wrong
// before the questions are read.
func TestKillsReferenceQuestions(t *testing.T) {
	tokens := readFile(t, "../../reference/tiny/tokens.json")
	sampled := readFile(t, "../../reference/tiny/sampled.json")
	from, end := strings.LastIndex(sampled, `{"prompt"`), strings.LastIndex(sampled, "]")
	last := strings.TrimRight(sampled[from:end], " \n")
	more := sampled[:end] + "," + last + sampled[end:]
	fewer := strings.TrimRight(sampled[:from], " \n,") + sampled[end:]
	for _, c := range []struct{ text, says string }{
		{fewer, "5 questions, the tokens have 6"},
		{more, "7 questions, the tokens have 6"},
		{strings.Replace(more, `"float32"`, `"float64"`, 1), "numbers"},
	} {
		_, err := ReadKillsReference(strings.NewReader(tokens), strings.NewReader(c.text))
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("got %v, want %q", err, c.says)
		}
	}
	// 0 is a seed like any other.
	zero := strings.Replace(sampled, `"seed": 1,`, `"seed": 0,`, 1)
	if _, err := ReadKillsReference(strings.NewReader(tokens), strings.NewReader(zero)); err != nil || zero == sampled {
		t.Errorf("seed 0: %v", err)
	}
}

// The judge knows two sets of questions. Another one is not judged.
func TestKillsReferenceShape(t *testing.T) {
	for _, c := range []struct {
		questions, tokens, length int
	}{{16, 64, 64}, {6, 24, 180}, {16, 24, 0}, {6, 64, 0}, {15, 64, 0}, {17, 64, 0}, {16, 63, 0}, {5, 24, 0}, {7, 24, 0}, {6, 25, 0}} {
		if got := killsLength(c.questions, c.tokens); got != c.length {
			t.Errorf("%d questions of %d tokens: length %d, want %d", c.questions, c.tokens, got, c.length)
		}
	}
	// A reference of another shape, both files whole.
	tokens := readFile(t, "../../reference/tiny/tokens.json")
	sampled := readFile(t, "../../reference/tiny/sampled.json")
	cut := func(text string) string {
		from := strings.LastIndex(text, `{"prompt"`)
		end := strings.LastIndex(text, "]")
		return strings.TrimRight(text[:from], " \n,") + text[end:]
	}
	_, err := ReadKillsReference(strings.NewReader(cut(tokens)), strings.NewReader(cut(sampled)))
	if err == nil || !strings.Contains(err.Error(), "5 questions of 24 tokens") {
		t.Errorf("got %v", err)
	}
}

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
