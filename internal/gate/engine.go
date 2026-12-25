package gate

// Milestone 5: the two folders of our engine. What the judge cannot see is asked
// here: which path a file is of, that all of a folder is of one program, the
// design's numbers, and the reference's answers.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// engineFolder is what the design fixes for one of the two folders.
type engineFolder struct {
	name, system string
	needsPrice   bool // the Mac may never be quiet enough for one
	fingerprints bool // the reference's were made on this type of processor
}

var engineFolders = []engineFolder{
	{name: "engine-mac", system: "darwin arm64", fingerprints: true},
	{name: "engine-runner", system: "linux amd64", needsPrice: true},
}

func findEngineFolder(name string) (engineFolder, bool) {
	for _, f := range engineFolders {
		if f.name == name {
			return f, true
		}
	}
	return engineFolder{}, false
}

// engineResult is one results file of our engine: a record, or the price.
type engineResult struct {
	path   string
	head   record.Head
	record record.Record
	price  record.Price
}

// engineResults are those of one folder that could be read, by name.
type engineResults map[string]*engineResult

// Milestone5 checks the two folders of our engine below dir, against the
// reference in the folder reference. The notes are for a person to read, also
// when there are problems: they pass and fail nothing.
func Milestone5(dir, reference string) (notes []string, err error) {
	var p problems
	ref := readReference(reference, &p)
	for _, folder := range engineFolders {
		notes = append(notes, milestone5Folder(filepath.Join(dir, folder.name), folder, ref, &p)...)
	}
	return notes, errors.Join(p...)
}

func milestone5Folder(dir string, folder engineFolder, ref outside, p *problems) (notes []string) {
	if !plainFolder(dir, p) {
		return nil
	}
	found := list(dir, engineNames(), p)
	if found == nil {
		return nil // the folder cannot be read, and list has said so
	}
	// Half a price is not a price that could not be made.
	noPrice := !folder.needsPrice && !found["price.json"] && !found["price.txt"]
	for _, name := range engineNames() {
		if !found[name] && !(noPrice && designOf(name).price) {
			p.add("%s: %s is missing", dir, name)
		}
	}
	if noPrice {
		notes = append(notes, fmt.Sprintf("%s: there is no price. The design allows that here, the README must say why", dir))
	}
	files := readEngine(dir, found, p)
	compareEngine(dir, found, files, p)
	return append(notes, decideEngine(folder.name, files, ref, p)...)
}

// plainFolder says that dir is not a link: what one points to can change later,
// and Tables does not follow one. That dir is not there is left to list.
func plainFolder(dir string, p *problems) bool {
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		p.add("%s: not a folder", dir)
		return false
	}
	return true
}

// decideEngine asks everything of the files of the folder named name.
func decideEngine(name string, files engineResults, ref outside, p *problems) (notes []string) {
	folder, _ := findEngineFolder(name)
	for _, d := range engineDesign {
		f := files[d.name]
		if f == nil {
			continue
		}
		engineMade(f, d, folder, p)
		if d.price {
			priceCounts(f, p)
			continue
		}
		notes = append(notes, engineRows(f, d, p)...)
	}
	oneProgram(files, p)
	if safe := files["safe"]; safe != nil && ref != nil {
		ref.hold(safe, folder, p)
	}
	return notes
}

func readEngine(dir string, found map[string]bool, p *problems) engineResults {
	files := engineResults{}
	for _, d := range engineDesign {
		if !found[d.name+".json"] {
			continue
		}
		f, err := readEngineFile(filepath.Join(dir, d.name+".json"), d.price)
		if err != nil {
			p.add("%s: %w", f.path, err)
			continue
		}
		files[d.name] = f
	}
	return files
}

func readEngineFile(path string, price bool) (*engineResult, error) {
	f := &engineResult{path: path}
	r, err := os.Open(path)
	if err != nil {
		return f, err
	}
	defer r.Close()
	if price {
		f.price, err = record.ReadPrice(r)
		f.head = f.price.Head
		return f, err
	}
	f.record, err = record.Read(r)
	f.head = f.record.Head
	return f, err
}
