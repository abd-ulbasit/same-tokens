package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What passes says so.
func TestPassingCheck(t *testing.T) {
	var out, errs strings.Builder
	if code := run([]string{"tables", "../../results"}, &out, &errs); code != 0 || out.String() != "ok      gate tables ../../results\n" {
		t.Errorf("exit %d, out %q, errors:\n%s", code, out.String(), errs.String())
	}
}

// A note is printed, also when the check fails.
func TestMilestone5Notes(t *testing.T) {
	dir := t.TempDir()
	for _, folder := range []string{"engine-mac", "engine-runner"} {
		if err := os.Mkdir(filepath.Join(dir, folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var out, errs strings.Builder
	code := run([]string{"milestone-5", dir}, &out, &errs)
	if code != 1 || !strings.HasPrefix(out.String(), "note    ") || !strings.Contains(out.String(), "there is no price") {
		t.Errorf("exit %d, out %q, errors:\n%s", code, out.String(), errs.String())
	}
}

func TestExitCodes(t *testing.T) {
	// A folder results with a folder mac that holds nothing.
	mac := filepath.Join(t.TempDir(), "mac")
	if err := os.Mkdir(mac, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		code int
		said string
	}{
		{nil, 2, "usage:"},
		{[]string{"evidence"}, 2, "usage:"},
		{[]string{"evidence", mac, mac}, 2, "usage:"},
		{[]string{"publish", mac}, 2, "usage:"},
		{[]string{"evidence", mac}, 1, "q8_0-normal.json is missing"},
		{[]string{"milestone-1", mac}, 1, "f16-speed.json is missing"},
		{[]string{"tables", mac}, 1, "is empty"},
		{[]string{"milestone-5", mac}, 1, "reading the reference in reference"},
		{[]string{"tables", mac}, 1, "gate tables " + mac + ": FAILED"},
		{[]string{"vllm", mac}, 1, "float32.json is missing"},
	} {
		var out, errs strings.Builder
		if code := run(c.args, &out, &errs); code != c.code || !strings.Contains(errs.String(), c.said) || out.Len() != 0 {
			t.Errorf("%q: exit %d, out %q, errors:\n%s", c.args, code, out.String(), errs.String())
		}
	}
}
