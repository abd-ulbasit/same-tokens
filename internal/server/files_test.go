package server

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

// tree makes the files in a new folder. A text that starts with "->" makes a
// link. Every file may be run.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		err := os.MkdirAll(filepath.Dir(path), 0o700)
		if target, ok := strings.CutPrefix(text, "->"); ok {
			err = errors.Join(err, os.Symlink(target, path))
		} else {
			err = errors.Join(err, os.WriteFile(path, []byte(text), 0o700))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func listed(name, text string) record.File {
	return record.File{Name: name, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(text)))}
}

func wantFiles(t *testing.T, command []string, want ...record.File) {
	t.Helper()
	got, err := Files(command)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Files(%q) =\n%v\nwant\n%v", command, got, want)
	}
}

func TestFilesListsTheProgramItsLibrariesAndTheNamedFiles(t *testing.T) {
	dir := tree(t, map[string]string{
		"bin/server":             "program",
		"bin/libllama.0.1.dylib": "llama",
		"bin/libllama.dylib":     "->libllama.0.1.dylib",
		"bin/libggml.so.0.9":     "ggml",
		"bin/libggml.so":         "->libggml.so.0.9",
		"bin/libggml-cpu-m1.so":  "backend",
		"bin/other-tool":         "not a library",
		"bin/notes.so.txt":       "not a library either",
		"bin/sub/deeper.so":      "not beside the program",
		"models/q8.gguf":         "model",
		"models/draft.gguf":      "draft",
		"models/link.gguf":       "->q8.gguf",
	})
	bin, models := filepath.Join(dir, "bin"), filepath.Join(dir, "models")
	wantFiles(t, []string{
		filepath.Join(bin, "server"),
		"-m", filepath.Join(models, "link.gguf"), // hashed: what it leads to
		"--draft=" + filepath.Join(models, "draft.gguf"),
		"--port", "{port}", "-c", "{memory}", "--folder", models,
		"--missing=" + filepath.Join(models, "none"), strings.Repeat("long", 500),
		filepath.Join(models, "draft.gguf", "below-a-file"),
	},
		listed("draft.gguf", "draft"),
		listed("libggml-cpu-m1.so", "backend"),
		listed("libggml.so.0.9", "ggml"),
		listed("libllama.0.1.dylib", "llama"),
		listed("link.gguf", "model"),
		listed("server", "program"),
	)
}

func TestFilesFindsTheProgramAsTheShellDoes(t *testing.T) {
	dir := tree(t, map[string]string{
		"real/server-1.0": "program",
		"real/libx.so":    "library",
		"path/server":     "->../real/server-1.0",
	})
	t.Setenv("PATH", filepath.Join(dir, "path"))
	// Found through PATH, then through the link: the libraries are beside the
	// real program.
	wantFiles(t, []string{"server", "{port}"}, listed("libx.so", "library"), listed("server", "program"))
}

// Debian and Ubuntu link the loader of the system into /usr/bin. A server that is
// installed there is no worse for it, and the list says which loader it was.
func TestFilesTakesTheLoaderFromItsOwnFolder(t *testing.T) {
	dir := tree(t, map[string]string{
		"usr/bin/server":          "program",
		"usr/bin/ld.so":           "->../lib/ld-linux.so.2",
		"usr/lib/ld-linux.so.2":   "loader",
		"usr/lib/libnobodys.so.1": "not beside the program",
	})
	wantFiles(t, []string{filepath.Join(dir, "usr/bin/server"), "{port}"},
		listed("ld.so", "loader"), listed("server", "program"))

	// In the folder of the server it is a library like any other.
	dir = tree(t, map[string]string{"server": "program", "ld.so": "->ld-2.so", "ld-2.so": "loader"})
	wantFiles(t, []string{filepath.Join(dir, "server")}, listed("ld-2.so", "loader"), listed("server", "program"))
}

func TestFilesAndNamesThatOccurTwice(t *testing.T) {
	dir := tree(t, map[string]string{
		"bin/server": "program", "bin/libx.so": "library",
		"same/libx.so": "library", "other/libx.so": "another library",
	})
	program := filepath.Join(dir, "bin", "server")
	// The same file named twice is one file.
	wantFiles(t, []string{program, program, filepath.Join(dir, "bin", "libx.so")},
		listed("libx.so", "library"), listed("server", "program"))
	// Two files, one name, the same bytes: the list still says what each name is.
	wantFiles(t, []string{program, filepath.Join(dir, "same", "libx.so")},
		listed("libx.so", "library"), listed("libx.so", "library"), listed("server", "program"))
}

func TestFilesRefusesWhatItCannotSay(t *testing.T) {
	dir := tree(t, map[string]string{
		"bin/server": "program", "bin/libx.so": "library",
		"other/libx.so":  "another library",
		"leads/server":   "program",
		"leads/liby.so":  "->../other/libx.so",
		"near/server":    "program",
		"near/ldx.so":    "->../other/libx.so",
		"broken/server":  "program",
		"broken/libz.so": "->nothing",
		"locked/model":   "model",
	})
	at := func(name string) string { return filepath.Join(dir, name) }
	if err := os.Chmod(at("locked/model"), 0); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		command []string
		want    string
	}{
		"no command":                 {nil, "empty"},
		"no program":                 {[]string{at("nothing")}, "nothing"},
		"two files, one name":        {[]string{at("bin/server"), at("other/libx.so")}, "libx.so"},
		"library from elsewhere":     {[]string{at("leads/server")}, "liby.so"},
		"nearly the loader's name":   {[]string{at("near/server")}, "ldx.so"},
		"library that leads nowhere": {[]string{at("broken/server")}, "libz.so"},
		"a file nobody may read":     {[]string{at("bin/server"), at("locked/model")}, "model"},
	}
	for name, c := range cases {
		if name == "a file nobody may read" && os.Getuid() == 0 {
			continue // root may read everything
		}
		files, err := Files(c.command)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Files = %v, %v; want an error with %q", name, files, err, c.want)
		}
	}
}
