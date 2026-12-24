// Reading specs/blocks.map for TestStories. specs/README.md says what stands in
// it. This decides what the test asks of the code, so it takes a line only in
// exactly the form it knows, and names the number of any other.
package memory

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const columns = "state | label 1 2 3 | data 1 2 3 | users 1 2 3 | free | held r1 r2 r3 | filling | steps"

// move is one step of the model. block is 0 for fill and stop.
type move struct {
	what, request string
	block         int
}

func (m move) String() string {
	if m.block == 0 {
		return m.what + " " + m.request
	}
	return fmt.Sprintf("%s %s %d", m.what, m.request, m.block)
}

type arrow struct {
	move
	to int
}

type modelState struct {
	text  string // label, data, users, free, held and filling, as they stand in the map
	steps []arrow
}

var (
	three     = func(one string) string { return one + " " + one + " " + one }
	lineForm  = regexp.MustCompile(`^(\d+) \| (` + strings.Join([]string{three(`(?:-|s|sa|sb|c|cd)`), three(`(?:-|s|sa|sb|c|cd)`), three(`[0-3]`), `(?:-|1?2?3?)`, three(`(?:-|[123]{1,2})`), `(?:-|1?2?3?)`}, ` \| `) + `) \| (.+)$`)
	arrowForm = regexp.MustCompile(`^(?:(share|take) (r[123]) ([123])|(fill|stop) (r[123])) (\d+)$`)
)

// readMap turns the text of the map into its states, if it was made from model.
func readMap(text string, model []byte) ([]modelState, error) {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if want := fmt.Sprintf("blocks.qnt %x", sha256.Sum256(model)); lines[0] != want {
		return nil, fmt.Errorf("line 1: %q, want %q: the map is not of this model", lines[0], want)
	}
	if len(lines) < 3 || lines[1] != columns {
		return nil, fmt.Errorf("line 2: want the names of the columns, and states after them")
	}
	states := make([]modelState, len(lines)-2)
	for n, line := range lines[2:] {
		s, err := readLine(line, n, len(states))
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n+3, err)
		}
		states[n] = s
	}
	return states, nil
}

// readLine reads the line of state number n of count states.
func readLine(line string, n, count int) (modelState, error) {
	part := lineForm.FindStringSubmatch(line)
	if part == nil || part[1] != strconv.Itoa(n) {
		return modelState{}, fmt.Errorf("not the line of state %d: %q", n, line)
	}
	s := modelState{text: part[2]}
	seen := map[move]bool{}
	for _, one := range strings.Split(part[3], ", ") {
		w := arrowForm.FindStringSubmatch(one)
		if w == nil {
			return s, fmt.Errorf("unknown step %q", one)
		}
		// Of the two forms one matched: the groups of the other are empty.
		m := move{what: w[1] + w[4], request: w[2] + w[5]}
		m.block, _ = strconv.Atoi(w[3]) // no digits for fill and stop: 0
		to, err := strconv.Atoi(w[6])
		if err != nil || to >= count || seen[m] {
			return s, fmt.Errorf("step %q: twice in this state, or to a state that is not there", one)
		}
		seen[m] = true
		s.steps = append(s.steps, arrow{m, to})
	}
	return s, nil
}

// A map that is cut, empty, changed or of another model must not pass: the test
// would then say "the code follows the model" about less than the model.
func TestStoriesRefusesABadMap(t *testing.T) {
	text, model := specFiles(t)
	lines := strings.SplitAfter(text, "\n") // the last one is empty
	// changed gives the map with another line number i, counted from 0.
	changed := func(i int, old, new string) string {
		out := slices.Clone(lines)
		out[i] = strings.Replace(out[i], old, new, 1)
		if out[i] == lines[i] {
			t.Fatalf("line %d has no %q", i+1, old)
		}
		return strings.Join(out, "")
	}
	// A second state like state 1, and state 0 leading there instead. The code
	// does all of it rightly: the counts alone show that this is not the model.
	_, rest, _ := strings.Cut(lines[3], " | ")
	twin := changed(2, "take r1 1 1,", "take r1 1 13908,") + "13908 | " + rest
	other := slices.Clone(model)
	other[0] ^= 1
	for _, c := range []struct {
		name, text string
		model      []byte
		says       string
	}{
		{"empty", "", model, "line 1: "},
		{"no states", strings.Join(lines[:2], ""), model, "line 2: "},
		{"cut after a line", strings.Join(lines[:1000], ""), model, "to a state that is not there"},
		{"cut inside a line", text[:len(text)-40], model, "line 13910: "},
		{"one state cut out", strings.Join(slices.Delete(slices.Clone(lines), 500, 501), ""), model, "line 501: not the line of state 498"},
		{"another model", text, other, "the map is not of this model"},
		{"other columns", changed(1, "users", "owners"), model, "line 2: "},
		{"an unknown line", changed(9, "|", "!"), model, "line 10: not the line of state 7"},
		{"an unknown step", changed(9, "fill r3", "drop r3"), model, `line 10: unknown step "drop r3`},
		{"a step twice", changed(2, "take r1 2 2", "take r1 1 2"), model, "line 3: "},
		{"a step more", changed(2, "take r1 1 1,", "fill r1 0, take r1 1 1,"), model, "the model allows fill r1, the code refuses"},
		{"a step less", changed(2, "take r1 1 1, ", ""), model, "the model does not allow take r1 1"},
		{"one state more", twin, model, "the whole model is"},
	} {
		if _, err := replay(c.text, c.model); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want an error that says %q", c.name, err, c.says)
		}
	}
}
