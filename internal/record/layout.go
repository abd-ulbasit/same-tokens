package record

import (
	"bytes"
	"errors"
)

// block is a { or [ that is still open.
type block struct {
	oneLine   bool // written without line breaks
	eachWhole bool // each thing in it is written on one line
}

// layout lays compact JSON out to be read: two spaces for each level, but one
// line for each answer and kill, and for each list of numbers or words. A nil
// list, which encoding/json writes as null, becomes [].
func layout(compact []byte) ([]byte, error) {
	var out bytes.Buffer
	var open []block
	newLine := func() {
		out.WriteByte('\n')
		for range open {
			out.WriteString("  ")
		}
	}
	for i := 0; i < len(compact); i++ {
		switch c := compact[i]; c {
		case '"':
			end, err := stringEnd(compact, i)
			if err != nil {
				return nil, err
			}
			out.Write(compact[i : end+1])
			i = end
		case 'n': // outside a string this can only be null
			out.WriteString("[]")
			i += len("null") - 1
		case '{', '[':
			b := opened(c, compact[i+1], open, out.Bytes())
			out.WriteByte(c)
			open = append(open, b)
			if !b.oneLine {
				newLine()
			}
		case '}', ']':
			oneLine := open[len(open)-1].oneLine
			open = open[:len(open)-1]
			if !oneLine {
				newLine()
			}
			out.WriteByte(c)
		case ',':
			out.WriteByte(c)
			if open[len(open)-1].oneLine {
				out.WriteByte(' ')
			} else {
				newLine()
			}
		case ':':
			out.WriteString(": ")
		default:
			out.WriteByte(c)
		}
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// opened decides how the block that starts with c, followed by next, is written.
func opened(c, next byte, open []block, before []byte) block {
	var parent block
	if len(open) > 0 {
		parent = open[len(open)-1]
	}
	empty := next == '}' || next == ']'
	plainList := c == '[' && next != '{' && next != '['
	return block{
		oneLine: parent.oneLine || parent.eachWhole || empty || plainList,
		// A quote inside a string is escaped, so these can only be keys.
		eachWhole: bytes.HasSuffix(before, []byte(`"Answers": `)) || bytes.HasSuffix(before, []byte(`"Kills": `)),
	}
}

// stringEnd gives the place of the quote that closes the string opened at from.
func stringEnd(compact []byte, from int) (int, error) {
	for i := from + 1; ; i++ {
		switch compact[i] {
		case '\\':
			// encoding/json writes this escape, and never the character itself,
			// for a byte that is not UTF-8. It would read back as other text.
			if bytes.HasPrefix(compact[i+1:], []byte("ufffd")) {
				return 0, errors.New("a text holds bytes that are not UTF-8")
			}
			i++
		case '"':
			return i, nil
		}
	}
}
