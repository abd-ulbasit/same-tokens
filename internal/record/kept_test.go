package record

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The results of the project are files of this package. Each is read as what it
// is, written again and compared: a new version of the code must not change a
// byte of what was measured before it.

// again reads a file as the kind its name says, and writes it once more.
func again(path string, data []byte) ([]byte, error) {
	in, out := bytes.NewReader(data), &bytes.Buffer{}
	var err error
	switch {
	case strings.HasSuffix(path, "-speed.json"):
		var s Speed
		if s, err = ReadSpeed(in); err == nil {
			err = WriteSpeed(out, s)
		}
	case filepath.Base(path) == "price.json" || filepath.Base(filepath.Dir(path)) == "price":
		var p Price
		if p, err = ReadPrice(in); err == nil {
			err = WritePrice(out, p)
		}
	default:
		var r Record
		if r, err = Read(in); err == nil {
			err = Write(out, r)
		}
	}
	return out.Bytes(), err
}

// kept lists the files of this package below a copy of the repository: all of
// results/, and from docs/evidence/ the prices and the tables of vLLM. The other
// runs there are files of internal/report, and its test reads them.
func kept(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(filepath.Join(root, "results"), func(path string, _ fs.DirEntry, err error) error {
		if err == nil && filepath.Ext(path) == ".json" {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, folder := range []string{"price", "vllm"} {
		more, err := filepath.Glob(filepath.Join(root, "docs/evidence", folder, "*.json"))
		if err != nil {
			return nil, err
		}
		files = append(files, more...)
	}
	return files, nil
}

// The new fields are left out when empty: the first files in results/ were made
// before them, and must keep every byte.
func TestCommittedFilesKeepTheirBytes(t *testing.T) {
	files, err := kept("../..")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, path := range files {
		seen[strings.TrimPrefix(filepath.ToSlash(filepath.Dir(path)), "../../")]++
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := again(path, data); err != nil || !bytes.Equal(got, data) {
			t.Errorf("%s: written again it differs: %v", path, err)
		}
	}
	// So many were there when milestone 5 ended. Fewer would mean that a file is gone or not looked at.
	for folder, want := range map[string]int{
		"results/mac": 6, "results/runner": 6, "results/larger": 1, "results/engine-mac": 3, "results/engine-runner": 3,
		"results/vllm": 2, "docs/evidence/price": 1, "docs/evidence/vllm": 1,
	} {
		if seen[folder] < want {
			t.Errorf("%d files of %s, want %d or more", seen[folder], folder, want)
		}
	}
}

// A file of each kind, under names that are in the repository or come next.
func TestEachFileIsReadAsItsKind(t *testing.T) {
	table, speed, price := written(t, fullRecord()), writtenSpeed(t, fullSpeed()), writtenPrice(t, fullPrice())
	for path, data := range map[string][]byte{
		"results/mac/q8_0-one.json":              table,
		"results/mac/q8_0-speed.json":            speed,
		"results/engine-mac/safe.json":           table,
		"results/engine-mac/price.json":          price,
		"docs/evidence/price/runner-2.json":      price,
		"docs/evidence/vllm/auto-refused-1.json": table,
	} {
		if got, err := again(path, data); err != nil || !bytes.Equal(got, data) {
			t.Errorf("%s: %v", path, err)
		}
	}
	if _, err := again("results/engine-mac/price.json", table); err == nil {
		t.Error("a table was taken for a price")
	}
}

func TestNoFileOfAnyKindIsLeftOut(t *testing.T) {
	root := t.TempDir()
	want := []string{"docs/evidence/price/p.json", "docs/evidence/vllm/v.json", "results/a/price.json", "results/a/x.json", "results/b/c/y.json"}
	for _, name := range append([]string{"results/a/x.txt", "docs/evidence/vllm/v.txt", "docs/evidence/together/t.json"}, want...) {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := kept(root)
	if err != nil {
		t.Fatal(err)
	}
	for i := range got {
		if got[i], err = filepath.Rel(root, got[i]); err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("found %v, want %v", got, want)
	}
}
