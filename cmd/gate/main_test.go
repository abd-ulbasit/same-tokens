package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	} {
		var out, errs strings.Builder
		if code := run(c.args, &out, &errs); code != c.code || !strings.Contains(errs.String(), c.said) || out.Len() != 0 {
			t.Errorf("%q: exit %d, out %q, errors:\n%s", c.args, code, out.String(), errs.String())
		}
	}
}
