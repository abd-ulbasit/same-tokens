package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// rescueState writes a state of specs/rescue.qnt the way TLC does, in an order
// of the variables that is not the map's.
func rescueState(got, known, tries, hears, asked, wrote, way, alive string) string {
	var parts []string
	for _, p := range [][2]string{{"tries", tries}, {"got", got}, {"way", way}, {"wrote", wrote},
		{"alive", alive}, {"asked", asked}, {"hears", hears}, {"known", known}} {
		parts = append(parts, `/\\ intact_rescue_`+p[0]+" = "+p[1])
	}
	return strings.Join(parts, `\n`)
}

func rescueStepLine(from, to, action string) string {
	return from + " -> " + to + ` [label="intact_rescue_` + action + `",color="black",fontcolor="black"];`
}

// rescueDump is a start and, after one step of each kind, a few states. The
// steps are not a run of the model: storymap does not judge that.
func rescueDump() string {
	none, nobody := `<<<<>>, <<>>, <<>>>>`, `<<FALSE, FALSE, FALSE>>`
	states := []string{
		rescueState(`<<>>`, `<<>>`, `0`, `0`, `<<0, 0, 0>>`, `<<0, 0, 0>>`, none, nobody),
		rescueState(`<<>>`, `<<>>`, `1`, `1`, `<<0, 0, 0>>`, `<<0, 0, 0>>`, none, `<<TRUE, FALSE, FALSE>>`),
		rescueState(`<<1>>`, `<<1, 2>>`, `3`, `3`, `<<0, 1, 2>>`, `<<3, 1, 0>>`, `<<<<2, 0>>, <<>>, <<3>>>>`,
			`<<TRUE, FALSE, TRUE>>`),
	}
	a, b, c := "1", "2", "3"
	line := func(id, s string) string { return id + ` [label="` + s + `",tooltip="` + s + `"];` }
	return dumpOf(
		a+` [label="`+states[0]+`",style = filled]`,
		rescueStepLine(a, b, "ask"), line(b, states[1]),
		rescueStepLine(b, c, "write(1)"), line(c, states[2]),
		rescueStepLine(c, a, "hear(3)"), rescueStepLine(c, b, "kill(3,1,TRUE)"),
		rescueStepLine(c, c, "kill(3,0,FALSE)"), rescueStepLine(c, a, "leave"),
	)
}

const rescueMap = `0 | - | - | 0 | 0 | 0 0 0 | 0 0 0 | - - - | - | ask 1
1 | - | - | 1 | 1 | 0 0 0 | 0 0 0 | - - - | 1 | write 1 2
2 | 1 | 12 | 3 | 3 | 0 1 2 | 3 1 0 | 20 - 3 | 13 | hear 3 0, kill 3 0 2, kill 3 1 half 1, leave 0
`

// mapOf runs the command on a model file of this name.
func mapOf(t *testing.T, name, dump string) (code int, out, problems string) {
	t.Helper()
	dir := t.TempDir()
	files := []string{filepath.Join(dir, name), filepath.Join(dir, "map.dot"), filepath.Join(dir, "log")}
	for i, content := range []string{"model", dump, logOf(dump)} {
		if err := os.WriteFile(files[i], []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var o, p strings.Builder
	code = run(files, &o, &p)
	return code, o.String(), p.String()
}

func TestRescueMap(t *testing.T) {
	want := fmt.Sprintf("rescue.qnt %x\n%s\n%s", sha256.Sum256([]byte("model")), rescue.columns, rescueMap)
	code, got, problems := mapOf(t, "rescue.qnt", rescueDump())
	if code != 0 || got != want {
		t.Fatalf("code %d, %s\ngot:\n%s\nwant:\n%s", code, problems, got, want)
	}
}

func TestRescueRefused(t *testing.T) {
	change := func(old, new string) string {
		changed := strings.ReplaceAll(rescueDump(), old, new)
		if changed == rescueDump() {
			t.Fatalf("%q is not in the dump", old)
		}
		return changed
	}
	cases := []struct{ name, file, dump, says string }{
		{"another model's name", "other.qnt", rescueDump(), "not a model that storymap knows"},
		{"the dump of another model", "blocks.qnt", rescueDump(), "unknown variable"},
		{"unknown try", "rescue.qnt", change("write(1)", "write(4)"), "unknown action"},
		{"unknown action", "rescue.qnt", change("leave", "stay"), "unknown action"},
		{"kill without half", "rescue.qnt", change("kill(3,1,TRUE)", "kill(3,1)"), "unknown action"},
		{"a half token received", "rescue.qnt", change("intact_rescue_got = <<1>>", "intact_rescue_got = <<0>>"), "unknown value of got"},
		{"fourth try", "rescue.qnt", change("<<0, 1, 2>>", "<<0, 1, 2, 3>>"), "unknown value of asked"},
		{"unknown token on the way", "rescue.qnt", change("<<2, 0>>", "<<4>>"), "unknown value of way"},
		{"variable missing", "rescue.qnt", change(`\n/\\ intact_rescue_hears = 0`, ""), "all the variables"},
	}
	for _, c := range cases {
		code, out, problems := mapOf(t, c.file, c.dump)
		if code != 1 || out != "" || !strings.Contains(problems, c.says) {
			t.Errorf("%s: code %d, %d bytes of map, said %q; want 1, none and %q", c.name, code, len(out), problems, c.says)
		}
	}
}
