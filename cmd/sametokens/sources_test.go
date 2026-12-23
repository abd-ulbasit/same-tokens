package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// The tests here run commands built with "go build", which "go test" knows
// nothing of: a change to main.go, or to the fake server, would leave the cached
// "ok" in place. It does record the files a test reads, so this one reads every
// source file that goes into the two commands.
func TestSourcesAreSeenByTheTestCache(t *testing.T) {
	read := 0
	for _, root := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" {
				return err
			}
			read++
			_, err = os.ReadFile(path)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if read == 0 {
		t.Fatal("no source file found")
	}
}
