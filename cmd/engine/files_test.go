package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// halfARun writes a piece of a run and fails, as on a full disk.
func halfARun(w io.Writer) error {
	if _, err := io.WriteString(w, `{"sha256":`); err != nil {
		return err
	}
	return errors.New("the disk is full")
}

func TestAFailedRunLeavesNoFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run.json")
	for what, fill := range map[string]func(io.Writer) error{
		"an error": halfARun,
		"a panic":  func(w io.Writer) error { _ = halfARun(w); panic("the engine broke") },
	} {
		err := func() (err error) {
			defer func() {
				if p := recover(); p != nil {
					err = fmt.Errorf("panic: %v", p)
				}
			}()
			return intoNewFile(out, fill)
		}()
		if err == nil {
			t.Errorf("%s: no error", what)
		}
		if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: the file stays: %v", what, err)
		}
	}
}

// JSON cannot hold the load, so this run cannot be written.
func TestARunThatCannotBeWrittenIsNoRun(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run.json")
	o := options{
		model: tiny + "model.safetensors", sizeName: "tiny", sizes: engine.Tiny, threads: 1,
		ask: writeAsk(t, report.Ask{Length: 2, Questions: [][]int{{1}}}), out: out,
		load: func() (float64, error) { return math.NaN(), nil },
	}
	err := answerAsk(o)
	if err == nil || !strings.Contains(err.Error(), "writing "+out+": ") || !strings.Contains(err.Error(), "NaN") {
		t.Errorf("%v", err)
	}
	if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file stays: %v", err)
	}
}

// The file is closed behind intoNewFile's back, so that its own Close fails.
func TestAFailedCloseIsNoRun(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run.json")
	err := intoNewFile(out, func(w io.Writer) error { return w.(*os.File).Close() })
	if err == nil || !strings.Contains(err.Error(), "writing "+out+": ") {
		t.Errorf("%v", err)
	}
	if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file stays: %v", err)
	}
}

// Whatever is under the name already stays, and nothing is calculated for it.
func TestWhatIsThereStays(t *testing.T) {
	folder := t.TempDir()
	file, sub := filepath.Join(folder, "file"), filepath.Join(folder, "folder")
	link, dangling := filepath.Join(folder, "link"), filepath.Join(folder, "dangling")
	err := errors.Join(os.WriteFile(file, []byte("another"), 0o600), os.Mkdir(sub, 0o700),
		os.Symlink("file", link), os.Symlink("nowhere", dangling))
	if err != nil {
		t.Fatal(err)
	}
	fill := func(io.Writer) error { t.Error("the run was begun"); return errors.New("begun") }
	for _, out := range []string{file, sub, link, dangling} {
		if err := intoNewFile(out, fill); err == nil || !strings.Contains(err.Error(), out+" exists already") {
			t.Errorf("%s: %v", out, err)
		}
		if _, err := os.Lstat(out); err != nil {
			t.Errorf("%s is gone: %v", out, err)
		}
	}
	if kept, err := os.ReadFile(file); err != nil || string(kept) != "another" {
		t.Errorf("the other file is now %q, %v", kept, err)
	}
	if _, err := os.Lstat(filepath.Join(folder, "nowhere")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file was made behind the link: %v", err)
	}
	out := filepath.Join(folder, "missing", "run.json")
	if err := intoNewFile(out, fill); err == nil || !strings.Contains(err.Error(), "cannot write "+out) {
		t.Errorf("%s: %v", out, err)
	}
}

// Somebody takes our file away during the run, and another one gets the name.
// That one is not ours: it stays, and we do not say that our run is there.
func TestAnotherFileUnderTheNameStays(t *testing.T) {
	for what, c := range map[string]struct {
		ends error
		said string
	}{
		"the run fails":   {errors.New("the disk is full"), "the disk is full"},
		"the run is done": {nil, "the run is lost"},
	} {
		out := filepath.Join(t.TempDir(), "run.json")
		err := intoNewFile(out, func(io.Writer) error {
			if err := errors.Join(os.Remove(out), os.WriteFile(out, []byte("another"), 0o600)); err != nil {
				t.Fatal(err)
			}
			return c.ends
		})
		if err == nil || !strings.Contains(err.Error(), c.said) {
			t.Errorf("%s: %v, want %q", what, err, c.said)
		}
		if kept, err := os.ReadFile(out); err != nil || string(kept) != "another" {
			t.Errorf("%s: the other file is now %q, %v", what, kept, err)
		}
	}
}

// Two engines may be given one name. One run gets it, and the other is told: a
// look followed by making the file would let both end well, one run lost.
func TestOneNameTwiceAtOnce(t *testing.T) {
	folder := t.TempDir()
	for round := range 500 {
		out := filepath.Join(folder, fmt.Sprintf("run-%d.json", round))
		start, ended := make(chan struct{}), make(chan error)
		for n := range 4 {
			go func() {
				<-start
				ended <- intoNewFile(out, func(w io.Writer) error {
					_, err := fmt.Fprint(w, n)
					return err
				})
			}()
		}
		close(start)
		kept := 0
		for range 4 {
			if <-ended == nil {
				kept++
			}
		}
		if whole, err := os.ReadFile(out); kept != 1 || len(whole) != 1 {
			t.Fatalf("round %d: %d runs were told they have the name, the file is %q, %v", round, kept, whole, err)
		}
	}
}

// sysctl writes the numbers as the user's language does, unless told otherwise.
func TestLoadAverageInGerman(t *testing.T) {
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	if _, err := loadAverage(thisSystem); err != nil {
		t.Error(err)
	}
}

func TestParseLoad(t *testing.T) {
	for text, want := range map[string]float64{
		"{ 2.70 2.81 2.90 }\n":         2.70, // macOS: sysctl -n vm.loadavg
		"0.52 0.58 0.59 1/389 12345\n": 0.52, // Linux: /proc/loadavg
		"{ 0.00 0.10 0.20 }":           0,
		"{ 103.5 50.00 20.00 }\n":      103.5,
	} {
		if got, err := parseLoad(text); err != nil || got != want {
			t.Errorf("%q: %v, %v, want %v", text, got, err, want)
		}
	}
	for _, text := range []string{"", "{ }", "2.5", "{ a b c }", "{ -1 0 0 }", "NaN 0 0", "+Inf 0 0", "{ 2,70 2,81 2,90 }"} {
		if got, err := parseLoad(text); err == nil {
			t.Errorf("%q: taken as %v", text, got)
		}
	}
}

func TestLoadAverage(t *testing.T) {
	if load, err := loadAverage(thisSystem); err != nil || load < 0 {
		t.Errorf("on this system: %v, %v", load, err)
	}
	if load, err := loadAverage("plan9"); err == nil {
		t.Errorf("on a system where it cannot be read: %v", load)
	}
}

// The speed rule reads the load from before the run: our own run must not be in it.
func TestLoadIsReadBeforeTheFirstQuestion(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run.json")
	// The clock of a question starts before anything is done for it.
	clock, calls := 0, 0
	now = func() time.Time { clock++; return time.Now() }
	defer func() { now = time.Now }()
	o := options{
		model: tiny + "model.safetensors", sizeName: "tiny", sizes: engine.Tiny, threads: 1,
		ask: writeAsk(t, report.Ask{Length: 2, Questions: [][]int{{1}}}), out: out,
		load: func() (float64, error) {
			calls++
			if clock != 0 {
				t.Errorf("read after %d readings of the clock", clock)
			}
			return 2.5, nil
		},
	}
	if err := answerAsk(o); err != nil {
		t.Fatal(err)
	}
	var run report.Run
	readJSON(t, out, &run)
	if calls != 1 || run.Load != 2.5 || clock == 0 {
		t.Errorf("read %d times, the run says %v, the clock was read %d times", calls, run.Load, clock)
	}
}
