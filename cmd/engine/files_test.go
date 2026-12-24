package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// A run that report will not write stands for every failed write.
func TestKeepLeavesNothingWhenWritingFails(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run.json")
	err := keep(out, report.Run{SHA256: "short"})
	if err == nil || !strings.Contains(err.Error(), out) {
		t.Errorf("error %v", err)
	}
	if left, _ := filepath.Glob(out + "*"); len(left) != 0 {
		t.Errorf("left on disk: %v", left)
	}
}

// A file that appeared during the run stays, and so does the run.
func TestKeepDoesNotReplace(t *testing.T) {
	out := filepath.Join(t.TempDir(), "run.json")
	if err := os.WriteFile(out, []byte("another"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := keep(out, report.Run{SHA256: strings.Repeat("0", 64)})
	left, _ := filepath.Glob(out + ".tmp-*")
	if err == nil || len(left) != 1 || !strings.Contains(err.Error(), left[0]) {
		t.Errorf("error %v, temporary files %v", err, left)
	}
	if kept, err := os.ReadFile(out); err != nil || string(kept) != "another" {
		t.Errorf("the other file is now %q, %v", kept, err)
	}
}

// Two engines may be given one name. One run gets it, and the other is told: a
// check followed by a rename would let both end well, one run lost.
func TestKeepTwiceAtOnce(t *testing.T) {
	folder := t.TempDir()
	for round := range 500 {
		out := filepath.Join(folder, fmt.Sprintf("run-%d.json", round))
		start, ended := make(chan struct{}), make(chan error)
		for range 4 {
			go func() {
				<-start
				ended <- keep(out, report.Run{SHA256: strings.Repeat("0", 64)})
			}()
		}
		close(start)
		kept := 0
		for range 4 {
			if <-ended == nil {
				kept++
			}
		}
		if kept != 1 {
			t.Fatalf("round %d: %d runs were told they have the name", round, kept)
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
	var progress strings.Builder
	calls := 0
	o := options{
		model: tiny + "model.safetensors", sizeName: "tiny", sizes: engine.Tiny, threads: 1,
		ask: writeAsk(t, report.Ask{Length: 2, Questions: [][]int{{1}}}), out: out,
		load: func() (float64, error) {
			calls++
			if progress.Len() != 0 {
				t.Errorf("read after %q", progress.String())
			}
			return 2.5, nil
		},
	}
	if err := answerAsk(o, &progress); err != nil {
		t.Fatal(err)
	}
	var run report.Run
	readJSON(t, out, &run)
	if calls != 1 || run.Load != 2.5 {
		t.Errorf("read %d times, the run says %v", calls, run.Load)
	}
}
