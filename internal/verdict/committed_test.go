package verdict

import (
	"os"
	"testing"
)

// The numbers are fixed here, not taken from the files: a consistent edit of a
// file and of the script that made it must still fail.
func TestCommittedTokens(t *testing.T) {
	file, err := os.Open("../../reference/tokens.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	want, err := readTokens(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(want.Questions) != 16 {
		t.Fatalf("%d questions, want 16", len(want.Questions))
	}
	for i, q := range want.Questions {
		if len(q.Answer) != 64 {
			t.Errorf("question %d: %d answer tokens, want 64", i+1, len(q.Answer))
		}
	}
}
