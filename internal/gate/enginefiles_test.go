package gate

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/report"
	"github.com/abd-ulbasit/same-tokens/internal/table"
)

// A reference that cannot be read, or that does not hold together, is a problem:
// without it point 5 would be passed over in silence.
func TestEngineReference(t *testing.T) {
	t.Parallel()
	refused := func(dir, want string) {
		t.Helper()
		var p problems
		if ref := readReference(dir, &p); ref != nil {
			t.Error("a reference was read")
		}
		problemsAre(t, join(p), []string{"reading the reference in " + dir + want})
	}
	dir := t.TempDir()
	refused(dir, ": open")
	for _, name := range []string{"tokens.json", "values.json", "fingerprints.json"} {
		text, err := os.ReadFile("../../reference/" + name)
		if err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(dir, name), string(text))
	}
	run, err := report.ReadRun(strings.NewReader(readText(t, dir, "fingerprints.json")))
	if err != nil {
		t.Fatal(err)
	}
	run.Answers = run.Answers[1:]
	put(t, filepath.Join(dir, "fingerprints.json"), string(bytesOf(t, func(w io.Writer) error { return report.WriteRun(w, run) })))
	refused(dir, ": 16 questions have tokens, 15 have fingerprints")
}

func readText(t *testing.T, dir, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// writeEngine writes the two folders below parent, each table as "sametokens
// show" prints it.
func writeEngine(t *testing.T, parent string) {
	t.Helper()
	for _, folder := range []string{"engine-mac", "engine-runner"} {
		dir := mkdir(t, filepath.Join(parent, folder))
		for name, f := range honestEngine(folder) {
			data := func(w io.Writer) error { return record.Write(w, f.record) }
			text := func(w io.Writer) error { return table.Print(w, f.head, judge.Table(f.record), nil) }
			if name == "price" {
				data = func(w io.Writer) error { return record.WritePrice(w, f.price) }
				text = func(w io.Writer) error { return standIn(w, f.price, judge.PathPrice(f.price)) }
			}
			put(t, filepath.Join(dir, name+".json"), string(bytesOf(t, data)))
			put(t, filepath.Join(dir, name+".txt"), string(bytesOf(t, text)))
		}
	}
}

// The honest folders through the files, as the command reads them. Reading a
// results file takes a while, so what is only about which files are there is in
// TestEngineFiles, with files that say nothing.
func TestEngineOnDisk(t *testing.T) {
	results := mkdir(t, filepath.Join(t.TempDir(), "results"))
	writeEngine(t, results)
	mac, runner := filepath.Join(results, "engine-mac"), filepath.Join(results, "engine-runner")

	was := priceWords
	defer func() { priceWords = was }()
	priceWords = standIn
	notes, err := Milestone5(results, "../../reference")
	problemsAre(t, err, nil)
	if len(notes) != 8 {
		t.Errorf("notes: %q", notes)
	}

	// What follows is about single files. The tables of the Mac have just been
	// compared, and reading them again would show nothing new.
	remove(t, mac, "safe.json", "safe.txt", "fast.json", "fast.txt")
	problemsAre(t, Tables(results), nil)

	put(t, filepath.Join(mac, "price.txt"), "1.00 times")
	problemsAre(t, Tables(mac), []string{mac + "/price.txt: not the table that price.json gives"})

	put(t, filepath.Join(runner, "safe.txt"), "0 of 48")
	remove(t, runner, "fast.txt")
	// Until package table has them here, there are no words for a price.
	priceWords = was
	problemsAre(t, Tables(runner), []string{
		runner + ": fast.json has no table fast.txt",
		runner + "/safe.txt: not the table that safe.json gives",
		runner + "/price.txt: making the table again: this build has no words for a price",
	})
}

// emptyFolders are the two folders with every file, none of which says anything.
func emptyFolders(t *testing.T) (results, mac, runner string) {
	t.Helper()
	results = mkdir(t, filepath.Join(t.TempDir(), "results"))
	mac, runner = mkdir(t, filepath.Join(results, "engine-mac")), mkdir(t, filepath.Join(results, "engine-runner"))
	for _, dir := range []string{mac, runner} {
		for _, name := range strings.Fields("safe.json safe.txt fast.json fast.txt price.json price.txt") {
			put(t, filepath.Join(dir, name), "{}")
		}
	}
	return results, mac, runner
}

// about are the problems of the gate that are not about reading a file.
func about(t *testing.T, results string) (notes []string, rest error) {
	t.Helper()
	notes, err := Milestone5(results, "../../reference")
	var p problems
	if err != nil {
		for _, one := range err.(interface{ Unwrap() []error }).Unwrap() {
			if !strings.Contains(one.Error(), ".json: reading the ") {
				p = append(p, one)
			}
		}
	}
	return notes, join(p)
}

func TestEngineFiles(t *testing.T) {
	t.Parallel()
	results, mac, runner := emptyFolders(t)
	_, err := Milestone5(results, "../../reference")
	unread := func(dir string) []string {
		return []string{dir + "/safe.json: reading the results file", dir + "/fast.json: reading the results file",
			dir + "/price.json: reading the price file"}
	}
	problemsAre(t, err, slices.Concat(unread(mac), unread(runner)))

	// A file that is there and cannot be opened.
	locked := filepath.Join(runner, "safe.json")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	_, err = Milestone5(results, "../../reference")
	problemsAre(t, err, slices.Concat(unread(mac), []string{runner + "/safe.json: open"}, unread(runner)[1:]))
	if err := os.Chmod(locked, 0o600); err != nil {
		t.Fatal(err)
	}

	// A file that nobody listed, and one of a pair.
	put(t, filepath.Join(mac, "other.json"), "{}")
	remove(t, mac, "safe.json")
	_, err = about(t, results)
	problemsAre(t, err, []string{mac + "/other.json: unknown", mac + ": safe.json is missing"})
	problemsAre(t, Tables(mac), []string{mac + "/other.json: unknown", mac + ": safe.txt has no results file safe.json",
		mac + "/fast.json: reading", mac + "/price.json: reading"})
	remove(t, mac, "other.json", "safe.txt")
	put(t, filepath.Join(mac, "safe.json"), "{}")
	problemsAre(t, Tables(mac), []string{mac + ": safe.json has no table safe.txt", mac + "/safe.json: reading",
		mac + "/fast.json: reading", mac + "/price.json: reading"})
}

// The Mac may lack its price, the runner may not, and half a price is not none.
func TestEngineMissingPrice(t *testing.T) {
	t.Parallel()
	results, mac, runner := emptyFolders(t)
	says := func(notes []string) bool {
		return slices.ContainsFunc(notes, func(n string) bool { return strings.HasPrefix(n, mac+": there is no price.") })
	}
	notes, err := about(t, results)
	problemsAre(t, err, nil)
	if says(notes) {
		t.Errorf("the price is there: %q", notes)
	}
	remove(t, mac, "price.json", "price.txt")
	remove(t, runner, "price.json", "price.txt")
	notes, err = about(t, results)
	problemsAre(t, err, []string{runner + ": price.json is missing", runner + ": price.txt is missing"})
	if !says(notes) {
		t.Errorf("the gate does not say that the Mac lacks a price: %q", notes)
	}
	put(t, filepath.Join(mac, "price.txt"), "words")
	_, err = about(t, results)
	problemsAre(t, err, []string{mac + ": price.json is missing", runner + ": price.json is missing", runner + ": price.txt is missing"})
	remove(t, mac, "price.txt")
	put(t, filepath.Join(mac, "price.json"), "{}")
	_, err = about(t, results)
	problemsAre(t, err, []string{mac + ": price.txt is missing", runner + ": price.json is missing", runner + ": price.txt is missing"})
}

func TestEngineNoFolders(t *testing.T) {
	t.Parallel()
	results := mkdir(t, filepath.Join(t.TempDir(), "results"))
	_, err := Milestone5(results, "../../reference")
	problemsAre(t, err, []string{"reading the folder of results:", "reading the folder of results:"})
	// A file under the name of a folder is not looked into.
	put(t, filepath.Join(results, "engine-mac"), "")
	problemsAre(t, Tables(results), []string{results + "/engine-mac: unknown"})
}
