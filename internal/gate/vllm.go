package gate

// The second server: the folder vllm holds two tables, one in 32-bit and one in
// the format vLLM takes by itself. Both are wanted, so that the one that looks
// better cannot stand alone, and no number is asked of either.

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
)

// VLLM checks the folder of vLLM's two tables. The notes are each row's number
// beside the processor, for a person to read: they pass and fail nothing.
func VLLM(dir string) (notes []string, err error) {
	var p problems
	if plainFolder(dir, &p) {
		notes = vllmFolder(dir, &p)
	}
	return notes, errors.Join(p...)
}

func vllmFolder(dir string, p *problems) (notes []string) {
	found := list(dir, vllmNames(), p)
	if found == nil {
		return nil // the folder cannot be read, and list has said so
	}
	for _, name := range vllmNames() {
		if !found[name] {
			p.add("%s: %s is missing", dir, name)
		}
	}
	for _, t := range vllmTables {
		if !found[t.name+".json"] {
			continue
		}
		r, err := read(dir, t.stem())
		if err != nil {
			p.add("%s: %w", r.path, err)
			continue
		}
		vllmMade(r, t, p)
		notes = append(notes, vllmRows(r, p)...)
		if found[t.name+".txt"] {
			compare(dir, r.stem, p)
		}
	}
	return notes
}

// stem makes the reader and the maker of llama.cpp's tables take these: a table
// without a price, as "sametokens show" prints it.
func (t vllmTable) stem() stem { return stem{kind: normal, name: t.name} }

// vllmRows wants every row to count, and notes what each says.
func vllmRows(r result, p *problems) (notes []string) {
	for _, row := range judge.Table(r.record) {
		name := fmt.Sprintf("the row %q", row.Name)
		if row.Cut != 0 {
			name += fmt.Sprintf(", cut %d", row.Cut)
		}
		if row.Run != 0 {
			name += fmt.Sprintf(", run %d", row.Run)
		}
		if row.Code != judge.Counts {
			p.add("%s: %s is refused (%s): %s", r.path, name, row.Code, row.Refused)
			continue
		}
		notes = append(notes, fmt.Sprintf("%s: %s: %s: %d of %d", filepath.ToSlash(r.path), r.head.Processor, name, row.Changed, row.Asked))
	}
	return notes
}

// vllmTablesOf is Tables for the folder of vLLM. It asks only that what is there
// fits together: what must be there is VLLM's question.
func vllmTablesOf(dir string, p *problems) {
	if !plainFolder(dir, p) {
		return
	}
	found := list(dir, vllmNames(), p)
	for _, t := range vllmTables {
		text, data := t.name+".txt", t.name+".json"
		switch {
		case found[data] && !found[text]:
			p.add("%s: %s has no table %s", dir, data, text)
		case found[text] && !found[data]:
			p.add("%s: %s has no results file %s", dir, text, data)
		case found[data]:
			compare(dir, t.stem(), p)
		}
	}
}
