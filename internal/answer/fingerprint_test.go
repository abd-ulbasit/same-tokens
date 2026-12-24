// This file holds one answer still over time and over machines: the fingerprints
// of the tiny model for its six committed questions, 24 tokens each, are in
// testdata/fingerprints.json and are compared exactly, on every processor that
// runs the tests. The other checks allow a small difference from the library, or
// compare one run with another on the same machine. Both would let every score
// move by its last bit.
//
// A change of that file means that some sum has changed: an order of additions, a
// rounding step, the way a number is rounded to float32. Then every fingerprint
// ever written down is out of date, so it is never made again to get a test green.
// Only when the sums are meant to change, or the tiny model is:
//
//	go test ./internal/answer -run '^TestFingerprintOfTiny$' -args -write-fingerprints
//
// That run writes the file, fails, and so cannot be taken for a comparison. It
// refuses on any other processor than the one the file was made on.
//
// If it were wrong, the same question could give other bits on another processor,
// or after a change to the code, and no test would say so.
package answer

import (
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

var writeFingerprints = flag.Bool("write-fingerprints", false, "write testdata/fingerprints.json again, on purpose")

const fingerprintFile = "testdata/fingerprints.json"

// fingerprints is the committed file: one list of 24 for each of the questions.
type fingerprints struct {
	Questions [][]string `json:"questions"`
}

func TestFingerprintOfTiny(t *testing.T) {
	m, questions := tiny(t)
	var got fingerprints
	for i, q := range questions {
		result, err := Run(m, pool(16, 5), q.Prompt, Settings{Length: 24, Threads: 1})
		if err != nil {
			t.Fatalf("question %d: %v", i+1, err)
		}
		got.Questions = append(got.Questions, result.Fingerprints)
	}
	if *writeFingerprints {
		write(t, got)
	}
	var want fingerprints
	readJSON(t, fingerprintFile, &want)
	if len(want.Questions) != len(got.Questions) {
		t.Fatalf("%s has %d questions, want %d", fingerprintFile, len(want.Questions), len(got.Questions))
	}
	for i, list := range want.Questions {
		if len(list) != 24 || len(got.Questions[i]) != 24 {
			t.Fatalf("question %d: %d fingerprints in %s and %d made, want 24",
				i+1, len(list), fingerprintFile, len(got.Questions[i]))
		}
		for n, w := range list {
			if g := got.Questions[i][n]; g != w {
				t.Fatalf("question %d, token %d: fingerprint %s, committed %s, on %s.\n"+
					"Some sum has changed: find the change that did it. Do not write the file again to get "+
					"this test green. The file was made on darwin/arm64: if the same code passes there and "+
					"fails on this processor, stop and look for the cause.", i+1, n+1, g, w, processor())
			}
		}
	}
}

// write puts one question on a line, and ends the test as failed.
func write(t *testing.T, got fingerprints) {
	t.Helper()
	if on := runtime.GOOS + "/" + runtime.GOARCH; on != "darwin/arm64" {
		t.Fatalf("not writing %s on %s: it is made on darwin/arm64 only", fingerprintFile, on)
	}
	var lines []string
	for _, list := range got.Questions {
		line, err := json.Marshal(list)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, string(line))
	}
	text := "{\"questions\": [\n" + strings.Join(lines, ",\n") + "\n]}\n"
	if err := os.WriteFile(fingerprintFile, []byte(text), 0o644); err != nil {
		t.Fatalf("writing %s: %v", fingerprintFile, err)
	}
	t.Fatalf("wrote %s on %s: nothing was compared. Run again without -write-fingerprints", fingerprintFile, processor())
}

// processor says where the test ran, as far as the standard library and the
// system can tell. Under emulation it names what is emulated.
func processor() string {
	name := runtime.GOOS + "/" + runtime.GOARCH
	if build, ok := debug.ReadBuildInfo(); ok {
		for _, s := range build.Settings {
			if s.Key == "GOAMD64" || s.Key == "GOARM64" {
				name += " " + s.Key + "=" + s.Value
			}
		}
	}
	switch runtime.GOOS {
	case "linux":
		info, _ := os.ReadFile("/proc/cpuinfo")
		for line := range strings.Lines(string(info)) {
			if key, value, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(key) == "model name" {
				return name + ", " + strings.TrimSpace(value)
			}
		}
	case "darwin":
		if out, err := exec.Command("sysctl", "-n", "machdep.cpu.brand_string").Output(); err == nil {
			return name + ", " + strings.TrimSpace(string(out))
		}
	}
	return name + ", processor name unknown"
}
