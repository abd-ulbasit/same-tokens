package main

// What a run measured must not be lost, and no file may take the place of another.

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func results(w io.Writer) error {
	_, err := io.WriteString(w, "measured")
	return err
}

// full is a results file whose folder takes nothing more, as on a full disk.
func full(t *testing.T) *newFile {
	t.Helper()
	file, err := reserve(filepath.Join(t.TempDir(), "out.json"))
	if err != nil {
		t.Fatal(err)
	}
	file.temp.Close() // every write to it fails now
	return file
}

func TestAFailedWriteGoesToTheLogs(t *testing.T) {
	logs := t.TempDir()
	file := full(t)
	err := file.keep(results, logs)
	found, _ := filepath.Glob(filepath.Join(logs, "*out.json"))
	if err == nil || len(found) != 1 || !strings.Contains(err.Error(), found[0]) {
		t.Fatalf("in the logs folder %v, and the error: %v", found, err)
	}
	if text, _ := os.ReadFile(found[0]); string(text) != "measured" {
		t.Errorf("it holds %q", text)
	}
	if left, _ := os.ReadDir(filepath.Dir(file.path)); len(left) != 0 {
		t.Errorf("left beside FILE: %v", left)
	}
}

func TestBothWritesFail(t *testing.T) {
	logs := filepath.Join(t.TempDir(), "gone")
	err := full(t).keep(results, logs)
	if err == nil || !strings.Contains(err.Error(), "out.json") || !strings.Contains(err.Error(), logs) {
		t.Errorf("want both failures: %v", err)
	}
}

// The logs folder may be on the same full disk. A part of a result reads like
// a broken run at best, so nothing of it may stay.
func TestAHalfWrittenFileIsNotKept(t *testing.T) {
	logs := t.TempDir()
	half := func(w io.Writer) error {
		_, err := io.WriteString(w, "meas")
		return errors.Join(err, errors.New("no space left"))
	}
	err := full(t).keep(half, logs)
	if left, _ := os.ReadDir(logs); err == nil || len(left) != 0 {
		t.Errorf("left in the logs folder: %v, error: %v", left, err)
	}
}

func TestAFileThatAppearsIsNotOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	file, err := reserve(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("another's"), 0o600); err != nil {
		t.Fatal(err)
	}
	temp := file.temp.Name()
	err = file.keep(results, t.TempDir())
	there, _ := os.ReadFile(path)
	kept, _ := os.ReadFile(temp)
	if err == nil || !strings.Contains(err.Error(), temp) || string(there) != "another's" || string(kept) != "measured" {
		t.Errorf("FILE %q, temporary %q, error: %v", there, kept, err)
	}
}

// The two speeds are told apart by their place alone, so each has its own number.
func TestThePriceAsPrinted(t *testing.T) {
	var out strings.Builder
	price := judge.Price{Normal: 200, One: 100, Ratio: 2, Low: 1.5, High: 2.5}
	if err := printPrice(&out, record.Head{}, 512, price); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"normal is 2.00 times as fast (1.50 to 2.50)\n", "200.0 normal, 100.0 with 1\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
}

func TestTheDefaultsAreTheDesigns(t *testing.T) {
	o, err := parseOptions("run", []string{"-o", "f", "-limit", "1", "-memory", "1", "-low-memory", "1", "--", "x"})
	p := o.plan
	if err != nil || o.questions != "questions/48.json" || p.Length != 128 || p.AtOnce != 8 ||
		len(p.Cuts) != 3 || p.Cuts[0] != 32 || p.Cuts[1] != 64 || p.Cuts[2] != 96 ||
		p.StartLimit.Minutes() != 5 || p.AnswerLimit.Minutes() != 10 {
		t.Errorf("%+v %v", o, err)
	}
}

func TestExactlyEnoughMemoryIsEnough(t *testing.T) {
	o, err := parseOptions("run", []string{"-o", "f", "-limit", "8", "-memory", "133", "-low-memory", "8", "--",
		"x", "{port}", "{memory}", "{limit}"})
	if err != nil {
		t.Fatal(err)
	}
	asked := [][]int{{1, 2, 3}, {1, 2, 3, 4, 5}} // 5 and an answer of 128
	if err := checkStart(o, asked); err != nil {
		t.Error(err)
	}
	o.plan.Memory--
	if err := checkStart(o, asked); err == nil || !strings.Contains(err.Error(), "-memory 132") {
		t.Errorf("one too few: %v", err)
	}
}
