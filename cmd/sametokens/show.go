package main

// show: judge a file again, a table's or a price's. It asks no server.

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/gate"
	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/table"
)

func showCommand(args []string, stdout io.Writer) (bool, error) {
	flags := newFlags("show")
	speedPath := flags.String("speed", "", "")
	if err := flags.Parse(args); err != nil {
		return false, fmt.Errorf("%w: %w", errUsage, err)
	}
	if flags.NArg() != 1 {
		return false, fmt.Errorf("%w: show takes one file, after its flags", errUsage)
	}
	return show(flags.Arg(0), *speedPath, stdout)
}

// show prints what the file holds: the table of a results file, with the price
// of the speed file when one is named, or the price of a price file. The kinds
// are told apart as record does it: each reads only what it wrote itself.
func show(path, speedPath string, stdout io.Writer) (refused bool, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	r, notResults := record.Read(bytes.NewReader(data))
	if notResults != nil {
		p, notPrice := record.ReadPrice(bytes.NewReader(data))
		switch {
		case notPrice != nil:
			return false, fmt.Errorf("%s: %w\nand it is no price file: %w", path, notResults, notPrice)
		case speedPath != "":
			return false, fmt.Errorf("%w: %s is a price file, -speed goes under a table", errUsage, path)
		}
		return showPrice(p, stdout)
	}
	var price *judge.Price
	if speedPath != "" {
		s, err := readFile(speedPath, record.ReadSpeed)
		if err != nil {
			return false, err
		}
		if what := gate.Differs(r.Head, s.Head); what != "" {
			return false, fmt.Errorf("%s and %s differ in %s: that price does not belong under this table",
				speedPath, path, what)
		}
		// Differs cannot see it: {memory} stays as written in the command.
		if memory(r.Head) != memory(s.Head) {
			return false, fmt.Errorf("%s was measured with another -memory than %s", speedPath, path)
		}
		p := judge.Speed(s)
		price, refused = &p, p.Code != judge.Counts
	}
	rows := judge.Table(r)
	if err := table.Print(stdout, r.Head, rows, price); err != nil {
		return false, err
	}
	bad := func(row judge.Row) bool { return row.Code != judge.Counts }
	return refused || slices.ContainsFunc(rows, bad), nil
}

// showPrice is the one way to the text of a price: "price" prints it through
// here too. The judge's words for a price that stopped early count the engines,
// so why it stopped is said under them.
func showPrice(p record.Price, stdout io.Writer) (refused bool, err error) {
	paths := judge.PathPrice(p)
	if err := table.Price(stdout, p, paths); err != nil {
		return false, err
	}
	if _, err := io.WriteString(stdout, stoppedRound(p.Rounds)); err != nil {
		return false, fmt.Errorf("printing why the price stopped: %w", err)
	}
	return paths.Code != judge.Counts, nil
}

// memory is what the first server of a file was given.
func memory(h record.Head) int {
	if len(h.Servers) == 0 {
		return 0
	}
	return h.Servers[0].Memory
}

func readFile[T any](path string, read func(io.Reader) (T, error)) (T, error) {
	var none T
	file, err := os.Open(path)
	if err != nil {
		return none, err
	}
	defer file.Close()
	value, err := read(file)
	if err != nil {
		return none, fmt.Errorf("%s: %w", path, err)
	}
	return value, nil
}
