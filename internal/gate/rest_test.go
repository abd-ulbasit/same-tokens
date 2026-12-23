package gate

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func TestMilestone1Numbers(t *testing.T) {
	zero := planted{"a zero changed with one token per step", inRecord("q8_0-one", func(r *record.Record) { change(r, iFirst) }), 1,
		[]string{`q8_0-one.json: with one token per step everything must give 0, the row "sent together, calculated apart" (cut 0, run 1) has 1 changed`}}
	run(t, "mac", onDisk(Milestone1), []planted{zero,
		{"evidence too", without("f16-speed.json"), 1, []string{"f16-speed.json is missing"}},
	})
	asked := func(_ *testing.T, s *set) error {
		var p problems
		numbers(s.results(), &p)
		return errors.Join(p...)
	}
	run(t, "mac", asked, []planted{
		{"the same for 16 bits, too little memory", inRecord("f16-one", func(r *record.Record) { change(r, iLow) }), 1,
			[]string{"f16-one.json: with one token per step"}},
		{"together gives 0 for the 8-bit file", inRecord("q8_0-normal", func(r *record.Record) {
			*r = *honestRecord("f16", 512, r.Cuts)
			r.Head.Command, r.Head.Files[3] = designCommand("q8_0.gguf"), record.File{Name: "q8_0.gguf", SHA256: "aaaa"}
		}), 2, []string{"run 1 gives 0", "run 2 gives 0"}},
		{"one of the two runs gives 0", inRecord("q8_0-normal", func(r *record.Record) {
			r.Runs[iSecond].Answers[6].Tokens = tokens(7)
		}), 1, []string{"run 2 gives 0"}},
		{"not a Mac", everyHead(func(h *record.Head) { h.System = "linux amd64" }), 6,
			[]string{`asks its numbers of a Mac, the system is "linux amd64"`}},
	})
}

func TestTables(t *testing.T) {
	number := func(old, new string) func(string) string {
		return func(text string) string {
			if !strings.Contains(text, old) {
				panic("the table has no " + old)
			}
			return strings.Replace(text, old, new, 1)
		}
	}
	// Tables reads what is there and no more, so each plant keeps the files it
	// is about: the larger model's are small.
	editOne := func(s *set) { s.edit["q8_0-normal"] = number("1 of 48", "2 of 48") }
	run(t, "larger", onDisk(Tables), []planted{
		{"a number edited", editOne, 1, []string{"q8_0-normal.txt: not the table that q8_0-normal.json gives"}},
		{"txt without json", without("q8_0-normal.json"), 1, []string{"q8_0-normal.txt has no results file q8_0-normal.json"}},
		{"json without txt", without("q8_0-normal.txt"), 1, []string{"q8_0-normal.json has no table q8_0-normal.txt"}},
		{"nothing", func(s *set) { s.records = nil }, 1, []string{"is empty: there are no results"}},
	})
	// price keeps the one-token table of f16 and its speed file.
	price := func(plant func(*set)) func(*set) {
		return func(s *set) {
			maps.DeleteFunc(s.records, func(name string, _ *record.Record) bool { return name != "f16-one" })
			maps.DeleteFunc(s.speeds, func(name string, _ *record.Speed) bool { return name != "f16-speed" })
			plant(s)
		}
	}
	run(t, "mac", onDisk(Tables), []planted{
		{"a price edited", price(func(s *set) { s.edit["f16-one"] = number("normal is 2", "normal is 9") }), 1,
			[]string{"f16-one.txt: not the table"}},
		{"a line added", price(func(s *set) { s.edit["f16-one"] = func(text string) string { return text + "\n" } }), 1,
			[]string{"f16-one.txt: not the table"}},
		{"a one table without its speed file", price(without("f16-speed.json")), 1,
			[]string{"f16-one.txt: making the table again", "f16-speed.json"}},
		{"speed of another build", price(inSpeed("f16-speed", func(s *record.Speed) {
			for i := range s.Servers {
				s.Servers[i].Build = "build : b9999"
			}
		})), 1, []string{"names another build"}},
		{"a one table that was not one token per step", price(inRecord("f16-one", func(r *record.Record) { r.Servers[0].LargestStep = 2 })), 1,
			[]string{"a price was given"}},
		{"speed files alone", func(s *set) { s.records = nil }, 1, []string{"there is no table"}},
	})
}

// folder writes an honest mac folder below a temporary folder results.
func folder(t *testing.T) (results, mac string) {
	t.Helper()
	results = filepath.Join(t.TempDir(), "results")
	return results, honest("mac").write(t, results)
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestOnDisk(t *testing.T) {
	results, mac := folder(t)
	put(t, filepath.Join(mac, "extra.json"), "{}")
	wants(t, Evidence(mac), "extra.json: unknown, the design does not list it")
	wants(t, Tables(mac), "extra.json: unknown")
	wants(t, Tables(results), "extra.json: unknown")

	results, mac = folder(t)
	mkdir(t, filepath.Join(results, "laptop"))
	put(t, filepath.Join(results, "larger"), "a file, not a folder")
	err := Tables(results)
	wants(t, err, "laptop: unknown, want the folders", "larger: unknown")
	if count(err) != 2 {
		t.Errorf("want 2 problems:\n%v", err)
	}

	_, mac = folder(t)
	link := filepath.Join(mac, "q8_0-one.json")
	if err := os.Rename(link, filepath.Join(filepath.Dir(mac), "kept.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../kept.json", link); err != nil {
		t.Fatal(err)
	}
	wants(t, Evidence(mac), "q8_0-one.json: not a plain file", "q8_0-one.json is missing")

	_, mac = folder(t)
	put(t, filepath.Join(mac, "f16-one.json"), "{}")
	put(t, filepath.Join(mac, "f16-speed.json"), "not JSON")
	err = Evidence(mac)
	wants(t, err, "f16-one.json: reading the results file", "f16-speed.json: reading the speed file")
	wants(t, Tables(mac), "f16-one.txt: making the table again")
}

func TestNoResults(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "results")
	mkdir(t, empty)
	wants(t, Tables(empty), "is empty: there are no results")
	mac := filepath.Join(empty, "mac")
	mkdir(t, mac)
	wants(t, Evidence(mac), "is empty", "q8_0-normal.json is missing", "f16-speed.json is missing")
	wants(t, Milestone1(mac), "is empty")
	wants(t, Tables(mac), "is empty")
	wants(t, Tables(empty), "is empty")

	gone := filepath.Join(t.TempDir(), "mac")
	wants(t, Evidence(gone), "reading the folder of results")
	wants(t, Tables(gone), "reading the folder of results")
	wants(t, Tables(filepath.Join(t.TempDir(), "results")), "reading the folder of results")

	other := t.TempDir()
	wants(t, Evidence(other), "is called mac, runner or larger")
	wants(t, Milestone1(other), "is called mac, runner or larger", "of the folder mac")
	wants(t, Tables(other), "want the folder results")
	// An honest folder of the runner does not stand for the Mac.
	runner := honest("runner").write(t, t.TempDir())
	err := Milestone1(runner)
	wants(t, err, `of the folder mac, not of "runner"`)
	if count(err) != 1 {
		t.Errorf("want 1 problem:\n%v", err)
	}
}

// A name such as "." is that of the folder it stands for.
func TestFolderName(t *testing.T) {
	dir := honest("larger").write(t, t.TempDir())
	t.Chdir(dir)
	if err := Evidence("."); err != nil {
		t.Error(err)
	}
}

// What a speed file and a results file must share before a price goes under the
// table of the one.
func TestOtherSubject(t *testing.T) {
	for want, change := range map[string][]func(*record.Head){
		"build":                {func(h *record.Head) { h.Servers[1].Build = "build : b9999" }},
		"model or server file": {func(h *record.Head) { h.Files[3].SHA256 = "0000" }},
		"question set": {func(h *record.Head) { h.QuestionsSHA256 = "00" },
			func(h *record.Head) { h.Questions = 47 }, func(h *record.Head) { h.Length = 127 }},
		"command": {dropFlag},
		"processor or system": {func(h *record.Head) { h.Processor = "Other" },
			func(h *record.Head) { h.System = "linux amd64" }},
	} {
		for i, plant := range change {
			head := func() record.Head {
				h := honestHead("f16")
				addServer(&h, 1, 4096)
				addServer(&h, 1, 4096)
				return h
			}
			planted := head()
			plant(&planted)
			if got := otherSubject(head(), planted); got != want {
				t.Errorf("%s, plant %d: got %q", want, i, got)
			}
			if got := otherSubject(head(), head()); got != "" {
				t.Errorf("the same head gives %q", got)
			}
		}
	}
}
