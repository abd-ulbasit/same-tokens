package gate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func remove(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// The one folder with all its files, through every command.
func TestHonestOnDisk(t *testing.T) {
	results := filepath.Join(t.TempDir(), "results")
	mac := honest("mac").write(t, results)
	larger := honest("larger").write(t, results)
	put(t, filepath.Join(results, "README.md"), "words about the files")
	problemsAre(t, Evidence(mac), nil)
	problemsAre(t, Milestone1(mac), nil)
	problemsAre(t, Evidence(larger), nil)
	problemsAre(t, Tables(results), nil)
	// A name such as "." is that of the folder it stands for.
	t.Chdir(larger)
	problemsAre(t, Evidence("."), nil)

	// A number of the PRD, through the files.
	s := honest("mac")
	change(s.records["f16-one"], iFirst)
	planted := s.write(t, t.TempDir())
	problemsAre(t, Milestone1(planted), []string{filepath.Join(planted, "f16-one.json") + ": with one token per step"})

	// Evidence decides about what it read.
	l := honest("larger")
	l.records["q8_0-normal"].Processor = ""
	planted = l.write(t, t.TempDir())
	problemsAre(t, Evidence(planted), []string{filepath.Join(planted, "q8_0-normal.json") + ": the processor is not recorded"})
}

func TestFolder(t *testing.T) {
	mac := mkdir(t, filepath.Join(t.TempDir(), "mac"))
	put(t, filepath.Join(mac, "f16-one.json"), "{}")
	var missing []string
	for _, name := range strings.Fields("q8_0-normal.json q8_0-normal.txt q8_0-one.json q8_0-one.txt q8_0-speed.json " +
		"f16-normal.json f16-normal.txt f16-one.txt f16-speed.json") {
		missing = append(missing, mac+": "+name+" is missing")
	}
	problemsAre(t, Evidence(mac), append(missing, filepath.Join(mac, "f16-one.json")+": reading the results file"))

	dir := honest("larger").write(t, t.TempDir())
	extra := filepath.Join(dir, "extra.json")
	put(t, extra, "{}")
	mkdir(t, filepath.Join(dir, "more"))
	unknown := []string{extra + ": unknown, the design does not list it",
		filepath.Join(dir, "more") + ": unknown, the design does not list it"}
	problemsAre(t, Evidence(dir), unknown)
	problemsAre(t, Tables(dir), unknown)

	dir = honest("larger").write(t, t.TempDir())
	data, text := filepath.Join(dir, "q8_0-normal.json"), filepath.Join(dir, "q8_0-normal.txt")
	kept := filepath.Join(filepath.Dir(dir), "kept.json")
	if err := os.Rename(data, kept); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(kept, data); err != nil {
		t.Fatal(err)
	}
	problemsAre(t, Evidence(dir), []string{data + ": not a plain file", dir + ": q8_0-normal.json is missing"})
	problemsAre(t, Tables(dir), []string{data + ": not a plain file", dir + ": q8_0-normal.txt has no results file q8_0-normal.json"})
	if err := os.Remove(data); err != nil {
		t.Fatal(err)
	}
	put(t, data, "not JSON")
	problemsAre(t, Evidence(dir), []string{data + ": reading the results file"})
	problemsAre(t, Tables(dir), []string{text + ": making the table again: reading the results file"})
}

func TestNoResults(t *testing.T) {
	results := mkdir(t, filepath.Join(t.TempDir(), "results"))
	empty := results + " is empty: there are no results"
	problemsAre(t, Tables(results), []string{empty})
	larger := mkdir(t, filepath.Join(results, "larger"))
	empty = larger + " is empty: there are no results"
	problemsAre(t, Evidence(larger), []string{empty, larger + ": q8_0-normal.json is missing", larger + ": q8_0-normal.txt is missing"})
	problemsAre(t, Tables(larger), []string{empty})
	problemsAre(t, Tables(results), []string{empty})

	gone := filepath.Join(t.TempDir(), "larger")
	problemsAre(t, Evidence(gone), []string{"reading the folder of results", gone + ": q8_0-normal.json is missing",
		gone + ": q8_0-normal.txt is missing"})
	problemsAre(t, Tables(gone), []string{"reading the folder of results"})
	problemsAre(t, Tables(filepath.Join(t.TempDir(), "results")), []string{"reading the folder of results"})

	other := t.TempDir()
	notFolder := other + ": a folder of results is called mac, runner or larger, not"
	problemsAre(t, Evidence(other), []string{notFolder})
	problemsAre(t, Milestone1(other), []string{other + ": milestone 1 asks its numbers of the folder mac, not of", notFolder})
	problemsAre(t, Tables(other), []string{other + ": want the folder results, mac, runner, larger, engine-mac, engine-runner or vllm, not"})

	results = mkdir(t, filepath.Join(t.TempDir(), "results"))
	mkdir(t, filepath.Join(results, "README.md"))
	put(t, filepath.Join(results, "larger"), "a file, not a folder")
	put(t, filepath.Join(results, "notes.md"), "")
	var want []string
	for _, name := range []string{"README.md", "larger", "notes.md"} {
		want = append(want, filepath.Join(results, name)+": unknown, want the folders mac, runner, larger, engine-mac, engine-runner and vllm")
	}
	problemsAre(t, Tables(results), want)
}

func TestTablesOnDisk(t *testing.T) {
	edited := func(name, old, new string) func(*set) {
		return func(s *set) {
			s.edit[name] = func(text string) string { return strings.Replace(text, old, new, 1) }
		}
	}
	// price keeps the one-token table of f16 and its speed file.
	price := func(plant func(*set)) func(*set) {
		return func(s *set) {
			for name := range s.records {
				if name != "f16-one" {
					delete(s.records, name)
				}
			}
			delete(s.speeds, "q8_0-speed")
			plant(s)
		}
	}
	const small, big = "q8_0-normal", "f16-one"
	for name, c := range map[string]struct {
		folder string
		plant  func(*set)
		want   []string // after the folder's path
	}{
		"a number edited": {"larger", edited(small, "1 of 48", "2 of 48"),
			[]string{"/q8_0-normal.txt: not the table that q8_0-normal.json gives: it was edited, or made by another version"}},
		"txt without json": {"larger", func(s *set) { s.without = []string{small + ".json"} },
			[]string{": q8_0-normal.txt has no results file q8_0-normal.json"}},
		"json without txt": {"larger", func(s *set) { s.without = []string{small + ".txt"} },
			[]string{": q8_0-normal.json has no table q8_0-normal.txt"}},
		"honest price": {"mac", price(func(*set) {}), nil},
		"a price edited": {"mac", price(edited(big, "normal is 2", "normal is 9")),
			[]string{"/f16-one.txt: not the table"}},
		"no speed file": {"mac", price(func(s *set) { s.without = []string{"f16-speed.json"} }),
			[]string{"/f16-one.txt: making the table again: open "}},
		"speed of another build": {"mac", price(func(s *set) {
			servers("f16-speed", func(s *record.Server) { s.Build = "b" })(s)
		}), []string{"/f16-one.txt: making the table again: "}},
		"speed files alone": {"mac", func(s *set) { s.records = nil }, []string{": there is no table"}},
		"one speed file alone": {"mac", func(s *set) {
			s.records = nil
			delete(s.speeds, "q8_0-speed")
		}, []string{": there is no table"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := honest(c.folder)
			c.plant(s)
			dir := s.write(t, t.TempDir())
			var want []string
			for _, line := range c.want {
				want = append(want, dir+line)
			}
			problemsAre(t, Tables(dir), want)
		})
	}
}
