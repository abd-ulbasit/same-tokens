package table

// The price of the safe path of our engine, as text. It stands alone, under no
// table: it was measured in rounds of its own.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// underThePrice limits what the number says. The words are fixed by the design
// of milestone 5.
const underThePrice = `This is the price of one fixed order of the sums inside this engine, in plain Go.
The fast path is wrong on purpose and not tuned.
It does not say what the promise costs in a tuned engine.
Reading the questions is in the time, and only written tokens are counted.
`

// Price writes what the rounds in p came to, as judge worked it out, or that the
// price is refused, and under either what a price of this kind means.
func Price(w io.Writer, p record.Price, paths judge.Paths) error {
	refused := isRefused(paths.Code, paths.Refused)
	if !refused && !complete(paths) {
		return errors.New("printing the price: it is not refused and lacks a number, which would print as 0")
	}
	var out bytes.Buffer
	printPriceHead(&out, p)
	if refused {
		printRefused(&out, "price of the safe path", paths.Code, paths.Refused)
	} else {
		printPaths(&out, paths)
	}
	out.WriteString("\n" + underThePrice)
	// Under the judge's words, which for a price that stopped early count the
	// engines and not why it stopped.
	out.WriteString(StoppedRound(p.Rounds))
	if _, err := out.WriteTo(w); err != nil {
		return fmt.Errorf("printing the price: %w", err)
	}
	return nil
}

// StoppedRound says what went wrong in the round that ended the price, or "".
func StoppedRound(rounds []record.PriceRound) string {
	for i, round := range rounds {
		if round.Run.Problem != "" {
			return fmt.Sprintf("sametokens: round %d: %s\n", i+1, round.Run.Problem)
		}
	}
	return ""
}

func complete(p judge.Paths) bool {
	for _, x := range []float64{p.Safe, p.Fast, p.SafePerStep, p.FastPerStep, p.Ratio.Middle, p.Ratio.Low, p.Ratio.High} {
		// Written this way round, so that "not a number" is missing too.
		if !(x > 0) {
			return false
		}
	}
	return true
}

func printPriceHead(out *bytes.Buffer, p record.Price) {
	load := "not recorded"
	if len(p.Rounds) > 0 {
		load = fmt.Sprintf("%.2f", p.Rounds[0].Run.Load)
	}
	printValue(out, "Processor: ", oneValue([]string{p.Processor}))
	printValue(out, "System: ", oneValue([]string{p.System}))
	printValue(out, "Threads: ", oneValue([]string{threads(p.Command)}))
	printValue(out, "Load before the first round: ", load)
	out.WriteByte('\n')
}

// threads is the word behind -threads, or "" when the command does not hold that
// exactly once and in that spelling: the judge refuses such a price, and the
// head must not pick one of two numbers.
func threads(command []string) string {
	found, value := 0, ""
	for i, word := range command {
		name, _, _ := strings.Cut(word, "=")
		if name != "-threads" && name != "--threads" {
			continue
		}
		found++
		if word == "-threads" && i+1 < len(command) {
			value = command[i+1]
		}
	}
	if found != 1 {
		return ""
	}
	return value
}

// printPaths words the two speeds and their ratio alike, above 1 or below it.
// The range is rounded outwards, so that it never looks narrower than it is.
func printPaths(out *bytes.Buffer, p judge.Paths) {
	const speed = "%s path: %.1f tokens a second, %s tokens written per step\n"
	fmt.Fprintf(out, speed, "safe", p.Safe, atLeast(p.SafePerStep))
	fmt.Fprintf(out, speed, "fast", p.Fast, atLeast(p.FastPerStep))
	low, high := math.Floor(p.Ratio.Low*100)/100, math.Ceil(p.Ratio.High*100)/100
	fmt.Fprintf(out, "fast path as a multiple of the safe path: %.2f times (%.2f to %.2f)\n", p.Ratio.Middle, low, high)
	out.WriteString("    The middle of eight ratios, with the lowest and the highest. The range is rounded outwards.\n")
	if !p.Ratio.Tells() {
		out.WriteString("    no difference can be told: 1 is not outside the eight ratios\n")
	}
}
