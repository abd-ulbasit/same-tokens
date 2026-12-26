package gate

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/report"
	"github.com/abd-ulbasit/same-tokens/internal/table"
	"github.com/abd-ulbasit/same-tokens/internal/verdict"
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
	// Whole paths, so that scripts/verdicts-affected-test.sh can see what is read.
	for _, path := range []string{"../../reference/tokens.json", "../../reference/values.json", "../../reference/fingerprints.json"} {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(dir, filepath.Base(path)), string(text))
	}
	run, err := report.ReadRun(strings.NewReader(readText(t, dir, "fingerprints.json")))
	if err != nil {
		t.Fatal(err)
	}
	run.Answers = run.Answers[1:]
	put(t, filepath.Join(dir, "fingerprints.json"), string(bytesOf(t, func(w io.Writer) error { return report.WriteRun(w, run) })))
	refused(dir, ": 16 questions have tokens, 15 have fingerprints")
	// Files that open and do not read: the reason is that of the reader.
	put(t, filepath.Join(dir, "tokens.json"), "{")
	refused(dir, ": reading the reference tokens")
}

// The comparison of point 5 must not be empty, or shorter than the 64 it says.
func TestEngineReferenceLengths(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tokens, prints int // of each answer
		want           string
	}{
		"64 of each":             {64, 64, ""},
		"no fingerprints":        {64, 0, ": question 1: 64 tokens and 0 fingerprints"},
		"a fingerprint too few":  {64, 63, ": question 1: 64 tokens and 63 fingerprints"},
		"a fingerprint too many": {64, 65, ": question 1: 64 tokens and 65 fingerprints"},
	} {
		dir := shortReference(t, c.tokens, c.prints)
		var p problems
		ref := readReference(dir, &p)
		if c.want == "" {
			if ref == nil || len(p) != 0 {
				t.Errorf("%s: %v", name, p)
			}
			continue
		}
		if ref != nil || len(p) != 1 || !strings.HasPrefix(p[0].Error(), "reading the reference in "+dir+c.want) {
			t.Errorf("%s: %v", name, p)
		}
	}
}

// Answers of the tiny model, with a fingerprint for each token, are too short.
func TestEngineReferenceTooShort(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, path := range []string{"../../reference/tiny/tokens.json", "../../reference/tiny/values.json"} {
		put(t, filepath.Join(dir, filepath.Base(path)), readText(t, filepath.Dir(path), filepath.Base(path)))
	}
	tokens, values := strings.NewReader(readText(t, dir, "tokens.json")), strings.NewReader(readText(t, dir, "values.json"))
	want, err := verdict.Read(tokens, values)
	run, err2 := report.ReadRun(strings.NewReader(readText(t, "../../reference", "fingerprints.json")))
	if err := errors.Join(err, err2); err != nil {
		t.Fatal(err)
	}
	n := len(want.Questions[0].Answer)
	run.Answers = run.Answers[:len(want.Questions)]
	for i := range run.Answers {
		run.Answers[i].Tokens, run.Answers[i].Fingerprints = want.Questions[i].Answer, run.Answers[i].Fingerprints[:n]
	}
	put(t, filepath.Join(dir, "fingerprints.json"), string(bytesOf(t, func(w io.Writer) error { return report.WriteRun(w, run) })))
	var p problems
	if ref := readReference(dir, &p); ref != nil {
		t.Error("a reference was read")
	}
	problemsAre(t, join(p), []string{fmt.Sprintf("reading the reference in %s: question 1: %d tokens and %d fingerprints", dir, n, n)})
}

// shortReference is a copy of the reference whose answers are cut, or filled, to
// these lengths.
func shortReference(t *testing.T, tokens, prints int) string {
	t.Helper()
	dir := t.TempDir()
	put(t, filepath.Join(dir, "values.json"), readText(t, "../../reference", "values.json"))
	answer := regexp.MustCompile(`("answer": \[)([^\]]*)\]`)
	cut := answer.ReplaceAllStringFunc(readText(t, "../../reference", "tokens.json"), func(found string) string {
		list := strings.Split(found[strings.Index(found, "[")+1:len(found)-1], ",")
		return `"answer": [` + strings.Join(list[:tokens], ",") + "]"
	})
	put(t, filepath.Join(dir, "tokens.json"), cut)
	run, err := report.ReadRun(strings.NewReader(readText(t, "../../reference", "fingerprints.json")))
	if err != nil {
		t.Fatal(err)
	}
	for i := range run.Answers {
		a := &run.Answers[i]
		a.Fingerprints = append(a.Fingerprints, a.Fingerprints[0])[:prints]
	}
	put(t, filepath.Join(dir, "fingerprints.json"), string(bytesOf(t, func(w io.Writer) error { return report.WriteRun(w, run) })))
	return dir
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
				text = func(w io.Writer) error { return table.Price(w, f.price, judge.PathPrice(f.price)) }
			}
			put(t, filepath.Join(dir, name+".json"), string(bytesOf(t, data)))
			put(t, filepath.Join(dir, name+".txt"), string(bytesOf(t, text)))
		}
	}
}

// The folders through the files, as the command reads them. Reading a results
// file takes a while, so what is only about which files are there is in
// TestEngineFiles, with files that say nothing. Every table of the runner is
// edited: the gate must see each, and nothing on the Mac.
func TestEngineOnDisk(t *testing.T) {
	t.Parallel()
	results := mkdir(t, filepath.Join(t.TempDir(), "results"))
	writeEngine(t, results)
	mac, runner := filepath.Join(results, "engine-mac"), filepath.Join(results, "engine-runner")

	kept := map[string]string{}
	var edited []string
	for _, name := range []string{"safe", "fast", "price"} {
		kept[name] = readText(t, runner, name+".txt")
		put(t, filepath.Join(runner, name+".txt"), kept[name]+" ")
		edited = append(edited, fmt.Sprintf("%s/%s.txt: not the table that %s.json gives", runner, name, name))
	}
	// The last fingerprint that is compared is another one, so that what is asked
	// of the files themselves is seen to reach the answer, and not only the tables.
	notes, err := Milestone5(results, otherReference(t))
	outside := mac + "/safe.json: question 1: alone, the first 64 fingerprints are not those of the reference"
	problemsAre(t, err, append([]string{outside}, edited...))
	if len(notes) != 8 {
		t.Errorf("notes: %q", notes)
	}
	problemsAre(t, Tables(results), edited)

	// The tables of the Mac have just been compared, and reading them again would
	// show nothing new.
	remove(t, mac, "safe.json", "safe.txt", "fast.json", "fast.txt")
	put(t, filepath.Join(runner, "safe.txt"), kept["safe"])
	put(t, filepath.Join(runner, "price.txt"), kept["price"])
	remove(t, runner, "fast.txt")
	// A table that is there and cannot be read is not one that passes.
	if err := os.Chmod(filepath.Join(runner, "price.txt"), 0); err != nil {
		t.Fatal(err)
	}
	problemsAre(t, Tables(results), []string{runner + ": fast.json has no table fast.txt",
		runner + "/price.txt: making the table again: open"})
}

// otherReference is a copy of the reference with another fingerprint for token 64
// of question 1.
func otherReference(t *testing.T) string {
	t.Helper()
	dir := shortReference(t, outsideTokens, outsideTokens)
	text := readText(t, dir, "fingerprints.json")
	run, err := report.ReadRun(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "fingerprints.json"),
		strings.Replace(text, run.Answers[0].Fingerprints[outsideTokens-1], strings.Repeat("0", 16), 1))
	return dir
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

// A link to a folder is not the folder: what it points to can change later, and
// "tables results" does not follow it. So neither command takes one.
func TestEngineLinkedFolder(t *testing.T) {
	t.Parallel()
	results, mac, _ := emptyFolders(t)
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	if err := errors.Join(os.Rename(mac, elsewhere), os.Symlink(elsewhere, mac)); err != nil {
		t.Fatal(err)
	}
	_, err := Milestone5(results, "../../reference")
	problemsAre(t, err, []string{mac + ": not a folder", results + "/engine-runner/safe.json: reading",
		results + "/engine-runner/fast.json: reading", results + "/engine-runner/price.json: reading"})
	problemsAre(t, Tables(mac), []string{mac + ": not a folder"})
	problemsAre(t, Tables(results), []string{mac + ": unknown, want the folders mac, runner, larger, engine-mac and engine-runner",
		results + "/engine-runner/safe.json: reading", results + "/engine-runner/fast.json: reading",
		results + "/engine-runner/price.json: reading"})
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

// An answer as long as the reference begins with it, and a shorter one does not.
func TestBegins(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		all  []int
		want bool
	}{{[]int{1, 2, 3}, true}, {[]int{1, 2}, true}, {[]int{1}, false}, {[]int{1, 3}, false}, {nil, false}} {
		if got := begins(c.all, []int{1, 2}); got != c.want {
			t.Errorf("%v: %v", c.all, got)
		}
	}
}
