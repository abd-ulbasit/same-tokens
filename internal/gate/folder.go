package gate

// What a folder must hold, and reading it.

import (
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// The kinds of results file: the normal setting, one token per step, and the
// speed comparison of the two.
const (
	normal = "normal"
	one    = "one"
	speed  = "speed"
)

// layout is what the design lists for one folder.
type layout struct {
	formats, kinds []string
	cuts           []int
}

var (
	full    = layout{[]string{"q8_0", "f16"}, []string{normal, one, speed}, []int{32, 64, 96}}
	layouts = map[string]layout{
		"mac":    full,
		"runner": full,
		"larger": {[]string{"q8_0"}, []string{normal}, []int{64}},
	}
)

// stem is one setting of one format: "q8_0-one" for q8_0-one.json and .txt.
type stem struct{ format, kind, name string }

func (l layout) stems() []stem {
	var all []stem
	for _, format := range l.formats {
		for _, kind := range l.kinds {
			all = append(all, stem{format, kind, format + "-" + kind})
		}
	}
	return all
}

// names are the files of the folder. A speed file has no table of its own.
func (l layout) names() []string {
	var all []string
	for _, s := range l.stems() {
		all = append(all, s.name+".json")
		if s.kind != speed {
			all = append(all, s.name+".txt")
		}
	}
	return all
}

// list gives the files of dir that have one of these names. Anything else in the
// folder is a problem: a file passed over could be taken for a result.
func list(dir string, names []string, p *problems) map[string]bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		p.add("reading the folder of results: %w", err)
		return nil
	}
	if len(entries) == 0 {
		p.add("%s is empty: there are no results", dir)
	}
	found := map[string]bool{}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		switch {
		case !slices.Contains(names, entry.Name()):
			p.add("%s: unknown, the design does not list it", path)
		case !entry.Type().IsRegular():
			p.add("%s: not a plain file", path)
		default:
			found[entry.Name()] = true
		}
	}
	return found
}

// readFolder reports what is missing or should not be there, and gives the
// results files it could read, in the order of the design.
func readFolder(dir string, want layout, p *problems) []result {
	found := list(dir, want.names(), p)
	for _, name := range want.names() {
		if !found[name] {
			p.add("%s: %s is missing", dir, name)
		}
	}
	var results []result
	for _, s := range want.stems() {
		if !found[s.name+".json"] {
			continue
		}
		r, err := read(dir, s)
		if err != nil {
			p.add("%s: %w", r.path, err)
			continue
		}
		results = append(results, r)
	}
	return results
}

// result is one results file: a record, or for the kind speed a speed file.
type result struct {
	stem
	path   string
	head   record.Head
	record record.Record
	speed  record.Speed
}

func read(dir string, s stem) (result, error) {
	r := result{stem: s, path: filepath.Join(dir, s.name+".json")}
	err := open(r.path, func(f io.Reader) (err error) {
		if s.kind == speed {
			r.speed, err = record.ReadSpeed(f)
			r.head = r.speed.Head
			return err
		}
		r.record, err = record.Read(f)
		r.head = r.record.Head
		return err
	})
	return r, err
}

func open(path string, use func(io.Reader) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return use(f)
}
