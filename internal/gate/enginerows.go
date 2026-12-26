package gate

// What the rows and the price of our engine must show.

import (
	"fmt"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// engineRows asks the judge for the table of one path: every row counts, on the
// safe path nothing changed, and on the fast one the scores did in both
// "together" rows. What the other rows of the fast path say is noted, not asked.
func engineRows(f *engineResult, d engineFileDesign, p *problems) (notes []string) {
	for _, row := range judge.Table(f.record) {
		name := fmt.Sprintf("the row %q (cut %d, run %d)", row.Name, row.Cut, row.Run)
		switch {
		case row.Code != judge.Counts:
			p.add("%s: %s is refused (%s): %s", f.path, name, row.Code, row.Refused)
		case d.broken == "":
			// Added up: the judge lets no token change without its score, so
			// neither number alone could be shown to matter.
			if row.Changed+row.OtherScores != 0 {
				p.add("%s: on the safe path nothing may change, %s has %d changed and %d with other scores",
					f.path, name, row.Changed, row.OtherScores)
			}
		case row.Name == record.Together:
			if row.OtherScores == 0 {
				p.add("%s: the fast path shows no difference in the row %q, run %d: no score changed", f.path, row.Name, row.Run)
			}
		default:
			of := fmt.Sprintf("the row %q", row.Name)
			if row.Cut != 0 {
				of = fmt.Sprintf("the row %q, cut %d", row.Name, row.Cut)
			}
			notes = append(notes, fmt.Sprintf("%s: %s: %d of %d changed, %d with other scores",
				f.path, of, row.Changed, row.Asked, row.OtherScores))
		}
	}
	return notes
}

// priceCounts asks no number of the price, only that the judge takes it.
func priceCounts(f *engineResult, p *problems) {
	if price := judge.PathPrice(f.price); price.Code != judge.Counts {
		p.add("%s: the price is refused (%s): %s", f.path, price.Code, price.Refused)
	}
}
