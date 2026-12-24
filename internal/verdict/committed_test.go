package verdict

import (
	"os"
	"testing"
)

// The numbers are fixed here, not taken from the files: a consistent edit of a
// file and of the script that made it must still fail.
func TestCommittedReferences(t *testing.T) {
	for _, c := range []struct {
		tokensPath, valuesPath            string
		questions, tokens, lines, watched int
		tolerance                         float64
	}{
		{"../../reference/tiny/tokens.json", "../../reference/tiny/values.json", 6, 24, 228, 12, 0.000005},
		{"../../reference/tokens.json", "../../reference/values.json", 16, 64, 486, 2, 0.00002},
	} {
		tokens, err := os.Open(c.tokensPath)
		if err != nil {
			t.Fatal(err)
		}
		defer tokens.Close()
		values, err := os.Open(c.valuesPath)
		if err != nil {
			t.Fatal(err)
		}
		defer values.Close()
		want, err := Read(tokens, values)
		if err != nil {
			t.Fatalf("%s: %v", c.valuesPath, err)
		}
		if len(want.Questions) != c.questions || len(want.Values) != c.lines || len(Ask(want).Watch) != c.watched || want.Tolerance != c.tolerance {
			t.Errorf("%s: %d questions, %d lines, %d places, tolerance %g", c.valuesPath, len(want.Questions), len(want.Values), len(Ask(want).Watch), want.Tolerance)
		}
		for i, q := range want.Questions {
			if len(q.Answer) != c.tokens {
				t.Errorf("%s: question %d has %d answer tokens, want %d", c.tokensPath, i+1, len(q.Answer), c.tokens)
			}
		}
	}
}
