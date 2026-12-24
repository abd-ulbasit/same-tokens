// The comparison of two processors: fingerprints kept from a run on one, and a
// run made now. The engine promises the same bits on one type of processor, so
// a difference elsewhere is a result and on that type a mistake. Which of the
// two it is, the caller knows. If this said "equal" where bits differ, a changed
// sum would pass, so two runs that cannot be held against each other are refused.

package verdict

import (
	"cmp"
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

// Compared is what holding a run against the kept one gave.
type Compared struct {
	Differ
	Token string // the first token or fingerprint that is not the same, "" without
	Lines int    // lines of layer values compared; 0 when one of the two runs has none
	Layer string // the first layer value with other bits, "" without
	than  string // what Token calls the run compared with; "" is "the kept one"
}

// Processors compares run with the kept one, bit for bit.
func Processors(kept, run report.Run) (Compared, error) {
	if err := sameShape(kept, run); err != nil {
		return Compared{}, err
	}
	layer, err := firstOtherBits(kept.Values, run.Values)
	if err != nil {
		return Compared{}, err
	}
	// Without an error both have the same lines, or one has none.
	compared := Compared{Lines: min(len(kept.Values), len(run.Values)), Layer: layer}
	for q, a := range kept.Answers {
		compared.add(q+1, a, run.Answers[q])
	}
	return compared, nil
}

// add counts one question. Questions come in order, so the first difference
// that is noted is the first of the run. At one place the token comes before its
// fingerprint: it is what a person sees.
func (c *Compared) add(question int, kept, got report.Answer) {
	than := cmp.Or(c.than, "the kept one")
	c.Of++
	if !slices.Equal(kept.Tokens, got.Tokens) {
		c.Answers++
	}
	for i, f := range kept.Fingerprints {
		c.OfFingerprints++
		if got.Tokens[i] != kept.Tokens[i] {
			c.note("question %d, token %d: the token is %d, %s %d", question, i+1, got.Tokens[i], than, kept.Tokens[i])
		}
		if f != got.Fingerprints[i] {
			c.Fingerprints++
			c.note("question %d, token %d: the fingerprint is %s, %s %s", question, i+1, got.Fingerprints[i], than, f)
		}
	}
}

// note keeps the first difference only.
func (c *Compared) note(format string, args ...any) {
	if c.Token == "" {
		c.Token = fmt.Sprintf(format, args...)
	}
}

// sameShape refuses what the counts could not be trusted for. All answers of a
// run are asked for the same length, so the first kept one gives it.
func sameShape(kept, run report.Run) error {
	if kept.SHA256 != run.SHA256 {
		return fmt.Errorf("the kept run is of the model %q, this one of %q", kept.SHA256, run.SHA256)
	}
	if len(kept.Answers) == 0 {
		return errors.New("the kept run holds no answers")
	}
	if len(run.Answers) != len(kept.Answers) {
		return fmt.Errorf("%d answers, the kept run has %d", len(run.Answers), len(kept.Answers))
	}
	if err := oneAtATime(kept); err != nil {
		return fmt.Errorf("the kept run: %w", err)
	}
	if err := oneAtATime(run); err != nil {
		return fmt.Errorf("this run: %w", err)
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
