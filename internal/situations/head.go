package situations

// The head of a results file: what ran, and on what.

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/server"
)

// newHead is everything of the head that is known before a server starts.
func newHead(p Plan) (record.Head, error) {
	files, err := server.Files(p.Command)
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
	return record.Head{
		Format: 1, System: runtime.GOOS + " " + runtime.GOARCH, Processor: name,
		Command: folderless(p.Command), Files: files,
		Questions: len(p.Questions), Length: p.Length,
	}, nil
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
