package situations

// The head of a results file: what ran, and on what.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/server"
)

// newHead is everything of the head that is known before a server starts.
func newHead(p Plan) (record.Head, error) {
	files, err := headFiles(p)
	if err != nil {
		return record.Head{}, err
	}
	name, err := processor()
	if err != nil {
		return record.Head{}, err
	}
	// Read once here, so that a machine that cannot say its load stops the tool
	// before the long run.
	if _, err := load(); err != nil {
		return record.Head{}, err
	}
	features := ""
	if p.Kind.Steps != nil { // vLLM alone, see record.Head.Features
		if features, err = processorFeatures(); err != nil {
			return record.Head{}, err
		}
	}
	return record.Head{
		Format: 1, System: runtime.GOOS + " " + runtime.GOARCH, Processor: name,
		Command: folderless(p.Command), Files: files,
		Questions: len(p.Questions), Length: p.Length,
		Speaks: p.Kind.Name, Unsaid: slices.Clone(p.Kind.Unsaid), Features: features,
	}, nil
}

// headFiles are the files of the command and those in p.Also. Each of those must
// be a file: server.Files passes over a word that names none, as it must for the
// words of a command.
func headFiles(p Plan) ([]record.File, error) {
	for _, path := range p.Also {
		info, err := os.Stat(path)
		if err == nil && !info.Mode().IsRegular() {
			err = errors.New("it is not a file")
		}
		if err != nil {
			return nil, fmt.Errorf("listing the file %s given besides the command: %w", path, err)
		}
	}
	return server.Files(slices.Concat(p.Command, p.Also))
}

// folderless is the command with the folders taken out: of each argument, and of
// what follows "=" in an option such as --model=/folder/file. Folders can name
// a person, and the files are told apart by their sha256.
func folderless(command []string) []string {
	short := make([]string, len(command))
	for i, arg := range command {
		option, value := "", arg
		if before, after, found := strings.Cut(arg, "="); found && strings.HasPrefix(arg, "-") {
			option, value = before+"=", after
		}
		if strings.Contains(value, "/") {
			value = filepath.Base(value)
		}
		short[i] = option + value
	}
	return short
}
