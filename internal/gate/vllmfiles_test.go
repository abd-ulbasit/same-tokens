package gate

// The folder of vLLM's tables as the two commands read it.

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/table"
)

// writeTable writes a table's file and its text.
func writeTable(t *testing.T, dir, name string, r *result) {
	t.Helper()
	put(t, filepath.Join(dir, name+".json"), string(bytesOf(t, func(w io.Writer) error { return record.Write(w, r.record) })))
	put(t, filepath.Join(dir, name+".txt"), string(bytesOf(t, func(w io.Writer) error {
		return table.Print(w, r.head, judge.Table(r.record), nil)
	})))
}

// writeVLLM writes the folder vllm below parent, each table as "sametokens show"
// prints it.
func writeVLLM(t *testing.T, parent string) string {
	t.Helper()
	dir := mkdir(t, filepath.Join(parent, "vllm"))
	for _, name := range []string{"float32", "auto"} {
		writeTable(t, dir, name, honestVLLM(name))
	}
	return dir
}

// Points 1 and 5, through the files as the command reads them.
func TestVLLMOnDisk(t *testing.T) {
	t.Parallel()
	results := mkdir(t, filepath.Join(t.TempDir(), "results"))
	dir := writeVLLM(t, results)

	notes, err := VLLM(dir)
	problemsAre(t, err, nil)
	if len(notes) != 20 {
		t.Errorf("notes: %q", notes)
	}
	problemsAre(t, Tables(results), nil)

	// One row refused, with the table that says so.
	spoilt := honestVLLM("auto")
	spoilt.record.Kills[len(spoilt.record.Kills)-1].PortClosed = false
	writeTable(t, dir, "auto", spoilt)
	notes, err = VLLM(dir)
	problemsAre(t, err, []string{dir + `/auto.json: the row "killed", cut 96 is refused`})
	// The refused row has no number to show.
	if len(notes) != 19 {
		t.Errorf("notes with a refused row: %q", notes)
	}
	writeTable(t, dir, "auto", honestVLLM("auto"))

	// A text that is not there is told once, as missing.
	remove(t, dir, "float32.txt")
	_, err = VLLM(dir)
	problemsAre(t, err, []string{dir + ": float32.txt is missing"})
	writeTable(t, dir, "float32", honestVLLM("float32"))

	// The two exchanged: each file is held to the design of its new name, which
	// the judge does not know.
	exchange(t, dir)
	_, err = VLLM(dir)
	var held []string
	for _, name := range []string{"float32", "auto"} {
		held = append(held, dir+"/"+name+".json: the command is", dir+"/"+name+".json: a server says it is")
	}
	problemsAre(t, err, held)
	exchange(t, dir)

	// One of the three lines under the table gone from one, a number changed in
	// the other: each command sees both.
	auto := readText(t, dir, "auto.txt")
	without := strings.Replace(auto, "Only tokens are compared: scores can differ where tokens do not.\n", "", 1)
	if without == auto {
		t.Fatal("the table has no line about scores")
	}
	put(t, filepath.Join(dir, "auto.txt"), without)
	put(t, filepath.Join(dir, "float32.txt"), strings.Replace(readText(t, dir, "float32.txt"), "1 of 48", "0 of 48", 1))
	edited := []string{dir + "/float32.txt: not the table that float32.json gives",
		dir + "/auto.txt: not the table that auto.json gives"}
	_, err = VLLM(dir)
	problemsAre(t, err, edited)
	problemsAre(t, Tables(dir), edited)
	problemsAre(t, Tables(results), edited)
}

// exchange gives each table the other's name.
func exchange(t *testing.T, dir string) {
	t.Helper()
	for _, ending := range []string{".json", ".txt"} {
		one, other := filepath.Join(dir, "float32"+ending), filepath.Join(dir, "auto"+ending)
		for _, move := range [][2]string{{one, one + "~"}, {other, one}, {one + "~", other}} {
			if err := os.Rename(move[0], move[1]); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Which files are there, with files that say nothing.
func TestVLLMFiles(t *testing.T) {
	t.Parallel()
	results := mkdir(t, filepath.Join(t.TempDir(), "results"))
	dir := mkdir(t, filepath.Join(results, "vllm"))
	check := func(want ...string) {
		t.Helper()
		_, err := VLLM(dir)
		problemsAre(t, err, want)
	}
	missing := func(name string) string { return dir + ": " + name + " is missing" }
	unread := func(name string) string { return dir + "/" + name + ": reading the results file" }
	check(dir+" is empty", missing("float32.json"), missing("float32.txt"), missing("auto.json"), missing("auto.txt"))
	// One table without the other names the missing one.
	for _, name := range []string{"float32.json", "float32.txt"} {
		put(t, filepath.Join(dir, name), "{}")
	}
	check(missing("auto.json"), missing("auto.txt"), unread("float32.json"))
	problemsAre(t, Tables(dir), []string{dir + "/float32.txt: making the table again"})
	remove(t, dir, "float32.json", "float32.txt")
	for _, name := range []string{"auto.json", "auto.txt"} {
		put(t, filepath.Join(dir, name), "{}")
	}
	check(missing("float32.json"), missing("float32.txt"), unread("auto.json"))
	// Half a table, and a file too many.
	remove(t, dir, "auto.txt")
	put(t, filepath.Join(dir, "notes.txt"), "")
	check(dir+"/notes.txt: unknown", missing("float32.json"), missing("float32.txt"), missing("auto.txt"), unread("auto.json"))
	problemsAre(t, Tables(dir), []string{dir + "/notes.txt: unknown", dir + ": auto.json has no table auto.txt"})
	remove(t, dir, "auto.json", "notes.txt")
	put(t, filepath.Join(dir, "auto.txt"), "")
	problemsAre(t, Tables(dir), []string{dir + ": auto.txt has no results file auto.json"})
}

// Neither command takes a link for the folder.
func TestVLLMLinkedFolder(t *testing.T) {
	t.Parallel()
	results := mkdir(t, filepath.Join(t.TempDir(), "results"))
	dir := filepath.Join(results, "vllm")
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		t.Fatal(err)
	}
	_, err := VLLM(dir)
	problemsAre(t, err, []string{dir + ": not a folder"})
	problemsAre(t, Tables(dir), []string{dir + ": not a folder"})
	problemsAre(t, Tables(results), []string{dir + ": unknown, want the folders"})
	// A folder that is not there.
	_, err = VLLM(dir + "-gone")
	problemsAre(t, err, []string{"reading the folder of results"})
}
