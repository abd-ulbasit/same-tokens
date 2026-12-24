package verdict

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// readValues reads values.json into want, which already holds the questions.
func readValues(rd io.Reader, want *Reference) error {
	raw, err := whole(rd)
	if err != nil {
		return err
	}
	top, err := object(raw, []string{"sha256", "tolerance", "values"})
	if err != nil {
		return err
	}
	if sha := top.text("sha256"); sha != want.SHA256 {
		top.keep("sha256", fmt.Errorf("%q, but the tokens are of %q", sha, want.SHA256))
	}
	want.Tolerance = top.float("tolerance", 64)
	if !(want.Tolerance > 0 && want.Tolerance <= largestTolerance) {
		top.keep("tolerance", fmt.Errorf("%g, want more than 0 and at most %g", want.Tolerance, largestTolerance))
	}
	for i, entry := range top.list("values") {
		line, err := readLine(entry)
		if err != nil {
			return fmt.Errorf("values line %d: %w", i+1, err)
		}
		want.Values = append(want.Values, line)
	}
	if top.err != nil {
		return top.err
	}
	return complete(*want)
}

func readLine(raw json.RawMessage) (report.Values, error) {
	r, err := object(raw, []string{"question", "position", "part", "layer", "every", "largest", "numbers"})
	if err != nil {
		return report.Values{}, err
	}
	v := report.Values{
		Question: r.int("question"), Position: r.int("position"), Part: r.text("part"),
		Layer: r.int("layer"), Every: r.int("every"), Largest: float32(r.float("largest", 32)),
	}
	kept := float32(0)
	for _, entry := range r.list("numbers") {
		x, err := toFloat(entry, 32)
		r.keep("numbers", err)
		v.Numbers = append(v.Numbers, float32(x))
		kept = max(kept, float32(math.Abs(x)))
	}
	if r.err != nil {
		return report.Values{}, r.err
	}
	if v.Every < 1 {
		return report.Values{}, fmt.Errorf("every is %d", v.Every)
	}
	// A largest that is too large would make the comparison weaker. With every
	// number kept it is known exactly.
	if !(v.Largest > 0) || v.Largest < kept || v.Every == 1 && v.Largest != kept {
		return report.Values{}, fmt.Errorf("largest is %.9g, the largest number kept is %.9g", v.Largest, kept)
	}
	return v, nil
}

// rowsOfPlace are the lines of one position, in the order the engine makes them.
func rowsOfPlace(layers int) []report.Values {
	first, last := report.Parts[0], report.Parts[len(report.Parts)-2:]
	rows := []report.Values{{Part: first, Layer: -1}}
	for layer := range layers {
		for _, part := range report.Parts[1 : len(report.Parts)-2] {
			rows = append(rows, report.Values{Part: part, Layer: layer})
		}
	}
	return append(rows, report.Values{Part: last[0], Layer: -1}, report.Values{Part: last[1], Layer: -1})
}

// complete checks that the lines are whole places, two for each question they
// name: the last position of the question and the last one the model reads of
// the answer. How many layers there are is taken from the first place. Which
// questions have values is not known here: a test fixes the number of lines.
func complete(want Reference) error {
	lines := want.Values
	lastNorm := report.Parts[len(report.Parts)-2]
	layers := (slices.IndexFunc(lines, func(v report.Values) bool { return v.Part == lastNorm }) - 1) / 8
	if layers < 1 {
		return errors.New("the values do not begin with a place of at least one layer")
	}
	rows := rowsOfPlace(layers)
	if len(lines)%(2*len(rows)) != 0 {
		return fmt.Errorf("%d lines, not two places of %d lines for each question", len(lines), len(rows))
	}
	question := 0
	for i, v := range lines {
		place, row := i/len(rows), i%len(rows)
		if row == 0 && place%2 == 0 {
			if v.Question <= question || v.Question > len(want.Questions) {
				return fmt.Errorf("values line %d: question %d does not follow question %d among %d", i+1, v.Question, question, len(want.Questions))
			}
			question = v.Question
		}
		q := want.Questions[question-1]
		wanted := rows[row]
		wanted.Question, wanted.Position = question, len(q.Prompt)-1
		if place%2 == 1 {
			wanted.Position += len(q.Answer) - 1
		}
		if name(v) != name(wanted) {
			return fmt.Errorf("values line %d is %s, want %s", i+1, name(v), name(wanted))
		}
		if first := lines[row]; v.Every != first.Every || len(v.Numbers) != len(first.Numbers) {
			return fmt.Errorf("values line %d keeps %d numbers, every %d, the same row of the first place %d, every %d",
				i+1, len(v.Numbers), v.Every, len(first.Numbers), first.Every)
		}
	}
	return nil
}
