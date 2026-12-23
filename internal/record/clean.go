package record

import (
	"os"
	"regexp"
	"strings"
)

const (
	// home is what tells a path into somebody's home or private folders, which
	// may name them. Write refuses it anywhere.
	home = `(?i:[/\\](?:users|volumes)[/\\]|/(?:home|root)/|/var/folders/|~(?:[a-z][\w.-]*)?/)`
	// tail is the rest of a path. A folder's name may hold spaces, so a path ends
	// only at a quote, at the end of a line, or before ": ".
	tail = `(?:[^"\n:]|:[^ "\n])*`
)

var (
	homePath = regexp.MustCompile(home)
	// An absolute path starts after something that is not part of a word, which
	// leaves names such as org/model alone. A word with home in it goes too.
	anyPath = regexp.MustCompile(`[^\s"]*` + home + tail +
		`|(^|[^\w.\\/-])(?:file://|[A-Za-z]:[\\/]|\\\\|/[^\s"])` + tail)
)

// Clean makes a text from a log or an error fit for the file: bytes that are not
// UTF-8 show as such, every absolute path becomes "(path)" and this computer's
// name "(host)". Call it before storing such a text in Problem, so that one text
// does not make Write refuse a whole run.
func Clean(text string) string {
	// A computer that cannot say its name leaves nothing to look for.
	host, _ := os.Hostname()
	return clean(text, host)
}

func clean(text, host string) string {
	text = strings.ToValidUTF8(text, "(not UTF-8)")
	for _, name := range []string{host, strings.TrimSuffix(host, ".local")} {
		// A name that is part of what we put in would be replaced again and again.
		if name != "" && !strings.Contains("(path) (host) (not UTF-8)", name) {
			text = strings.ReplaceAll(text, name, "(host)")
		}
	}
	return anyPath.ReplaceAllString(text, "${1}(path)")
}
