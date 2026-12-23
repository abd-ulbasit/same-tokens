package table

import (
	"bytes"
	"fmt"
	"strings"
)

// printLine writes one line of the five columns.
func printLine(out *bytes.Buffer, name, changed, at, step, pushed string) {
	fmt.Fprintf(out, "%-*s%-*s%-*s%-*s%s\n", nameWidth, fitName(out, name),
		changedWidth, changed, atWidth, at, stepWidth, step, pushed)
}

// fitName gives what goes into the first column. A name too wide for it, which
// only a run nobody asked for can have, gets a line of its own above.
func fitName(out *bytes.Buffer, name string) string {
	name = plain(name)
	if len(name) < nameWidth {
		return name
	}
	out.WriteString(name + "\n")
	return ""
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
