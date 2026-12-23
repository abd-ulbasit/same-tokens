package main

// show: judge a file again. It asks no server.

import (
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

// show prints the table of the results file, with the price of the speed file
// when one is named. What is written is exactly what table.Print gives.
func show(path, speedPath string, stdout io.Writer) (refused bool, err error) {
	r, err := readFile(path, record.Read)
	if err != nil {
		return false, err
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
