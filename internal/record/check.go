package record

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// homePath finds a path into somebody's home, which tells their name. Folders
// elsewhere tell nothing personal: removing those is the work of the caller.
var homePath = regexp.MustCompile(`/(Users|home)/|\\Users\\|(^|[\s="':])(/root/|~[\w.-]*/)`)

// check refuses values that no file may hold. It walks the text rather than the
// types, so a field added later is checked without anybody remembering to.
func check(text []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.UseNumber()
	key := ""
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		end := int(decoder.InputOffset())
		problem := ""
		switch v := token.(type) {
		case string:
			if end < len(text) && text[end] == ':' {
				key = v
				continue
			}
			if homePath.MatchString(v) {
				problem = "holds a home path" // not repeated: errors end up in public logs
			} else if key == "Name" && (strings.ContainsAny(v, `/\`) || v == "." || v == "..") {
				problem = fmt.Sprintf("holds a folder: %q", v)
			}
		case json.Number:
			// Signal is how a process ended, not a count.
			if strings.HasPrefix(v.String(), "-") && v.String() != "-0" && key != "Signal" {
				problem = "is negative: " + v.String()
			}
		}
		if problem != "" {
			return fmt.Errorf("line %d: %s %s", 1+bytes.Count(text[:end], []byte("\n")), key, problem)
		}
	}
}
