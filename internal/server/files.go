package server

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// library matches the names of dylibs and shared objects, with or without a
// version. llama.cpp's backends, which it loads while running, are among them.
var library = regexp.MustCompile(`\.dylib$|\.so(\.[0-9]+)*$`)

// loader is the name under which Debian and Ubuntu link the loader of the system
// into /usr/bin. It is no part of a server that is installed there.
const loader = "ld.so"

// Files lists the files that make up the server of command: the program, found
// through PATH when needed, every file that an argument names, and every library
// beside the program. A link is never hashed, only the file it leads to. A
// program or named file keeps the name the command gave it. Names are base names,
// sorted. It is an error when one name would stand for two different files.
//
// The program is the one the command names. For a wrapper script the list holds
// the script and what lies beside it, not the real program or its libraries. A
// server that is installed for the whole system often has its libraries in
// another folder: they are not in the list, and nothing says so.
func Files(command []string) ([]record.File, error) {
	paths, err := paths(command)
	if err != nil {
		return nil, fmt.Errorf("list the files of %q: %w", command, err)
	}
	var files []record.File
	for path, name := range paths {
		sum, err := hash(path)
		if err != nil {
			return nil, fmt.Errorf("list the files of %q: %w", command, err)
		}
		files = append(files, record.File{Name: name, SHA256: sum})
	}
	slices.SortFunc(files, func(a, b record.File) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.SHA256, b.SHA256))
	})
	for i := 1; i < len(files); i++ {
		if files[i-1].Name == files[i].Name && files[i-1].SHA256 != files[i].SHA256 {
			return nil, fmt.Errorf("list the files of %q: two different files are called %s", command, files[i].Name)
		}
	}
	return files, nil
}

// paths maps the real path of every file to the name it is listed under, so
// that a file that is reached in two ways is listed once.
func paths(command []string) (map[string]string, error) {
	if len(command) == 0 {
		return nil, errors.New("the command is empty")
	}
	program, err := exec.LookPath(command[0])
	if err != nil {
		return nil, err
	}
	found := map[string]string{}
	real, err := filepath.EvalSymlinks(program)
	if err != nil {
		return nil, err
	}
	if err := addLibraries(found, filepath.Dir(real)); err != nil {
		return nil, err
	}
	// The named files and the program come last: their names win.
	for _, arg := range command[1:] {
		if err := addNamed(found, arg); err != nil {
			return nil, err
		}
	}
	found[real] = filepath.Base(program)
	return found, nil
}

// addLibraries skips links between libraries of the folder, because what they
// lead to is listed anyway. A link that leads elsewhere would leave a library
// out of the list without a word, so it is an error. The loader of the system
// alone may live elsewhere. It is listed too.
func addLibraries(found map[string]string, folder string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !library.MatchString(entry.Name()) {
			continue
		}
		path := filepath.Join(folder, entry.Name())
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return fmt.Errorf("library %s: %w", path, err)
		}
		switch {
		case real == path:
			found[path] = entry.Name()
		case filepath.Dir(real) == folder && library.MatchString(real):
			// The loop comes to it by itself.
		case entry.Name() == loader:
			found[real] = loader
		default:
			return fmt.Errorf("library %s is a link to %s, which is not a library beside the program", path, real)
		}
	}
	return nil
}

// addNamed adds the file that arg names, if there is one: arg itself, or what
// follows "=" in an option such as --model=/path/file.
func addNamed(found map[string]string, arg string) error {
	candidates := []string{arg}
	if _, value, ok := strings.Cut(arg, "="); ok && strings.HasPrefix(arg, "-") {
		candidates = append(candidates, value)
	}
	for _, path := range candidates {
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.ENAMETOOLONG) {
			continue // not the name of a file
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		found[real] = filepath.Base(path)
		return nil
	}
	return nil
}

func hash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return fmt.Sprintf("%x", sum.Sum(nil)), nil
}
