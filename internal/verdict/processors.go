// The comparison of two processors: fingerprints kept from a run on one, and a
// run made now. The engine promises the same bits on one type of processor, so
// a difference elsewhere is a result and on that type a mistake. Which of the
// two it is, the caller knows. If this said "equal" where bits differ, a changed
// sum would pass, so two runs that cannot be held against each other are refused.

package verdict

import (
	"errors"
	"fmt"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// Differ says how much of a run is not that of another.
type Differ struct {
	Answers, Of                  int // answers whose tokens are not the same, and how many there are
	Fingerprints, OfFingerprints int
}

// Processors compares run with the kept one, bit for bit. first names the first
// layer value with other bits; it is "" where all are the same, and where one of
// the two runs holds no layer values, as the kept file of the real model.
func Processors(kept, run report.Run) (differ Differ, first string, err error) {
	if err := comparable(kept, run); err != nil {
		return Differ{}, "", err
	}
	first, err = firstOtherBits(kept.Values, run.Values)
	if err != nil {
		return Differ{}, "", err
	}
	for q, a := range kept.Answers {
		b := run.Answers[q]
		differ.Of++
		if !slices.Equal(a.Tokens, b.Tokens) {
			differ.Answers++
		}
		for i, f := range a.Fingerprints {
			differ.OfFingerprints++
			if f != b.Fingerprints[i] {
				differ.Fingerprints++
			}
		}
	}
	return differ, first, nil
}

// comparable refuses what the counts could not be trusted for. All answers of a
// run are asked for the same length, so the first kept one gives it.
func comparable(kept, run report.Run) error {
	if kept.SHA256 != run.SHA256 {
		return fmt.Errorf("the kept run is of the model %q, this one of %q", kept.SHA256, run.SHA256)
	}
	if len(kept.Answers) == 0 {
		return errors.New("the kept run holds no answers")
	}
	if len(run.Answers) != len(kept.Answers) {
		return fmt.Errorf("%d answers, the kept run has %d", len(run.Answers), len(kept.Answers))
	}
	length := len(kept.Answers[0].Tokens)
	for q := range kept.Answers {
		if err := full(kept.Answers[q], length); err != nil {
			return fmt.Errorf("the kept run: question %d: %w", q+1, err)
		}
		if err := full(run.Answers[q], length); err != nil {
			return fmt.Errorf("this run: question %d: %w", q+1, err)
		}
	}
	return nil
}

// full refuses an answer with a hole.
func full(a report.Answer, length int) error {
	if len(a.Tokens) == 0 || len(a.Tokens) != length || len(a.Fingerprints) != length {
		return fmt.Errorf("%d tokens and %d fingerprints, want %d of each", len(a.Tokens), len(a.Fingerprints), length)
	}
	for i, f := range a.Fingerprints {
		// Two fingerprints that are both empty would count as equal.
		if len(f) != 16 {
			return fmt.Errorf("fingerprint %d is %q, not 16 hex digits", i+1, f)
		}
	}
	return nil
}

// firstOtherBits looks at all lines, also after it has found one, so that
// whether two runs are refused does not depend on where their bits differ.
func firstOtherBits(kept, got []report.Values) (string, error) {
	if len(kept) == 0 || len(got) == 0 {
		return "", nil
	}
	if len(got) != len(kept) {
		return "", fmt.Errorf("%d lines of layer values, the kept run has %d", len(got), len(kept))
	}
	first := ""
	for i, k := range kept {
		g := got[i]
		if name(g) != name(k) || g.Every != k.Every || len(g.Numbers) != len(k.Numbers) {
			return "", fmt.Errorf("layer values line %d: %s with %d numbers, every %d; the kept run has %s with %d, every %d",
				i+1, name(g), len(g.Numbers), g.Every, name(k), len(k.Numbers), k.Every)
		}
		if err := sameRow(k, g); err != nil && first == "" {
			first = name(k) + ": " + err.Error()
		}
	}
	return first, nil
}
