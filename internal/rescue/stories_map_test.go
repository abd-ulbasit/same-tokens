// Reading specs/rescue.map for TestStories. specs/README.md says what stands in
// it. This decides what the test asks of the router, so it takes a line only in
// exactly the form it knows, and names the number of any other.
package rescue

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const mapColumns = "state | got | known | tries | hears | asked 1 2 3 | wrote 1 2 3 | way 1 2 3 | alive | steps"

// modelState is what the test reads of one state. A token is a digit, the
// position it was made for; "" is none.
type modelState struct {
	text       string // the columns as they stand in the map
	got, known string
	tries      int
	hears      int       // the try the router reads from, 0 for none
	way        [3]string // per try, 0 for half a token
	alive      string    // the tries whose engine lives
	arrows     []arrow
}

func (s modelState) lives(try int) bool { return strings.Contains(s.alive, strconv.Itoa(try)) }

// arrow is one step of the model, from one state to another.
type arrow struct {
	what     string // ask, write, hear, kill or leave
	try, n   int
	half     bool
	from, to int
	// wrongLine says how a leave of a living engine is played: in turns by a
	// line with a wrong position and by a connection that ends inside a line.
	wrongLine bool
}

func (a arrow) String() string {
	switch {
	case a.what == "ask":
		return a.what
	case a.what == "leave" && a.wrongLine:
		return "leave(wrong line)"
	case a.what == "leave":
		return a.what
	case a.what != "kill":
		return fmt.Sprintf("%s %d", a.what, a.try)
	case a.half:
		return fmt.Sprintf("kill %d %d half", a.try, a.n)
	}
	return fmt.Sprintf("kill %d %d", a.try, a.n)
}

var (
	stateForm = regexp.MustCompile(`^(-|1?2?3?) \| (-|1?2?3?) \| ([0-3]) \| ([0-3]) \| [0-3] [0-3] [0-3] \| [0-3] [0-3] [0-3] \| ` +
		`(-|0|[123]{1,3}0?) (-|0|[123]{1,3}0?) (-|0|[123]{1,3}0?) \| (-|1?2?3?)$`)
	arrowForm = regexp.MustCompile(`^(?:(ask|leave)|(write|hear) ([123])|(kill) ([123]) ([0-3])( half)?) (\d+)$`)
)

// readMap turns the text of the map into its states, if it was made from model.
// The sha256 ties only the first line of the map to the model. That the rest is
// what the model gives is checked by make specs.
func readMap(text string, model []byte) ([]modelState, error) {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if want := fmt.Sprintf("rescue.qnt %x", sha256.Sum256(model)); lines[0] != want {
		return nil, fmt.Errorf("line 1: %q, want %q: the map is not of this model", lines[0], want)
	}
	if len(lines) < 3 || lines[1] != mapColumns {
		return nil, fmt.Errorf("line 2: want the names of the columns, and states after them")
	}
	states := make([]modelState, len(lines)-2)
	living := 0 // leaves of a living engine so far
	for n, line := range lines[2:] {
		s, err := readState(line, n, len(states))
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n+3, err)
		}
		for i, a := range s.arrows {
			if a.what == "leave" && s.lives(s.hears) {
				s.arrows[i].wrongLine = living%2 == 1
				living++
			}
		}
		states[n] = s
	}
	return states, nil
}

// readState reads the line of state number n of count states.
func readState(line string, n, count int) (modelState, error) {
	rest, numbered := strings.CutPrefix(line, strconv.Itoa(n)+" | ")
	cut := strings.LastIndex(rest, " | ")
	if !numbered || cut < 0 {
		return modelState{}, fmt.Errorf("not the line of state %d: %q", n, line)
	}
	word := stateForm.FindStringSubmatch(rest[:cut])
	if word == nil {
		return modelState{}, fmt.Errorf("not the line of state %d: %q", n, line)
	}
	for i := range word {
		word[i] = strings.TrimPrefix(word[i], "-")
	}
	s := modelState{text: rest[:cut], got: word[1], known: word[2], alive: word[8]}
	s.tries, _ = strconv.Atoi(word[3]) // one digit, the form has seen to it
	s.hears, _ = strconv.Atoi(word[4])
	copy(s.way[:], word[5:8])
	steps := strings.Split(rest[cut+3:], ", ")
	if rest[cut+3:] == "-" {
		steps = nil // a state the model cannot leave
	}
	for _, one := range steps {
		w := arrowForm.FindStringSubmatch(one)
		if w == nil {
			return s, fmt.Errorf("unknown step %q", one)
		}
		// Of the three forms one matched: the groups of the others are empty.
		a := arrow{what: w[1] + w[2] + w[4], half: w[7] != "", from: n}
		a.try, _ = strconv.Atoi(w[3] + w[5])
		a.n, _ = strconv.Atoi(w[6])
		to, err := strconv.Atoi(w[8])
		if err != nil || to >= count {
			return s, fmt.Errorf("step %q leads to a state that is not there", one)
		}
		a.to = to
		s.arrows = append(s.arrows, a)
	}
	return s, nil
}

// shortestWays gives for each state the steps that lead to it from state 0.
func shortestWays(states []modelState) ([][]arrow, error) {
	ways := make([][]arrow, len(states))
	reached := map[int]bool{0: true}
	for queue := []int{0}; len(queue) > 0; queue = queue[1:] {
		from := queue[0]
		for _, a := range states[from].arrows {
			if !reached[a.to] {
				reached[a.to] = true
				ways[a.to] = append(slices.Clip(ways[from]), a)
				queue = append(queue, a.to)
			}
		}
	}
	if len(reached) != len(states) {
		return nil, fmt.Errorf("%d of %d states cannot be reached from state 0", len(states)-len(reached), len(states))
	}
	return ways, nil
}

// A map that is changed, cut or of another model must not pass.
func TestStoriesRefusesABadMap(t *testing.T) {
	text, model := rescueFiles(t)
	other := slices.Clone(model)
	other[0] ^= 1
	changed := func(old, new string) string {
		if !strings.Contains(text, old) {
			t.Fatalf("the map has no %q", old)
		}
		return strings.Replace(text, old, new, 1)
	}
	for _, c := range []struct {
		name, text string
		model      []byte
		says       string
	}{
		{"empty", "", model, "line 1: "},
		{"another model", text, other, "the map is not of this model"},
		{"another variable", changed("| hears |", "| reads |"), model, "line 2: "},
		{"an unknown line", changed("\n1 | -", "\n1 ! -"), model, "line 4: not the line of state 1"},
		{"an unknown word in a column", changed("\n1 | - |", "\n1 | x |"), model, "line 4: not the line of state 1"},
		{"a column more", changed("\n1 | - |", "\n1 | - | - |"), model, "line 4: not the line of state 1"},
		{"an unknown step", changed("leave 3,", "drop 3,"), model, `line 4: unknown step "drop 3"`},
		{"cut after a line", text[:strings.Index(text, "\n100 |")+1], model, "leads to a state that is not there"},
	} {
		if _, err := readMap(c.text, c.model); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want an error that says %q", c.name, err, c.says)
		}
	}
}
