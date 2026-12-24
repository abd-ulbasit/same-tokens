package verdict

import (
	"errors"
	"fmt"
	"math"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// name is what tells one line from another.
func name(v report.Values) string {
	return fmt.Sprintf("question %d, position %d, layer %d, %s", v.Question, v.Position, v.Layer, v.Part)
}

// Values holds the engine's layer values against the reference's, line by line
// in the reference's order, which is the order they are made in. It stops at the
// first that is off: that is where a person starts to look.
func Values(want, got []report.Values, tolerance float64) error {
	if len(want) == 0 {
		return errors.New("the reference holds no layer values")
	}
	for i, w := range want {
		if i == len(got) {
			return fmt.Errorf("%s: the line is missing", name(w))
		}
		if err := line(w, got[i], tolerance); err != nil {
			return fmt.Errorf("%s: %w", name(w), err)
		}
	}
	if len(got) > len(want) {
		return fmt.Errorf("an extra line after the last: %s", name(got[len(want)]))
	}
	return nil
}

func line(want, got report.Values, tolerance float64) error {
	if name(got) != name(want) {
		return fmt.Errorf("the line is missing or out of place, found %s", name(got))
	}
	if want.Every < 1 || !(want.Largest > 0) {
		return fmt.Errorf("the reference keeps every %d and its largest is %g: nothing to measure against", want.Every, want.Largest)
	}
	// The engine writes every number. How many the reference keeps of them says
	// how many there must be, up to Every-1.
	if got.Every != 1 || (len(got.Numbers)+want.Every-1)/want.Every != len(want.Numbers) {
		return fmt.Errorf("%d numbers, every %d; want all of them, of which the reference keeps %d, every %d",
			len(got.Numbers), got.Every, len(want.Numbers), want.Every)
	}
	largest := float32(0)
	for i, x := range got.Numbers {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return fmt.Errorf("number %d is %g", i, x)
		}
		largest = max(largest, float32(math.Abs(float64(x))))
	}
	for i, w := range want.Numbers {
		if err := near(w, got.Numbers[i*want.Every], want.Largest, tolerance); err != nil {
			return fmt.Errorf("number %d: %w", i*want.Every, err)
		}
	}
	// got.Largest follows from got's own numbers. Held against the reference's,
	// it also looks at the numbers the reference did not keep.
	if got.Largest != largest {
		return fmt.Errorf("largest is %.9g, but the largest of its numbers is %.9g", got.Largest, largest)
	}
	if err := near(want.Largest, got.Largest, want.Largest, tolerance); err != nil {
		return fmt.Errorf("largest: %w", err)
	}
	return nil
}

// near measures in 64 bits, against the largest number of the reference's row.
func near(want, got, largest float32, tolerance float64) error {
	off := math.Abs(float64(got)-float64(want)) / float64(largest)
	// This way round, so that "not a number" is off too.
	if !(off <= tolerance) {
		return fmt.Errorf("got %.9g, want %.9g: off by %.3g of the row's largest, limit %g", got, want, off, tolerance)
	}
	return nil
}
