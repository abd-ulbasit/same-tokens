package vllm

// The lines the log has for each step, added up.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// stepMark is in every line about a step, also in one of another shape.
const stepMark = "Iteration("

// stepLine is the whole line, as v0.36.0 writes it on a CPU: the number of the
// step, "context requests", "context tokens" and "generation tokens". A dummy
// step, a time, inputs of an encoder or another engine make it another line.
var stepLine = regexp.MustCompile(`^\(APIServer pid=\d+\) INFO \d\d-\d\d \d\d:\d\d:\d\d \[loggers\.py:\d+\] ` +
	`Engine 000: Iteration\((\d{1,12})\): (\d{1,12}) context requests, (\d{1,12}) context tokens, ` +
	`\d+ generation requests, (\d{1,12}) generation tokens, CPU KV cache usage: \d+\.\d%$`)

// Steps adds up the lines of the steps. No such line is passed over: one of
// another shape, or out of its place in the numbering, is counted in Odd. That
// is not an error here: the judge asks for Odd == 0, and an error would stop the
// run before the judge could say why.
func Steps(log io.Reader) (*record.Steps, error) {
	sums := &record.Steps{}
	err := eachLine(log, func(_ int, line string) error {
		if !strings.Contains(line, stepMark) {
			return nil
		}
		sums.Lines++
		match := stepLine.FindStringSubmatch(line)
		if match == nil {
			sums.Odd++
			return nil
		}
		var n [4]int64
		for i := range n {
			// At most 12 digits, so this cannot fail.
			n[i], _ = strconv.ParseInt(match[i+1], 10, 64)
		}
		if n[0] != sums.Lines-1 {
			sums.Odd++
		}
		sums.Reads, sums.Context, sums.Next = sums.Reads+n[1], sums.Context+n[2], sums.Next+n[3]
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("adding up the steps in the server's log: %w", err)
	}
	return sums, nil
}

// eachLine calls take for every line that has ended, with its number from 1. A
// last line without its end may be half written, "5" for "512": it is not a line
// yet.
func eachLine(log io.Reader, take func(number int, line string) error) error {
	lines := bufio.NewReader(log) // a line may be of any length
	for number := 1; ; number++ {
		line, err := lines.ReadString('\n')
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err == nil {
			err = take(number, strings.TrimSuffix(line, "\n"))
		}
		if err != nil {
			return fmt.Errorf("line %d: %w", number, err)
		}
	}
}
