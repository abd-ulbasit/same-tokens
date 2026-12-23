package gate

// The decisions about the files of a folder, once they are read.

import (
	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// evidence reads the folder and decides about what it could read.
func evidence(dir string, p *problems) []result {
	name := folderName(dir)
	want, known := layouts[name]
	if !known {
		p.add("%s: a folder of results is called mac, runner or larger, not %q", dir, name)
		return nil
	}
	results := readFolder(dir, want, p)
	decide(results, name, want.cuts, p)
	return results
}

// decide asks everything of the files of the folder named folder.
func decide(results []result, folder string, cuts []int, p *problems) {
	for _, r := range results {
		madeAsDesigned(r, folder, cuts, p)
		counts(r, p)
	}
	same(results, p)
}

// counts asks the judge. One refused row, or a refused price, is no result.
func counts(r result, p *problems) {
	if r.kind == speed {
		if price := judge.Speed(r.speed); price.Code != judge.Counts {
			p.add("%s: the speed result is refused (%s): %s", r.path, price.Code, price.Refused)
		}
		return
	}
	for _, row := range judge.Table(r.record) {
		if row.Code != judge.Counts {
			p.add("%s: the row %q (cut %d, run %d) is refused (%s): %s",
				r.path, row.Name, row.Cut, row.Run, row.Code, row.Refused)
		}
	}
}

// numbers are the PRD's own for the Mac, asked of the rows that count; a refused
// row is a problem already. "alone, again" gives 0 is not asked here: the judge
// refuses every row when it is not.
func numbers(results []result, p *problems) {
	for _, r := range results {
		// A speed file has no record, so all its rows here are refused ones.
		for _, row := range judge.Table(r.record) {
			if row.Code != judge.Counts {
				continue
			}
			if r.kind == one && row.Changed != 0 {
				p.add("%s: with one token per step everything must give 0, the row %q (cut %d, run %d) has %d changed",
					r.path, row.Name, row.Cut, row.Run, row.Changed)
			}
			if r.kind == normal && r.format == "q8_0" && row.Name == record.Together && row.Changed == 0 {
				p.add("%s: together must give more than 0 changed for the 8-bit file, run %d gives 0", r.path, row.Run)
			}
		}
	}
}
