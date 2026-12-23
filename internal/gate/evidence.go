package gate

// Each file on its own: there, readable, made as the design says, and counting.

import (
	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// evidence gives the files it could read, in the order of the design.
func evidence(dir string, p *problems) []result {
	name := folderName(dir)
	want, known := layouts[name]
	if !known {
		p.add("%s: a folder of results is called mac, runner or larger, not %q", dir, name)
		return nil
	}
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
		madeAsDesigned(r, want.cuts, p)
		counts(r, p)
		results = append(results, r)
	}
	same(results, p)
	return results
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
		if r.kind == speed {
			continue
		}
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
	for _, r := range results {
		if r.head.System != macSystem {
			p.add("%s: milestone 1 asks its numbers of a Mac, the system is %q, want %q", r.path, r.head.System, macSystem)
		}
	}
}
