package gate

// Every table made again from its results file, and compared byte for byte.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/table"
)

// Tables checks that every .txt in dir is what its .json gives today. dir is
// the folder results, or one folder in it.
func Tables(dir string) error {
	var p problems
	name := folderName(dir)
	switch want, known := layouts[name]; {
	case known:
		tablesOf(dir, want, &p)
	case name == "results":
		allTables(dir, &p)
	default:
		p.add("%s: want the folder results, mac, runner or larger, not %q", dir, name)
	}
	return errors.Join(p...)
}

func allTables(dir string, p *problems) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		p.add("reading the folder of results: %w", err)
		return
	}
	if len(entries) == 0 {
		p.add("%s is empty: there are no results", dir)
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if want, known := layouts[entry.Name()]; known && entry.IsDir() {
			tablesOf(path, want, p)
		} else {
			p.add("%s: unknown, want the folders mac, runner and larger", path)
		}
	}
}

func tablesOf(dir string, want layout, p *problems) {
	found := list(dir, want.names(), p)
	tables := 0
	for _, s := range want.stems() {
		text, data := s.name+".txt", s.name+".json"
		switch {
		case s.kind == speed || !found[text] && !found[data]:
			continue
		case !found[text]:
			p.add("%s: %s has no table %s", dir, data, text)
		case !found[data]:
			p.add("%s: %s has no results file %s", dir, text, data)
		default:
			compare(dir, s, p)
		}
		tables++
	}
	// An empty folder has been reported by list.
	if tables == 0 && len(found) > 0 {
		p.add("%s: there is no table", dir)
	}
}

func compare(dir string, s stem, p *problems) {
	path := filepath.Join(dir, s.name+".txt")
	made, err := render(dir, s)
	if err != nil {
		p.add("%s: making the table again: %w", path, err)
		return
	}
	kept, err := os.ReadFile(path)
	if err != nil {
		p.add("reading a table: %w", err)
		return
	}
	if !bytes.Equal(kept, made) {
		p.add("%s: not the table that %s.json gives: it was edited, or made by another version", path, s.name)
	}
}

func render(dir string, s stem) ([]byte, error) {
	r, err := read(dir, s)
	if err != nil {
		return nil, err
	}
	var price *judge.Price
	if s.kind == one {
		if price, err = priceOf(dir, s, r.head); err != nil {
			return nil, err
		}
	}
	var out bytes.Buffer
	err = table.Print(&out, r.head, judge.Table(r.record), price)
	return out.Bytes(), err
}

// priceOf gives the price that goes under a one-token table, from the speed file
// of the same format, which must be about the same thing as the table.
func priceOf(dir string, s stem, h record.Head) (*judge.Price, error) {
	sp, err := read(dir, stem{s.format, speed, s.format + "-" + speed})
	if err != nil {
		return nil, err
	}
	if what := otherSubject(h, sp.head); what != "" {
		return nil, fmt.Errorf("%s names another %s than the results file: its price does not belong under this table", sp.path, what)
	}
	price := judge.Speed(sp.speed)
	return &price, nil
}

// otherSubject names what two heads do not share, or "".
func otherSubject(a, b record.Head) string {
	builds := func(h record.Head) []string {
		var all []string
		for _, s := range h.Servers {
			all = append(all, s.Build)
		}
		slices.Sort(all)
		return slices.Compact(all)
	}
	switch {
	case !slices.Equal(builds(a), builds(b)):
		return "build"
	case !slices.Equal(a.Files, b.Files):
		return "model or server file"
	case a.QuestionsSHA256 != b.QuestionsSHA256 || a.Questions != b.Questions || a.Length != b.Length:
		return "question set"
	case !slices.Equal(a.Command, b.Command):
		return "command"
	case a.Processor != b.Processor || a.System != b.System:
		return "processor or system"
	}
	return ""
}
