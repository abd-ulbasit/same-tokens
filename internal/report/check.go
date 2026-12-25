package report

import (
	"fmt"
	"slices"
	"strings"
)

// checkRun looks at what Run's form cannot say: the texts. A number that is not
// finite needs no look: JSON cannot hold it, so it is neither read nor written.
func checkRun(r Run) error {
	if !isHex(r.SHA256, 64) {
		return fmt.Errorf("sha256 is %q, want 64 lower-case hex digits", r.SHA256)
	}
	// The only rule there is to break. Another text could also upset the layout.
	if r.Broken != "" && r.Broken != "rule 1" {
		return fmt.Errorf("broken is %q, want \"rule 1\" or nothing", r.Broken)
	}
	for i, a := range r.Answers {
		if err := checkAnswer(a); err != nil {
			return fmt.Errorf("answers[%d].%w", i, err)
		}
	}
	for i, v := range r.Values {
		if err := checkValues(v); err != nil {
			return fmt.Errorf("values[%d].%w", i, err)
		}
	}
	return nil
}

func checkAnswer(a Answer) error {
	for i, f := range a.Fingerprints {
		if !isHex(f, 16) {
			return fmt.Errorf("fingerprints[%d] is %q, want 16 lower-case hex digits", i, f)
		}
	}
	return nil
}

func checkValues(v Values) error {
	if !slices.Contains(Parts, v.Part) {
		return fmt.Errorf("part is %q, not one of the compared parts", v.Part)
	}
	return nil
}

func isHex(s string, digits int) bool {
	return len(s) == digits && strings.Trim(s, "0123456789abcdef") == ""
}
