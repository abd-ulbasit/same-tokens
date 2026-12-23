package gate

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func TestQuestionsSum(t *testing.T) {
	data, err := os.ReadFile("../../questions/48.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != questionsSHA256 {
		t.Errorf("questions/48.json has sha256 %s, the gate expects %s", got, questionsSHA256)
	}
}

func TestHonest(t *testing.T) {
	results := filepath.Join(t.TempDir(), "results")
	for _, name := range []string{"mac", "runner", "larger"} {
		dir := honest(name).write(t, results)
		if err := Evidence(dir); err != nil {
			t.Errorf("evidence %s: %v", name, err)
		}
	}
	if err := Milestone1(filepath.Join(results, "mac")); err != nil {
		t.Errorf("milestone-1: %v", err)
	}
	if err := Tables(results); err != nil {
		t.Errorf("tables: %v", err)
	}
}

// wants checks that each of these texts is in the problems.
func wants(t *testing.T, err error, texts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("passed, want problems with %q", texts)
	}
	for _, text := range texts {
		if !strings.Contains(err.Error(), text) {
			t.Errorf("no problem with %q in:\n%v", text, err)
		}
	}
}

// count is the number of problems, not of lines.
func count(err error) int {
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return 0
	}
	return len(joined.Unwrap())
}

type planted struct {
	name  string
	plant func(*set)
	// problems is how many there must be, so that a plant fails for its own
	// reason and nothing else.
	problems int
	texts    []string
}

func run(t *testing.T, folder string, check func(*testing.T, *set) error, cases []planted) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := honest(folder)
			c.plant(s)
			err := check(t, s)
			wants(t, err, c.texts...)
			if got := count(err); c.problems >= 0 && got != c.problems {
				t.Errorf("%d problems, want %d:\n%v", got, c.problems, err)
			}
		})
	}
}

// onDisk writes the folder and lets check read it.
func onDisk(check func(string) error) func(*testing.T, *set) error {
	return func(t *testing.T, s *set) error { return check(s.write(t, t.TempDir())) }
}

func inMemory(_ *testing.T, s *set) error { return asRead(s) }

// Reading the big files is slow with the race detector. So the rules that ask
// the judge are planted in memory too, and one plant of each goes through the
// files.
func refusalsInMemory(_ *testing.T, s *set) error {
	var p problems
	for _, r := range s.results() {
		counts(r, &p)
	}
	return errors.Join(p...)
}

// inRecord and inSpeed plant in one file.
func inRecord(name string, plant func(*record.Record)) func(*set) {
	return func(s *set) { plant(s.records[name]) }
}

func inSpeed(name string, plant func(*record.Speed)) func(*set) {
	return func(s *set) { plant(s.speeds[name]) }
}

// everyHead plants the same in all files, where comparing them cannot help.
func everyHead(plant func(*record.Head)) func(*set) {
	return func(s *set) {
		for _, r := range s.records {
			plant(&r.Head)
		}
		for _, sp := range s.speeds {
			plant(&sp.Head)
		}
	}
}

func without(names ...string) func(*set) {
	return func(s *set) { s.without = names }
}

func dropFlag(h *record.Head) {
	at := slices.Index(h.Command, "-kvu")
	h.Command = slices.Delete(slices.Clone(h.Command), at, at+1)
}

func TestMissing(t *testing.T) {
	run(t, "mac", onDisk(Evidence), []planted{
		{"speed file", without("q8_0-speed.json"), 1, []string{"q8_0-speed.json is missing"}},
		{"a table", without("f16-one.txt"), 1, []string{"f16-one.txt is missing"}},
		{"two, both listed", without("f16-one.json", "q8_0-normal.json"), 2,
			[]string{"f16-one.json is missing", "q8_0-normal.json is missing"}},
		{"a together run", inRecord("f16-normal", func(r *record.Record) {
			r.Runs = slices.Delete(r.Runs, iSecond, iSecond+1)
		}), 2, []string{`the row "together" (cut 0, run 1) is refused (missing)`, "run 2) is refused (missing)"}},
	})
}

func TestRefused(t *testing.T) {
	run(t, "mac", onDisk(Evidence), []planted{
		{"a row, through the files", inRecord("f16-one", func(r *record.Record) { r.Runs[iLow].After.Pushed = r.Runs[iLow].Before.Pushed }), 1,
			[]string{"f16-one.json: the row \"too little memory\""}},
	})
	run(t, "mac", refusalsInMemory, []planted{
		{"the speed", inSpeed("f16-speed", func(s *record.Speed) { s.Rounds[1].Run.Seconds = 9 }), 1,
			[]string{"f16-speed.json: the speed result is refused (too-noisy)"}},
		{"a row", inRecord("f16-one", func(r *record.Record) { r.Runs[iLow].After.Pushed = r.Runs[iLow].Before.Pushed }), 1,
			[]string{"f16-one.json: the row \"too little memory\"", "not-pushed-out"}},
		{"alone, again differs", inRecord("f16-one", func(r *record.Record) { change(r, 1) }), 10,
			[]string{"control-changed"}},
	})
}

func TestSameExperiment(t *testing.T) {
	run(t, "mac", inMemory, []planted{
		{"one library", inRecord("f16-one", func(r *record.Record) { r.Files[1].SHA256 = "0000" }), 1,
			[]string{"f16-one.json: the server's files are not those of", "differing: libllama.dylib"}},
		{"a library more", inSpeed("f16-speed", func(s *record.Speed) {
			s.Files = slices.Insert(s.Files, 0, record.File{Name: "libextra.dylib", SHA256: "1111"})
		}), 1, []string{"differing: libextra.dylib"}},
		{"another build", inRecord("f16-one", func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Build = "build : b9999"
			}
		}), 1, []string{"b9999", "not one build"}},
		{"one server of another processor library", inSpeed("q8_0-speed", func(s *record.Speed) {
			for i := range s.Servers {
				s.Servers[i].Backend = "libother"
			}
		}), 1, []string{"libother"}},
		{"system info", inSpeed("f16-speed", func(s *record.Speed) {
			for i := range s.Servers {
				s.Servers[i].Info = "system_info: y"
			}
		}), 1, []string{"system_info: y"}},
		{"no build", everyHead(func(h *record.Head) {
			for i := range h.Servers {
				h.Servers[i].Build = ""
			}
		}), 6,
			[]string{"a server's build is not recorded"}},
		{"processor", inRecord("f16-one", func(r *record.Record) { r.Processor = "Other" }), 1,
			[]string{`the processor is "Other"`}},
		{"system", inSpeed("f16-speed", func(s *record.Speed) { s.System = "linux amd64" }), 1,
			[]string{`the system is "linux amd64"`}},
		{"model of one format", inRecord("f16-one", func(r *record.Record) { r.Files[3].SHA256 = "0000" }), 1,
			[]string{"f16-one.json: the model's sha256 is not that in"}},
		{"one model for both formats", everyHead(func(h *record.Head) { h.Files[3].SHA256 = "aaaa" }), 3,
			[]string{"the sha256 of the other format's"}},
		{"model not listed", inRecord("f16-one", func(r *record.Record) { r.Files = r.Files[:3] }), 1,
			[]string{"f16-one.json: the list of files does not hold the model once"}},
		{"model listed twice", inRecord("f16-one", func(r *record.Record) { r.Files = append(r.Files, r.Files[3]) }), 1,
			[]string{"does not hold the model once"}},
	})
}
