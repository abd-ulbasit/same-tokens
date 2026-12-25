package table

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// madeUpPrice is a price file of which only what the text takes is filled in.
// Every number here is made up.
func madeUpPrice() record.Price {
	p := record.Price{}
	p.Processor, p.System = "a made-up processor", "made/up"
	p.Command = []string{"made-up-engine", "-threads", "77", "-serve", "127.0.0.1:{port}"}
	p.Rounds = []record.PriceRound{{Run: record.Run{Load: 0.11}}, {Run: record.Run{Load: 9.99}}}
	return p
}

func madeUpPaths() judge.Paths {
	return judge.Paths{Safe: 7777.77, Fast: 3333.33, SafePerStep: 5.55, FastPerStep: 4.44,
		Ratio: judge.Ratio{Middle: 0.4286, Low: 0.4111, High: 0.4444}}
}

func priceText(t *testing.T, p record.Price, paths judge.Paths) string {
	t.Helper()
	var out bytes.Buffer
	if err := Price(&out, p, paths); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// The design wants these words under the number, word for word.
const underPrice = "This is the price of one fixed order of the sums inside this engine, in plain Go. " +
	"The fast path is wrong on purpose and not tuned. " +
	"It does not say what the promise costs in a tuned engine. " +
	"Reading the questions is in the time, and only written tokens are counted."

func TestSavedPrices(t *testing.T) {
	refused := judge.Paths{Code: judge.TooNoisy, Refused: "a made-up reason: measure the price again"}
	saved(t, "price", priceText(t, madeUpPrice(), madeUpPaths()))
	saved(t, "price-refused", priceText(t, madeUpPrice(), refused))
}

func TestWordsUnderThePrice(t *testing.T) {
	for _, paths := range []judge.Paths{madeUpPaths(), {Code: judge.TooBusy, Refused: "busy"}} {
		got := priceText(t, madeUpPrice(), paths)
		if !strings.HasSuffix(strings.ReplaceAll(got, "\n", " "), " "+underPrice+" ") {
			t.Errorf("the words under the price are not there:\n%s", got)
		}
	}
}

func TestRefusedPathsShowNoNumber(t *testing.T) {
	odd := madeUpPaths()
	odd.Safe, odd.Fast, odd.SafePerStep, odd.FastPerStep = 7771, 7772, 7773, 7774
	odd.Ratio = judge.Ratio{Middle: 7775, Low: 7776, High: 7777}
	for _, c := range []struct {
		code  judge.Code
		words string
	}{{judge.TooNoisy, "noisy"}, {judge.TooNoisy, ""}, {judge.Counts, "noisy"}} {
		odd.Code, odd.Refused = c.code, c.words
		got := priceText(t, madeUpPrice(), odd)
		for _, never := range []string{"777", "tokens a second", "times", "per step:", "no difference"} {
			if strings.Contains(got, never) {
				t.Errorf("code %q, words %q: a refused price has %q:\n%s", c.code, c.words, never, got)
			}
		}
		if !strings.Contains(got, "REFUSED") {
			t.Errorf("not named as refused:\n%s", got)
		}
	}
}

func TestNoDifference(t *testing.T) {
	const words = "no difference can be told: 1 is not outside the eight ratios\n"
	for _, c := range []struct {
		ratio judge.Ratio
		want  bool
		line  string
	}{
		{judge.Ratio{Middle: 1.004, Low: 0.5049, High: 1.5051}, true, "1.00 times (0.50 to 1.51)"},
		{judge.Ratio{Middle: 3.004, Low: 2.999, High: 3.011}, false, "3.00 times (2.99 to 3.02)"},
		{judge.Ratio{Middle: 0.5, Low: 0.5, High: 0.5}, false, "0.50 times (0.50 to 0.50)"},
	} {
		paths := madeUpPaths()
		paths.Ratio = c.ratio
		got := priceText(t, madeUpPrice(), paths)
		if strings.Contains(got, words) != c.want || !strings.Contains(got, c.line) {
			t.Errorf("%+v:\n%s", c.ratio, got)
		}
	}
}

// What the file does not hold is said to be missing, never shown as 0.
func TestPriceHeadWithoutValues(t *testing.T) {
	want := "Processor: not recorded\nSystem: not recorded\nThreads: not recorded\nLoad before the first round: not recorded\n"
	got := priceText(t, record.Price{}, judge.Paths{Code: judge.Rounds, Refused: "no rounds"})
	if !strings.HasPrefix(got, want) {
		t.Errorf("got\n%s", got)
	}
	for _, command := range [][]string{{"-threads"}, {"-threads", "4", "-threads", "4"}, {"-threads=4"}} {
		p := madeUpPrice()
		p.Command = command
		if got := priceText(t, p, madeUpPaths()); !strings.Contains(got, "\nThreads: not recorded\n") {
			t.Errorf("%q:\n%s", command, got)
		}
	}
}

// A price that counts and lacks a number would print 0 as a result.
func TestPriceWithoutNumbers(t *testing.T) {
	for name, drop := range map[string]func(*judge.Paths){
		"all":   func(p *judge.Paths) { *p = judge.Paths{} },
		"safe":  func(p *judge.Paths) { p.Safe = 0 },
		"fast":  func(p *judge.Paths) { p.Fast = 0 },
		"ratio": func(p *judge.Paths) { p.Ratio = judge.Ratio{} },
		"steps": func(p *judge.Paths) { p.SafePerStep = 0 },
		"step":  func(p *judge.Paths) { p.FastPerStep = 0 },
	} {
		paths := madeUpPaths()
		drop(&paths)
		var out bytes.Buffer
		if err := Price(&out, madeUpPrice(), paths); err == nil || out.Len() != 0 {
			t.Errorf("%s: error %v, printed:\n%s", name, err, out.String())
		}
	}
}

func TestPricePlainASCIIAndWriterErrors(t *testing.T) {
	p := madeUpPrice()
	p.Processor, p.System = "é\n", "\x1b"
	refused := judge.Paths{Code: judge.TooBusy, Refused: "é\nbusy"}
	for _, l := range strings.Split(priceText(t, p, refused), "\n") {
		if strings.ContainsFunc(l, func(r rune) bool { return r < ' ' || r > '~' }) {
			t.Errorf("not plain ASCII: %q", l)
		}
	}
	full := len(priceText(t, madeUpPrice(), madeUpPaths()))
	broken := errors.New("broken")
	for n := range full {
		if err := Price(&failing{n, broken}, madeUpPrice(), madeUpPaths()); !errors.Is(err, broken) {
			t.Fatalf("after %d of %d bytes: got %v", n, full, err)
		}
		if err := Price(&failing{n, nil}, madeUpPrice(), madeUpPaths()); !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("short after %d of %d bytes: got %v", n, full, err)
		}
	}
}

// The gate and "sametokens show" both ask Price, so why a price stopped has to
// be in its words: the judge's own words count the engines.
func TestPriceSaysWhichRoundStopped(t *testing.T) {
	p := madeUpPrice()
	p.Rounds[1].Run.Problem = "the server ended"
	got := priceText(t, p, judge.Paths{Code: judge.Rounds, Refused: "14 engines are missing"})
	if !strings.HasSuffix(got, "are counted.\nsametokens: round 2: the server ended\n") {
		t.Errorf("got:\n%s", got)
	}
}
