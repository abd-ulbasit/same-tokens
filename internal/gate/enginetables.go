package gate

// Every table of our engine made again from its results file, and the price.

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/table"
)

// engineTablesOf is Tables for one folder of our engine. It asks only that what
// is there fits together: what must be there is Milestone5's question.
func engineTablesOf(dir string, p *problems) {
	if !plainFolder(dir, p) {
		return
	}
	found := list(dir, engineNames(), p)
	for _, d := range engineDesign {
		text, data := d.name+".txt", d.name+".json"
		switch {
		case found[data] && !found[text]:
			p.add("%s: %s has no table %s", dir, data, text)
		case found[text] && !found[data]:
			p.add("%s: %s has no results file %s", dir, text, data)
		}
	}
	compareEngine(dir, found, readEngine(dir, found, p), p)
}

// compareEngine holds each .txt that has a results file to what that file gives.
func compareEngine(dir string, found map[string]bool, files engineResults, p *problems) {
	for _, d := range engineDesign {
		f := files[d.name]
		if f == nil || !found[d.name+".txt"] {
			continue
		}
		path := filepath.Join(dir, d.name+".txt")
		var made bytes.Buffer
		var notMade error
		if d.price {
			// The words of "sametokens show".
			notMade = table.Price(&made, f.price, judge.PathPrice(f.price))
		} else {
			notMade = table.Print(&made, f.head, judge.Table(f.record), nil)
		}
		kept, notRead := os.ReadFile(path)
		if err := errors.Join(notMade, notRead); err != nil {
			p.add("%s: making the table again: %w", path, err)
		} else if !bytes.Equal(kept, made.Bytes()) {
			p.add("%s: not the table that %s.json gives: it was edited, or made by another version", path, d.name)
		}
	}
}
