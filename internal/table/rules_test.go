package table

import (
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func TestRefusedRowShowsNoCount(t *testing.T) {
	odd := judge.Row{Changed: 7771, First: 7772, Last: 7773, PerStep: 7774.5, PerCall: 7775.5, Pushed: 7776, Asked: 48}
	for _, name := range []string{record.Alone, record.Together, "sent together, calculated apart", record.Killed} {
		for _, c := range []struct {
			code  judge.Code
			words string
		}{{judge.Stopped, "it stopped"}, {judge.Stopped, ""}, {judge.Counts, "it stopped"}} {
			row := odd
			row.Name, row.Code, row.Refused = name, c.code, c.words
			got := printed(t, head(512), []judge.Row{row}, nil)
			if !strings.Contains(got, "REFUSED") || strings.Contains(got, "777") || strings.Contains(got, "of 48") {
				t.Errorf("%s, code %q, words %q: a refused row shows a result:\n%s", name, c.code, c.words, got)
			}
			if strings.Contains(got, "Killed rows") {
				t.Errorf("%s: the note of the kill stands under a table with no killed row that counts", name)
			}
		}
	}
}

func TestRefusedPriceShowsNoNumber(t *testing.T) {
	p := &judge.Price{Normal: 7771, One: 7772, Ratio: 7773, Low: 7774, High: 7775, Code: judge.TooNoisy, Refused: "noisy"}
	got := printed(t, head(1), judge.Table(small(1)), p)
	if strings.Contains(got, "777") || strings.Contains(got, "times as fast") {
		t.Errorf("a refused price shows a number:\n%s", got)
	}
}

// What was only sent together is never called "together", and never gets a
// number of requests per step other than the 1 that the step allows.
func TestOneTokenPerStep(t *testing.T) {
	got := printed(t, head(1), judge.Table(small(1)), price())
	for _, at := range regexp.MustCompile(`together`).FindAllStringIndex(got, -1) {
		if !strings.HasSuffix(got[:at[0]], "sent ") {
			t.Errorf("%q stands without \"sent\":\n%s", "together", got)
		}
	}
	for _, line := range strings.Split(got, "\n") {
		if strings.HasPrefix(line, "sent together, calculated apart") && !strings.Contains(line, " 1, of ") {
			t.Errorf("no \"1, of ... per call\": %s", line)
		}
	}
}

func TestKillNote(t *testing.T) {
	const note = "Killed rows: the first half of a kill is checked less."
	with := printed(t, head(512), []judge.Row{{Name: record.Killed, Cut: 32, Asked: 48}}, nil)
	without := printed(t, head(512), []judge.Row{{Name: record.Finished, Cut: 32, Asked: 48}}, nil)
	if !strings.Contains(with, note) || strings.Contains(without, note) {
		t.Errorf("the note belongs to a killed row that counts:\n%s\n%s", with, without)
	}
}

func TestHeadWithoutOneValue(t *testing.T) {
	h := head(512)
	h.Servers, h.Command = nil, nil
	got := printed(t, h, nil, nil)
	for _, want := range []string{"Server build: not recorded", "Largest step: not recorded", "Command: not recorded"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

func TestPlainASCII(t *testing.T) {
	h := head(1)
	h.Processor, h.Command = "é processor\x1b\n", []string{"llama-server", "-m", "mödel\n.gguf"}
	rows := []judge.Row{{Name: "né\nname", Refused: "why\x00\nnot é"}, {Name: strings.Repeat("é\n", 40), Asked: 48}}
	p := refusedPrice()
	p.Refused = "é\nnoise"
	for _, line := range strings.Split(printed(t, h, rows, p), "\n") {
		if strings.ContainsFunc(line, func(r rune) bool { return r < ' ' || r > '~' }) {
			t.Errorf("not plain ASCII: %q", line)
		}
	}
}

// failing takes n bytes and then fails; with err nil it only writes short.
type failing struct {
	n   int
	err error
}

func (f *failing) Write(p []byte) (int, error) {
	if len(p) <= f.n {
		f.n -= len(p)
		return len(p), nil
	}
	took := f.n
	f.n = 0
	return took, f.err
}

func TestWriterErrors(t *testing.T) {
	full := len(printed(t, head(1), judge.Table(small(1)), price()))
	broken := errors.New("broken")
	for n := range full {
		if err := Print(&failing{n, broken}, head(1), judge.Table(small(1)), price()); !errors.Is(err, broken) {
			t.Fatalf("after %d of %d bytes: got %v", n, full, err)
		}
		if err := Print(&failing{n, nil}, head(1), judge.Table(small(1)), price()); !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("short after %d of %d bytes: got %v", n, full, err)
		}
	}
}

// A price compares with one token per step, so it belongs under no other table.
func TestPriceNeedsOneTokenPerStep(t *testing.T) {
	mixed, unknown, none := head(1), head(0), head(1)
	mixed.Servers[1].LargestStep = 512
	none.Servers = nil
	for name, h := range map[string]record.Head{"512": head(512), "mixed": mixed, "unknown": unknown, "no server": none} {
		var out strings.Builder
		if err := Print(&out, h, nil, price()); err == nil || out.Len() != 0 {
			t.Errorf("%s: error %v, printed:\n%s", name, err, out.String())
		}
	}
}

// The low end is rounded down and the high end up, so that rounding never makes
// the range look surer than it is, and every ratio is worded alike.
func TestPriceRounding(t *testing.T) {
	for _, c := range []struct {
		price judge.Price
		want  string
	}{
		{judge.Price{Ratio: 1.04, Low: 0.9649, High: 1.1351}, "normal is 1.04 times as fast (0.96 to 1.14)\n"},
		{judge.Price{Ratio: 0.9, Low: 0.799, High: 1.001}, "normal is 0.90 times as fast (0.79 to 1.01)\n"},
		{judge.Price{Ratio: 3.1, Low: 2.8, High: 3.3}, "normal is 3.10 times as fast (2.80 to 3.30)\n"},
	} {
		got := printed(t, head(1), nil, &c.price)
		// Nobody should read a price without knowing that other work changes it.
		const limits = "    The range is rounded outwards. Other work changes a speed: the load before each round is in the speed file.\n"
		if !strings.Contains(got, "speed with 1 token per step: "+c.want+limits) {
			t.Errorf("want %q in:\n%s", c.want, got)
		}
	}
}

// With two different servers in the file, naming one of them would say that it
// gave all the answers.
func TestHeadNamesEveryValue(t *testing.T) {
	h := head(512)
	h.Servers[1].LargestStep, h.Servers[1].Build = 1, ""
	h.Processor = ""
	got := printed(t, h, nil, nil)
	for _, want := range []string{
		"\nLargest step: not one value: 512 | 1 (server's log)\n",
		" | not recorded\n",
		"\nProcessor: not recorded\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}
