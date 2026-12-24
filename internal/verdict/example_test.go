package verdict

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// The example: two questions of 1 and 3 tokens, answers of 3, a model of 2
// layers, rows of two numbers. Written the way Python writes the files.
const tokensFile = `{
  "model": "a/model",
  "commit": "abc",
  "sha256": "` + sha + `",
  "numbers": "float32",
  "made_on": "a machine",
  "smallest_gap": {"gap": 0.5, "question": 1, "step": 1},
  "questions": [
    {"question": "Hi", "prompt": [5], "answer": [7, 8, 9], "gaps": [1, 2, 3]},
    {"prompt": [1, 2, 3], "answer": [4, 0, 6], "gaps": [1, 2, 3]}
  ]
}
`

func valuesFile() string {
	var lines []string
	for _, place := range [][2]int{{1, 0}, {1, 2}, {2, 2}, {2, 4}} {
		for _, row := range rowsOfPlace(2) {
			lines = append(lines, fmt.Sprintf(`    {"question": %d, "position": %d, "part": %q, "layer": %d, "every": 1, "largest": 0.5, "numbers": [0.5, -0.25]}`,
				place[0], place[1], row.Part, row.Layer))
		}
	}
	return "{\n  \"sha256\": \"" + sha + "\",\n  \"tolerance\": 5e-06,\n  \"values\": [\n" + strings.Join(lines, ",\n") + "\n  ]\n}\n"
}

func example(t testing.TB) Reference {
	t.Helper()
	want, err := Read(strings.NewReader(tokensFile), strings.NewReader(valuesFile()))
	if err != nil {
		t.Fatal(err)
	}
	return want
}

// honest is a run that matches the reference. It shares nothing with it, so a
// test may spoil it.
func honest(want Reference, threads, step int) report.Run {
	run := report.Run{SHA256: want.SHA256, Threads: threads, LargestStep: step}
	for _, q := range want.Questions {
		a := report.Answer{Tokens: slices.Clone(q.Answer), First: 0.5, Last: 2}
		for i := range q.Answer {
			a.Fingerprints = append(a.Fingerprints, fmt.Sprintf("%016x", i))
		}
		run.Answers = append(run.Answers, a)
	}
	for _, v := range want.Values {
		v.Numbers = slices.Clone(v.Numbers)
		run.Values = append(run.Values, v)
	}
	return run
}

// says checks that err is there and holds every one of the texts.
func says(t *testing.T, name string, err error, texts ...string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: passed", name)
		return
	}
	for _, text := range texts {
		if !strings.Contains(err.Error(), text) {
			t.Errorf("%s: got %q, want it to say %q", name, err, text)
		}
	}
}
