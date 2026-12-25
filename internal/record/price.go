package record

import (
	"fmt"
	"io"
)

// Price is the third kind of file: what the rounds saw that compare the safe
// with the fast path of our engine. It may hold the new fields, see closed.go,
// and is a file of that engine only.
type Price struct {
	Head
	Switch string       // the one argument that the fast rounds have more
	Rounds []PriceRound // 16
}

// PriceRound is one timed run of one path.
type PriceRound struct {
	Fast bool
	Run  Run // of "together"
}

// WritePrice is Write for the file of the price.
func WritePrice(w io.Writer, p Price) error {
	err := ofEngine(p.Head)
	if err == nil {
		err = write(w, p, p.Head)
	}
	if err != nil {
		return fmt.Errorf("writing the price file: %w", err)
	}
	return nil
}

// ReadPrice is Read for the file of the price.
func ReadPrice(rd io.Reader) (Price, error) {
	var p Price
	err := read(rd, &p, &p.Head)
	if err == nil {
		err = ofEngine(p.Head)
	}
	if err != nil {
		return Price{}, fmt.Errorf("reading the price file: %w", err)
	}
	return p, nil
}

// ofEngine keeps the new fields out of a price of any other server: nobody has
// rules for one.
func ofEngine(h Head) error {
	if h.Speaks != "engine" {
		return fmt.Errorf("the file is of a server that speaks %q, a price is of %q alone", h.Speaks, "engine")
	}
	return nil
}
