package table

import (
	"bytes"
	"fmt"
	"strings"
)

// printLine writes one line of the five columns.
func printLine(out *bytes.Buffer, name, changed, at, step, pushed string) {
	fmt.Fprintf(out, "%-*s%-*s%-*s%-*s%s\n", nameWidth, fitName(out, plain(name)),
		changedWidth, changed, atWidth, at, stepWidth, step, pushed)
}

// fitName gives what goes into the first column. A name too wide for it, which
// only a run nobody asked for can have, gets lines of its own above.
func fitName(out *bytes.Buffer, name string) string {
	name = plain(name)
	if len(name) < nameWidth {
		return name
	}
	printWrapped(out, "", name)
	return ""
}

// printWrapped writes lead and then words, on as many lines as they need. Later
// lines start under the first word. A word wider than the room is split.
func printWrapped(out *bytes.Buffer, lead, words string) {
	room := width - len(lead)
	line := ""
	flush := func() {
		out.WriteString(strings.TrimRight(lead+line, " ") + "\n")
		lead, line = strings.Repeat(" ", len(lead)), ""
	}
	for _, word := range strings.Fields(plain(words)) {
		if line != "" && len(line)+1+len(word) > room {
			flush()
		}
		if line != "" {
			line += " "
		}
		line += word
		for len(line) > room {
			rest := line[room:]
			line = line[:room]
			flush()
			line = rest
		}
	}
	flush()
}

// plain keeps the table in printable ASCII. A text from the file can hold
// anything, and a line break in it would look like another row.
func plain(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return ' '
		case r < ' ' || r > '~':
			return '?'
		}
		return r
	}, text)
}
