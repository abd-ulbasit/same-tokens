package gate

// Every table made again from its results file, and compared byte for byte.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/table"
)

// Tables checks that every .txt in dir is what its .json gives today. dir is
// the folder results, or one folder in it.
func Tables(dir string) error {
	var p problems
	name := folderName(dir)
	_, engine := findEngineFolder(name)
	switch want, known := layouts[name]; {
	case engine:
		engineTablesOf(dir, &p)
	case known:
		tablesOf(dir, want, &p)
	case name == "vllm":
		vllmTablesOf(dir, &p)
	case name == "results":
		allTables(dir, &p)
	default:
		p.add("%s: want the folder results, mac, runner, larger, engine-mac, engine-runner or vllm, not %q", dir, name)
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
		// Words about the files may stand beside the folders.
		if entry.Name() == "README.md" && entry.Type().IsRegular() {
			continue
		}
		if _, engine := findEngineFolder(entry.Name()); engine && entry.IsDir() {
			engineTablesOf(path, p)
		} else if entry.Name() == "vllm" && entry.IsDir() {
			vllmTablesOf(path, p)
		} else if want, known := layouts[entry.Name()]; known && entry.IsDir() {
			tablesOf(path, want, p)
		} else {
			p.add("%s: unknown, want the folders mac, runner, larger, engine-mac, engine-runner and vllm", path)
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
	made, notMade := render(dir, s)
	kept, notRead := os.ReadFile(path)
	if err := errors.Join(notMade, notRead); err != nil {
		p.add("%s: making the table again: %w", path, err)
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
	var sp result
	if s.kind == one {
		if sp, err = read(dir, stem{s.format, speed, s.format + "-" + speed}); err != nil {
			return nil, err
		}
	}
	return makeTable(r, sp)
}

// makeTable prints the table of r. Under a one-token table goes the price from
// sp, the speed file of its format, which must be about the same thing.
func makeTable(r, sp result) ([]byte, error) {
	var price *judge.Price
	if r.kind == one {
		if what := Differs(r.head, sp.head); what != "" {
			return nil, fmt.Errorf("%s and the results file differ in %s: its price does not belong under this table", sp.path, what)
		}
		found := judge.Speed(sp.speed)
		price = &found
	}
	var out bytes.Buffer
	err := table.Print(&out, r.head, judge.Table(r.record), price)
	return out.Bytes(), err
}
