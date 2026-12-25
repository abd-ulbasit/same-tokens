package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// values is one state as the model has it. The tests write it the way TLC does.
type values struct{ filling, label, data, free, users, held string }

var (
	empty = values{
		filling: `[r1 |-> FALSE, r2 |-> FALSE, r3 |-> FALSE]`,
		label:   `<<<<>>, <<>>, <<>>>>`,
		data:    `<<<<>>, <<>>, <<>>>>`,
		free:    `{1, 2, 3}`,
		users:   `<<0, 0, 0>>`,
		held:    `[r1 |-> <<>>, r2 |-> <<>>, r3 |-> <<>>]`,
	}
	taken = values{
		filling: `[r1 |-> TRUE, r2 |-> FALSE, r3 |-> FALSE]`,
		label:   `<<<<"s">>, <<>>, <<>>>>`,
		data:    `<<<<>>, <<>>, <<>>>>`,
		free:    `{2, 3}`,
		users:   `<<1, 0, 0>>`,
		held:    `[r1 |-> <<1>>, r2 |-> <<>>, r3 |-> <<>>]`,
	}
	filled = values{
		filling: `[r1 |-> TRUE, r2 |-> FALSE, r3 |-> TRUE]`,
		label:   `<<<<"s", "a">>, <<>>, <<>>>>`,
		data:    `<<<<"s">>, <<>>, <<>>>>`,
		free:    `{}`,
		users:   `<<3, 0, 0>>`,
		held:    `[r1 |-> <<1, 2>>, r2 |-> <<>>, r3 |-> <<3>>]`,
	}
)

// text is the state as it stands between the quotes of a line of the dump.
func (v values) text() string {
	var parts []string
	for _, p := range [][2]string{{"filling", v.filling}, {"label", v.label}, {"data", v.data},
		{"free", v.free}, {"users", v.users}, {"held", v.held}} {
		parts = append(parts, `/\\ intact_blocks_`+p[0]+" = "+strings.ReplaceAll(p[1], `"`, `\"`))
	}
	return strings.Join(parts, `\n`)
}

func start(id string, v values) string { return id + ` [label="` + v.text() + `",style = filled]` }

func state(id string, v values) string {
	return id + ` [label="` + v.text() + `",tooltip="` + v.text() + `"];`
}

func step(from, to, action string) string {
	return from + " -> " + to + ` [label="intact_blocks_` + strings.ReplaceAll(action, `"`, `\"`) +
		`",color="black",fontcolor="black"];`
}

func dumpOf(body ...string) string {
	lines := append(append(append([]string{}, header...), body...), footer...)
	return strings.Join(lines, "\n")
}

// three is a small model: a start and two states after it, with the lines in an
// order that the walk has to undo.
func three(ids ...string) []string {
	a, b, c := ids[0], ids[1], ids[2]
	return []string{
		start(a, empty),
		step(a, c, `take("r1",1)`),
		state(c, taken),
		step(a, b, `share("r3",2)`),
		state(b, filled),
		step(c, a, `stop("r1")`),
		step(c, a, `stop("r1")`), // TLC repeats a step for each block not chosen
		step(c, b, `fill("r1")`),
		step(b, a, `stop("r1")`),
		step(b, b, `share("r2",1)`), // back to the same state: the model has none, the map would keep it
		"{rank = same; " + a + ";}",
	}
}

const threeMap = `0 | - - - | - - - | 0 0 0 | 123 | - - - | - | share r3 2 1, take r1 1 2
1 | sa - - | s - - | 3 0 0 | - | 12 - 3 | 13 | share r2 1 1, stop r1 0
2 | s - - | - - - | 1 0 0 | 23 | 1 - - | 1 | fill r1 1, stop r1 0
`

// logOf is what TLC would say at its end about this dump: it generates the start
// and then one state for each step it takes.
func logOf(dump string) string {
	steps := strings.Count(dump, " -> ")
	states := strings.Count(dump, ` [label="`) - steps
	return fmt.Sprintf("Model checking completed.\n%d states generated, %d distinct states found, 0 states left on queue.\n",
		steps+1, states)
}

// make1 runs the command on a model and a dump with these contents.
func make1(t *testing.T, model, dump string) (code int, out, problems string) {
	t.Helper()
	return makeWithLog(t, model, dump, logOf(dump))
}

func makeWithLog(t *testing.T, model, dump, log string) (code int, out, problems string) {
	t.Helper()
	dir := t.TempDir()
	modelFile, dumpFile := filepath.Join(dir, "blocks.qnt"), filepath.Join(dir, "map.dot")
	logFile := filepath.Join(dir, "log")
	for file, content := range map[string]string{modelFile: model, dumpFile: dump, logFile: log} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var o, p strings.Builder
	code = run([]string{modelFile, dumpFile, logFile}, &o, &p)
	return code, o.String(), p.String()
}

func TestMap(t *testing.T) {
	want := fmt.Sprintf("blocks.qnt %x\n%s\n%s", sha256.Sum256([]byte("model")), blocks.columns, threeMap)
	// TLC's names for the states change from run to run; the map must not.
	for _, ids := range [][]string{{"-9", "8", "7"}, {"3", "-1", "-2"}} {
		for range 10 {
			code, got, problems := make1(t, "model", dumpOf(three(ids...)...)+"\n")
			if code != 0 || got != want {
				t.Fatalf("code %d, %s\ngot:\n%s\nwant:\n%s", code, problems, got, want)
			}
			if problems != "storymap: 3 states, 6 steps\n" {
				t.Errorf("printed %q", problems)
			}
		}
	}
}

// A change in the model or in what it does must show in the map.
func TestMapShowsChanges(t *testing.T) {
	ids := []string{"1", "2", "3"}
	_, before, _ := make1(t, "model", dumpOf(three(ids...)...))
	_, letter, _ := make1(t, "modek", dumpOf(three(ids...)...))
	first := func(s string) string { line, _, _ := strings.Cut(s, "\n"); return line }
	if first(before) == first(letter) {
		t.Error("one letter changed in the model, and the first line stayed")
	}
	_, more, _ := make1(t, "model", dumpOf(append(three(ids...), step("2", "3", `fill("r3")`))...))
	if more == before || !strings.Contains(more, "fill r3") {
		t.Errorf("a step more does not show:\n%s", more)
	}
}

func TestRefused(t *testing.T) {
	base := three("1", "2", "3")
	with := func(line string) string { return dumpOf(append(three("1", "2", "3"), line)...) }
	// The label and the tooltip of a state say the same, so both are changed.
	change := func(old, new string) string {
		changed := strings.ReplaceAll(dumpOf(base...), old, new)
		if changed == dumpOf(base...) {
			t.Fatalf("%q is not in the dump", old)
		}
		return changed
	}
	lonely := empty
	lonely.free = `{1}`
	cases := []struct{ name, dump, says string }{
		{"empty", "", "only 1 lines"},
		{"another header", change("DiskGraph", "Graph"), "line 1: expected"},
		{"cut off", strings.TrimSuffix(dumpOf(base...), "\n}"), `expected "}"`},
		{"unknown line", with("legend;"), "line 17: a line of an unknown shape\nlegend;"},
		{"long line", with(strings.Repeat("x", 900)), "xxx..."},
		{"no start", change(",style = filled]", `,tooltip="`+empty.text()+`"];`), "no start"},
		{"two starts", with(start("4", lonely)), "a second start; the first is state 1"},
		{"state twice", with(state("2", lonely)), "state 2 is there twice"},
		{"same line twice", with(state("4", empty) + "\n" + step("1", "4", `fill("r2")`)), "give the same line"},
		{"not reached", with(state("4", lonely)), "1 of the 4 states cannot be reached"},
		{"step to nowhere", with(step("1", "4", `fill("r2")`)), "line 17: a step with a state that the dump does not describe"},
		{"step from nowhere", with(step("4", "1", `fill("r2")`)), "line 17: a step with a state"},
		{"one state cut out", change(state("2", filled), "{rank = same; 2;}"), "does not describe"},
		{"two ends", with(step("1", "2", `take("r1",1)`)), `"take r1 1" leads to state 2 here and to state 3 on line 7`},
		{"label and tooltip", strings.Replace(dumpOf(base...), `",tooltip="`, `",tooltip="x`, 1), "differ"},
		{"unknown action", with(step("1", "2", `steal("r1")`)), "unknown action"},
		{"unknown request", with(step("1", "2", `fill("r4")`)), "unknown action"},
		{"unknown block", with(step("1", "2", `take("r1",4)`)), "unknown action"},
		{"fill with a block", with(step("1", "2", `fill("r1",1)`)), "unknown action"},
		{"unknown variable", change("intact_blocks_free", "intact_blocks_lent"), "unknown variable"},
		{"other module", change("intact_blocks_free", "still_free_blocks_free"), "unknown variable"},
		{"one variable more", change(`{1, 2, 3}`, `{1, 2, 3}\n/\\ intact_blocks_age = 1`), "unknown variable"},
		{"variable twice", change(`{1, 2, 3}`, `{1, 2, 3}\n/\\ intact_blocks_free = {}`), "free is there twice"},
		{"variable missing", change(`\n/\\ intact_blocks_free = {1, 2, 3}`, ""), "all the variables"},
		{"unknown block in free", change(`{1, 2, 3}`, `{1, 2, 4}`), "unknown value of free"},
		{"unknown letter", change(`\"s\"`, `\"z\"`), "unknown value of label"},
		{"unknown count", change(`<<1, 0, 0>>`, `<<4, 0, 0>>`), "unknown value of users"},
		{"fourth block", change(`<<0, 0, 0>>`, `<<0, 0, 0, 0>>`), "unknown value of users"},
		{"unknown filling", change(`r1 |-> TRUE`, `r1 |-> MAYBE`), "unknown value of filling"},
		{"fourth request", change(`r3 |-> <<>>]`, `r3 |-> <<>>, r4 |-> <<>>]`), "unknown value of held"},
	}
	for _, c := range cases {
		code, out, problems := make1(t, "model", c.dump)
		if code != 1 || out != "" || !strings.Contains(problems, c.says) {
			t.Errorf("%s: code %d, %d bytes of map, said %q; want 1, none and %q", c.name, code, len(out), problems, c.says)
		}
	}
}

// A dump can lose lines and still look whole: another step leads to the same
// state. Only TLC's own count tells.
func TestCounts(t *testing.T) {
	whole := dumpOf(three("1", "2", "3")...)
	log := logOf(whole)
	cut := strings.Replace(whole, step("3", "2", `fill("r1")`)+"\n", "", 1)
	cases := []struct{ name, dump, log, says string }{
		{"a step lost", cut, log, "the dump has 6 step lines and 3 states, TLC's count gives 7 and 3"},
		{"a state more in TLC", whole, strings.Replace(log, "3 distinct", "4 distinct", 1), "count gives 7 and 4"},
		{"no line", whole, "Model checking completed.\n", "0 lines"},
		{"states left", whole, strings.Replace(log, "0 states left", "2 states left", 1), "0 lines"},
		{"two lines", whole, log + log, "2 lines"},
		{"only progress", whole, "Progress(3): " + log[strings.Index(log, "8 states"):], "0 lines"},
	}
	for _, c := range cases {
		code, out, problems := makeWithLog(t, "model", c.dump, c.log)
		if code != 1 || out != "" || !strings.Contains(problems, c.says) {
			t.Errorf("%s: code %d, %d bytes of map, said %q; want 1, none and %q", c.name, code, len(out), problems, c.says)
		}
	}
}

func TestCannotRun(t *testing.T) {
	var out, problems strings.Builder
	if code := run([]string{"one"}, &out, &problems); code != 2 {
		t.Errorf("one argument: code %d, want 2", code)
	}
	missing := filepath.Join(t.TempDir(), "gone")
	if code := run([]string{missing, missing, missing}, &out, &problems); code != 1 || !strings.Contains(problems.String(), "gone") {
		t.Errorf("no files: code %d, said %q", code, problems.String())
	}
}

// Whatever the dump holds, the command ends, and what it accepts gives one line
// for each state, the same every time.
func FuzzDump(f *testing.F) {
	f.Add(dumpOf(three("1", "2", "3")...))
	f.Add(dumpOf(start("1", empty)))
	f.Add(dumpOf(start("1", filled), step("1", "1", `fill("r3")`)))
	f.Add("strict digraph DiskGraph {")
	f.Fuzz(func(t *testing.T, dump string) {
		g, err := parse(dump, &blocks)
		if err != nil {
			return
		}
		body, _, err := g.walk()
		if err != nil {
			return
		}
		if got := strings.Count(body, "\n"); got != len(g.states) {
			t.Fatalf("%d lines for %d states", got, len(g.states))
		}
		if again, _, _ := g.walk(); again != body {
			t.Fatal("the same graph gave other bytes")
		}
	})
}
